package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/matramdans/relix/internal/whatsapp"
)

const maxBroadcastJSON = 32 << 20

type broadcastBody struct {
	Name       string                        `json:"name"`
	Message    string                        `json:"message"`
	Phones     []string                      `json:"phones"`
	Recipients []whatsapp.BroadcastRecipient `json:"recipients"`
	URL        string                        `json:"url"`
	FileName   string                        `json:"filename"`
	whatsapp.BroadcastSettings
}

func (h *handler) startBroadcast(w http.ResponseWriter, r *http.Request) {
	if !h.knownDevice(w, r) {
		return
	}
	b, err := readBroadcast(w, r)
	if err != nil {
		jsonError(w, err.Error(), http.StatusBadRequest)
		return
	}
	started, err := h.mgr.StartBroadcast(r.Context(), r.PathValue("id"), b)
	if err != nil {
		broadcastError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(started)
}

// readBroadcast reads a JSON body, or a form with that JSON and a file, and downloads the file of a link.
func readBroadcast(w http.ResponseWriter, r *http.Request) (whatsapp.NewBroadcast, error) {
	var b whatsapp.NewBroadcast
	body := broadcastBody{BroadcastSettings: whatsapp.DefaultBroadcastSettings}
	tooLarge := fmt.Errorf("the file can be at most %d MB", whatsapp.MaxBroadcastFile>>20)
	readFile := func(source io.Reader) (err error) {
		if b.File, err = io.ReadAll(io.LimitReader(source, whatsapp.MaxBroadcastFile+1)); err != nil {
			return errors.New("failed to read the file")
		}
		if len(b.File) == 0 {
			return errors.New("the file is empty")
		}
		if len(b.File) > whatsapp.MaxBroadcastFile {
			return tooLarge
		}
		return nil
	}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, whatsapp.MaxBroadcastFile+maxBroadcastJSON)
		if err := r.ParseMultipartForm(maxBroadcastJSON); err != nil {
			if limited := (*http.MaxBytesError)(nil); errors.As(err, &limited) {
				return b, tooLarge
			}
			return b, errors.New("failed to parse form")
		}
		defer r.MultipartForm.RemoveAll()
		if err := json.Unmarshal([]byte(r.FormValue("data")), &body); err != nil {
			return b, errors.New("data must be the broadcast as JSON")
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			return b, errors.New("file required")
		}
		defer file.Close()
		if err := readFile(file); err != nil {
			return b, err
		}
		if body.FileName == "" {
			body.FileName = header.Filename
		}
	} else {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBroadcastJSON)).Decode(&body); err != nil {
			return b, errors.New("invalid body")
		}
		if body.URL != "" {
			resp, err := http.Get(body.URL)
			if err != nil {
				return b, fmt.Errorf("download failed: %w", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return b, fmt.Errorf("download failed: %s", resp.Status)
			}
			if err := readFile(resp.Body); err != nil {
				return b, err
			}
			if link, err := url.Parse(body.URL); err == nil && body.FileName == "" && path.Ext(link.Path) != "" {
				body.FileName = path.Base(link.Path)
			}
		}
	}
	b.Name, b.Message, b.FileName, b.Settings = body.Name, body.Message, body.FileName, body.BroadcastSettings
	b.Recipients = body.Recipients
	for _, phone := range body.Phones {
		b.Recipients = append(b.Recipients, whatsapp.BroadcastRecipient{Phone: phone})
	}
	return b, nil
}

func (h *handler) listBroadcasts(w http.ResponseWriter, r *http.Request) {
	if !h.knownDevice(w, r) {
		return
	}
	list, err := h.mgr.Broadcasts(r.Context(), r.PathValue("id"))
	if err != nil {
		broadcastError(w, err)
		return
	}
	jsonOK(w, map[string]any{"broadcasts": list})
}

// knownBroadcast answers with an error when the number has no such broadcast.
func (h *handler) knownBroadcast(w http.ResponseWriter, r *http.Request) (whatsapp.Broadcast, bool) {
	b, err := h.mgr.Broadcast(r.Context(), r.PathValue("id"), r.PathValue("broadcast"))
	if err != nil {
		broadcastError(w, err)
	}
	return b, err == nil
}

func (h *handler) getBroadcast(w http.ResponseWriter, r *http.Request) {
	if b, ok := h.knownBroadcast(w, r); ok {
		jsonOK(w, b)
	}
}

func (h *handler) changeBroadcast(w http.ResponseWriter, r *http.Request) {
	b, err := h.mgr.ChangeBroadcast(r.Context(), r.PathValue("id"), r.PathValue("broadcast"), r.PathValue("action"))
	if err != nil {
		broadcastError(w, err)
		return
	}
	jsonOK(w, b)
}

func (h *handler) deleteBroadcast(w http.ResponseWriter, r *http.Request) {
	if err := h.mgr.DeleteBroadcast(r.Context(), r.PathValue("id"), r.PathValue("broadcast")); err != nil {
		broadcastError(w, err)
		return
	}
	jsonOK(w, map[string]any{"deleted": true})
}

func (h *handler) broadcastRecipients(w http.ResponseWriter, r *http.Request) {
	query, limit, offset := r.URL.Query(), 100, 0
	for name, value := range map[string]*int{"limit": &limit, "offset": &offset} {
		if text := query.Get(name); text != "" {
			n, err := strconv.Atoi(text)
			if err != nil || n < 0 {
				jsonError(w, name+" must be a number", http.StatusBadRequest)
				return
			}
			*value = n
		}
	}
	status := query.Get("status")
	if status != "" && !slices.Contains(whatsapp.RecipientStatuses, status) {
		jsonError(w, "status must be one of "+strings.Join(whatsapp.RecipientStatuses, ", "), http.StatusBadRequest)
		return
	}
	if _, ok := h.knownBroadcast(w, r); !ok {
		return
	}
	list, err := h.mgr.BroadcastResults(r.Context(), r.PathValue("id"), r.PathValue("broadcast"), status, min(max(limit, 1), 1000), offset)
	if err != nil {
		broadcastError(w, err)
		return
	}
	jsonOK(w, map[string]any{"recipients": list})
}

func (h *handler) broadcastReport(w http.ResponseWriter, r *http.Request) {
	b, ok := h.knownBroadcast(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="broadcast-`+b.CreatedAt.Format("2006-01-02")+`.csv"`)
	if err := h.mgr.WriteBroadcastReport(r.Context(), w, r.PathValue("id"), b.ID); err != nil {
		w.Header().Del("Content-Disposition")
		broadcastError(w, err)
	}
}

func broadcastError(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	invalid := whatsapp.InvalidBroadcast("")
	switch {
	case errors.As(err, &invalid):
		code = http.StatusBadRequest
	case errors.Is(err, whatsapp.ErrNoBroadcast):
		code = http.StatusNotFound
	case errors.Is(err, whatsapp.ErrBroadcastState), errors.Is(err, whatsapp.ErrBroadcastBusy):
		code = http.StatusConflict
	}
	jsonError(w, err.Error(), code)
}
