package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealth(t *testing.T) {
	recorder := httptest.NewRecorder()
	probesHandler(nil).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/health", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("content type = %q, want application/json", got)
	}
	var body map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body) != 1 || body["status"] != "ok" {
		t.Fatalf("unexpected body: %v", body)
	}
}

func TestHealthRejectsPost(t *testing.T) {
	recorder := httptest.NewRecorder()
	probesHandler(nil).ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/health", nil))
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", recorder.Code)
	}
	if got := recorder.Header().Get("Allow"); got != http.MethodGet {
		t.Fatalf("Allow = %q, want GET", got)
	}
}

func TestUnknownRoute(t *testing.T) {
	recorder := httptest.NewRecorder()
	probesHandler(nil).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/unknown", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}
}

type stubPinger struct {
	err         error
	hasDeadline bool
}

func (p *stubPinger) PingContext(ctx context.Context) error {
	_, p.hasDeadline = ctx.Deadline()
	return p.err
}

func TestReady(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
	}{
		{"available", nil, http.StatusOK},
		{"unavailable", errors.New("private database error"), http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &stubPinger{err: tc.err}
			recorder := httptest.NewRecorder()
			probesHandler(db).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/ready", nil))
			if recorder.Code != tc.status || !db.hasDeadline {
				t.Fatalf("status = %d, deadline = %v", recorder.Code, db.hasDeadline)
			}
			if strings.Contains(recorder.Body.String(), "private database error") {
				t.Fatal("database error leaked")
			}
		})
	}
}

func TestReadyRejectsPost(t *testing.T) {
	recorder := httptest.NewRecorder()
	probesHandler(nil).ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/ready", nil))
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", recorder.Code)
	}
}

func TestHealthIndependentOfDatabase(t *testing.T) {
	recorder := httptest.NewRecorder()
	probesHandler(&stubPinger{err: errors.New("offline")}).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/health", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
}
