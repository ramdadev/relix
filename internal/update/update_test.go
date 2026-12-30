package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func archive(t *testing.T, name, content string) []byte {
	t.Helper()
	var b bytes.Buffer
	zipped := gzip.NewWriter(&b)
	files := tar.NewWriter(zipped)
	for _, f := range [][2]string{{"LICENSE", "MIT"}, {name, content}} {
		if err := files.WriteHeader(&tar.Header{Name: f[0], Mode: 0o755, Size: int64(len(f[1])), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		files.Write([]byte(f[1]))
	}
	files.Close()
	zipped.Close()
	return b.Bytes()
}

func TestInstall(t *testing.T) {
	name := "relix_" + runtime.GOOS + "_" + runtime.GOARCH + ".tar.gz"
	script := func(version string) string { return "#!/bin/sh\necho relix version " + version + "\n" }
	good := archive(t, "relix", script("1.5.0"))
	sum := func(data []byte) string { return fmt.Sprintf("%x  %s\n", sha256.Sum256(data), name) }

	for label, c := range map[string]struct {
		archive   []byte
		checksums string
		problem   string // empty when it should work
	}{
		"good":            {good, "abc  other.tar.gz\n" + sum(good), ""},
		"damaged":         {append(bytes.Clone(good), 'x'), sum(good), "checksum doesn't match"},
		"no checksum":     {good, "abc  other.tar.gz\n", "no checksum"},
		"missing":         {nil, sum(good), "404"},
		"another version": {archive(t, "relix", script("1.4.0")), "", "another version"},
		"doesn't run":     {archive(t, "relix", "#!/bin/sh\nexit 1\n"), "", "doesn't run"},
		"no program":      {archive(t, "../relix", script("1.5.0")), "", "holds no program"},
	} {
		t.Run(label, func(t *testing.T) {
			if c.checksums == "" {
				c.checksums = sum(c.archive)
			}
			github := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/v1.5.0/checksums.txt":
					w.Write([]byte(c.checksums))
				case r.URL.Path == "/v1.5.0/"+name && c.archive != nil:
					w.Write(c.archive)
				default:
					http.NotFound(w, r)
				}
			}))
			defer github.Close()
			defer func(url string) { releases = url }(releases)
			releases = github.URL + "/v"

			folder := t.TempDir()
			path := filepath.Join(folder, "relix")
			for file, content := range map[string]string{path: "current", path + oldSuffix: "older"} {
				if err := os.WriteFile(file, []byte(content), 0o750); err != nil {
					t.Fatal(err)
				}
			}
			err := install(t.Context(), "1.5.0", path)
			now, _ := os.ReadFile(path)
			old, _ := os.ReadFile(path + oldSuffix)
			if c.problem == "" {
				info, _ := os.Stat(path)
				if err != nil || string(now) != script("1.5.0") || string(old) != "current" || info.Mode().Perm() != 0o750 {
					t.Errorf("%v, now %q, old %q, %v", err, now, old, info.Mode())
				}
			} else if err == nil || !strings.Contains(err.Error(), c.problem) || string(now) != "current" || string(old) != "older" {
				t.Errorf("%v, now %q, old %q", err, now, old)
			}
			if left, _ := os.ReadDir(folder); len(left) != 2 {
				t.Errorf("left behind: %v", left)
			}
		})
	}
}

func TestProblem(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write everywhere")
	}
	folder := t.TempDir()
	path := filepath.Join(folder, "relix")
	if err := os.WriteFile(path, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	before := problem(path)
	os.Chmod(folder, 0o555)
	defer os.Chmod(folder, 0o755)
	if after := problem(path); after == "" || after == before && !strings.Contains(before, "container") {
		t.Errorf("before %q, read-only folder %q", before, after)
	}
}
