// Package update replaces the program with a newer release from GitHub.
package update

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

const (
	maxArchive = 200 << 20 // bytes
	oldSuffix  = ".old"    // the version before, kept next to the program
	newPattern = ".relix-update-*"
)

var (
	releases = "https://github.com/ramdadev/relix/releases/download/v"
	client   = &http.Client{Timeout: 10 * time.Minute}

	// The file that was started. Asking later would give the wrong answer after an update.
	program, programErr = currentProgram()
)

func currentProgram() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}

// Problem says why this program can't replace itself, or is empty when it can.
func Problem() string {
	if programErr != nil {
		return "Relix can't find its own file on this server."
	}
	return problem(program)
}

func problem(path string) string {
	if !slices.Contains([]string{"linux/amd64", "linux/arm64", "darwin/amd64", "darwin/arm64"}, runtime.GOOS+"/"+runtime.GOARCH) {
		return "There are no ready-made files for this system."
	}
	for _, mark := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(mark); err == nil {
			return "Relix runs in a container, so update its image instead."
		}
	}
	if !canWrite(filepath.Dir(path)) {
		return "Relix isn't allowed to change files in its own folder."
	}
	if hasCapabilities(path) {
		return "The Relix file has special permissions (setcap) that an update would lose."
	}
	return ""
}

// Install downloads a release, checks it and puts it in place of the running program, which goes
// on until Restart. The version before stays next to it.
func Install(ctx context.Context, version string) error {
	if text := Problem(); text != "" {
		return errors.New(text)
	}
	return install(ctx, version, program)
}

func install(ctx context.Context, version, path string) error {
	name := "relix_" + runtime.GOOS + "_" + runtime.GOARCH + ".tar.gz"
	sums, err := download(ctx, version, "checksums.txt")
	if err != nil {
		return err
	}
	list, err := io.ReadAll(io.LimitReader(sums, 1<<20))
	sums.Close()
	if err != nil {
		return fmt.Errorf("downloading the checksums: %w", err)
	}
	want := ""
	for line := range strings.Lines(string(list)) {
		if fields := strings.Fields(line); len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
			want = fields[0]
		}
	}
	if want == "" {
		return fmt.Errorf("the release has no checksum for %s", name)
	}

	// In the same folder, so that the last step can't be interrupted halfway.
	folder, err := os.MkdirTemp(filepath.Dir(path), newPattern)
	if err != nil {
		return err
	}
	defer os.RemoveAll(folder)
	archive, err := os.Create(filepath.Join(folder, "archive"))
	if err != nil {
		return err
	}
	defer archive.Close()
	body, err := download(ctx, version, name)
	if err != nil {
		return err
	}
	defer body.Close()
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(archive, hash), io.LimitReader(body, maxArchive+1))
	if err != nil {
		return fmt.Errorf("downloading the new version: %w", err)
	}
	if size > maxArchive {
		return errors.New("the new version is unexpectedly large")
	}
	if hex.EncodeToString(hash.Sum(nil)) != strings.ToLower(want) {
		return errors.New("the downloaded file is damaged: its checksum doesn't match")
	}

	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return err
	}
	fresh := filepath.Join(folder, "relix")
	if err := unpack(archive, fresh, path); err != nil {
		return err
	}
	if err := tryOut(ctx, fresh, version); err != nil {
		return err
	}
	return swap(path, fresh)
}

func download(ctx context.Context, version, name string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releases+version+"/"+name, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "relix")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("downloading the new version: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("downloading the new version: GitHub answered %s", resp.Status)
	}
	return resp.Body, nil
}

// unpack takes the program out of the archive, with the permissions of the one it replaces.
func unpack(archive io.Reader, target, like string) error {
	info, err := os.Stat(like)
	if err != nil {
		return err
	}
	unzipped, err := gzip.NewReader(archive)
	if err != nil {
		return err
	}
	files := tar.NewReader(unzipped)
	for {
		header, err := files.Next()
		if errors.Is(err, io.EOF) {
			return errors.New("the downloaded archive holds no program")
		}
		if err != nil {
			return err
		}
		if filepath.Clean(header.Name) != "relix" || header.Typeflag != tar.TypeReg {
			continue
		}
		file, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700)
		if err != nil {
			return err
		}
		size, err := io.Copy(file, io.LimitReader(files, maxArchive+1))
		if size > maxArchive {
			err = errors.New("the new version is unexpectedly large")
		}
		if err := errors.Join(err, file.Sync(), file.Close()); err != nil {
			return err
		}
		keepOwner(target, info)
		return os.Chmod(target, info.Mode().Perm()|0o100)
	}
}

// tryOut makes sure that the new program runs on this system.
func tryOut(ctx context.Context, path, version string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return fmt.Errorf("the new version doesn't run on this server: %w", err)
	}
	if fields := strings.Fields(string(out)); len(fields) == 0 || fields[len(fields)-1] != version {
		return errors.New("the downloaded file is another version than expected")
	}
	return nil
}

// swap puts fresh in the place of path. There is a working program at path at every moment.
func swap(path, fresh string) error {
	old := path + oldSuffix
	if err := os.Remove(old); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Link(path, old); err != nil { // some file systems have no hard links
		if err := copyFile(path, old); err != nil {
			return fmt.Errorf("keeping the current version: %w", err)
		}
	}
	return os.Rename(fresh, path)
}

func copyFile(from, to string) error {
	info, err := os.Stat(from)
	if err != nil {
		return err
	}
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return err
	}
	_, err = io.Copy(target, source)
	return errors.Join(err, target.Close())
}
