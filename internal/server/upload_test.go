package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func upload(h http.Handler, name, body string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("PUT", "/api/upload?name="+name, strings.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestUpload(t *testing.T) {
	off, _, lib := setup(t)
	if rec := upload(off, "New.mp4", "data", authed); rec.Code != http.StatusNotFound {
		t.Errorf("uploads off: got %d, want 404", rec.Code)
	}
	if rec := do(t, off, "GET", "/api/roots", authed); strings.Contains(rec.Body.String(), "uploads") {
		t.Errorf("uploads off, but offered: %s", rec.Body)
	}

	s := New(lib, NewSigner([]byte("0123456789abcdef0123456789abcdef"), time.Hour), token, "http://desktop:8095")
	s.SetUploads("Movies")
	h := s.Handler()
	if rec := do(t, h, "GET", "/api/roots", authed); !strings.Contains(rec.Body.String(), `"uploads":"Movies"`) {
		t.Errorf("uploads on, but not offered: %s", rec.Body)
	}
	for _, c := range []struct {
		name, body string
		hdr        map[string]string
		want       int
	}{
		{"New.mp4", "data", nil, http.StatusUnauthorized},
		{"New.mp4", "data", authed, http.StatusCreated},
		{"New.mp4", "data", authed, http.StatusConflict},
		{"Clip.mp4", "data", authed, http.StatusConflict},
		{"run.exe", "data", authed, http.StatusBadRequest},
		{"Empty.mp4", "", authed, http.StatusRequestEntityTooLarge},
	} {
		if rec := upload(h, c.name, c.body, c.hdr); rec.Code != c.want {
			t.Errorf("%s: got %d %s, want %d", c.name, rec.Code, rec.Body, c.want)
		}
	}
	// Straight away in the library, without waiting for a rescan.
	if rec := do(t, h, "GET", "/api/search?q=new", authed); !strings.Contains(rec.Body.String(), "New.mp4") {
		t.Errorf("not searchable: %s", rec.Body)
	}
}
