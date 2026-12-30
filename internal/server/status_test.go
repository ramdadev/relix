package server

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestStatus(t *testing.T) {
	photo := "\x89PNG\r\n\x1a\n" + strings.Repeat("x", 100)
	files := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/photo.png" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(photo))
	}))
	defer files.Close()
	upload := func(content string) *http.Request {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		file, _ := form.CreateFormFile("file", "photo.png")
		file.Write([]byte(content))
		form.WriteField("caption", "Morning view")
		form.WriteField("only", "628111, 628222")
		form.WriteField("only", "628333")
		form.Close()
		r := httptest.NewRequest("POST", "/", &body)
		r.Header.Set("Content-Type", form.FormDataContentType())
		return r
	}
	link := func(path string) *http.Request {
		return httptest.NewRequest("POST", "/", strings.NewReader(`{"url":"`+files.URL+path+`","caption":"Morning view","only":["628111","628222","628333"]}`))
	}
	for name, r := range map[string]*http.Request{"upload": upload(photo), "link": link("/photo.png")} {
		post, err := readStatus(httptest.NewRecorder(), r, "image")
		if err != nil || string(post.Data) != photo || post.Text != "Morning view" || !slices.Equal(post.Audience.Only, []string{"628111", "628222", "628333"}) || post.Audience.Except != nil {
			t.Errorf("%s = %+v, %v", name, post.Audience, err)
		}
	}
	for name, r := range map[string]*http.Request{
		"missing file": link("/gone.png"),
		"no link":      httptest.NewRequest("POST", "/", strings.NewReader(`{}`)),
		"bad list":     httptest.NewRequest("POST", "/", strings.NewReader(`{"url":"`+files.URL+`/photo.png","only":"628111"}`)),
		"over 16 MB":   upload(strings.Repeat("x", maxStatusFile+1)),
		"over 17 MB":   upload(strings.Repeat("x", maxStatusFile+2<<20)),
	} {
		if _, err := readStatus(httptest.NewRecorder(), r, "image"); err == nil {
			t.Errorf("%s should be refused", name)
		}
	}

	c, _ := newClient(t, "global")
	c.do("GET", "/api/devices/628/statuses", "", http.StatusUnauthorized)
	c.header.Set("X-API-Key", "global")
	c.do("GET", "/api/devices/628/statuses", "", http.StatusNotFound)
	c.do("DELETE", "/api/devices/628/statuses/A1", "", http.StatusNotFound)
	c.do("GET", "/api/devices/628/statuses/audience", "", http.StatusNotFound)
	for _, kind := range []string{"text", "image", "video", "audio"} {
		c.do("POST", "/api/devices/628/send/status/"+kind, `{}`, http.StatusBadRequest)
	}
	c.do("POST", "/api/devices/628/send/status/text", `{"text":"hi"}`, http.StatusNotFound)
}
