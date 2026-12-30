package server

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/matramdans/relix/internal/whatsapp"
)

func TestBroadcastRequests(t *testing.T) {
	files := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/list.pdf" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte("%PDF"))
	}))
	defer files.Close()
	send := func(body string) *http.Request { return httptest.NewRequest("POST", "/", strings.NewReader(body)) }
	form := func(data, content string) *http.Request {
		var body bytes.Buffer
		f := multipart.NewWriter(&body)
		f.WriteField("data", data)
		file, _ := f.CreateFormFile("file", "list.pdf")
		file.Write([]byte(content))
		f.Close()
		r := httptest.NewRequest("POST", "/", &body)
		r.Header.Set("Content-Type", f.FormDataContentType())
		return r
	}
	const people = `"message":"Hi {name}","recipients":[{"phone":"628111","values":{"name":"Maya"}}],"phones":["628222"]`
	for name, r := range map[string]*http.Request{
		"link":   send(`{` + people + `,"min_delay":7,"url":"` + files.URL + `/list.pdf"}`),
		"upload": form(`{`+people+`,"min_delay":7}`, "%PDF"),
	} {
		b, err := readBroadcast(httptest.NewRecorder(), r)
		want := whatsapp.DefaultBroadcastSettings
		want.MinDelay = 7
		if err != nil || b.Settings != want || b.FileName != "list.pdf" || string(b.File) != "%PDF" ||
			len(b.Recipients) != 2 || b.Recipients[0].Values["name"] != "Maya" || b.Recipients[1].Phone != "628222" {
			t.Errorf("%s = %+v, %v", name, b, err)
		}
	}
	for name, r := range map[string]*http.Request{
		"not JSON":     send(`phones`),
		"wrong type":   send(`{"phones":"628111"}`),
		"missing file": send(`{` + people + `,"url":"` + files.URL + `/gone"}`),
		"empty file":   form(`{`+people+`}`, ""),
		"bad data":     form(`x`, "%PDF"),
	} {
		if _, err := readBroadcast(httptest.NewRecorder(), r); err == nil {
			t.Errorf("%s should be refused", name)
		}
	}

	c, _ := newClient(t, "global")
	const base = "/api/devices/628/broadcasts"
	c.do("GET", base, "", http.StatusUnauthorized)
	c.do("GET", base+"/x/report", "", http.StatusUnauthorized)
	c.header.Set("X-API-Key", "global")
	c.do("GET", base, "", http.StatusNotFound)
	c.do("POST", base, `{`+people+`}`, http.StatusNotFound)
	for _, route := range []string{"GET /x", "DELETE /x", "GET /x/recipients", "GET /x/report", "POST /x/pause"} {
		method, path, _ := strings.Cut(route, " ")
		c.do(method, base+path, "", http.StatusNotFound)
	}
	c.do("POST", base+"/x/explode", "", http.StatusBadRequest)
	c.do("GET", base+"/x/recipients?limit=many", "", http.StatusBadRequest)
	c.do("GET", base+"/x/recipients?status=sending", "", http.StatusBadRequest)
}
