package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHealthSmoke(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	res := httptest.NewRecorder()

	newTestHandler(t, t.TempDir()).ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusOK, res.Body.String())
	}
	if got, want := strings.TrimSpace(res.Body.String()), `{"status":"ok"}`; got != want {
		t.Fatalf("body = %s, want %s", got, want)
	}
}

func TestUnknownAPIRouteRejected(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/api/unknown", nil)
	res := httptest.NewRecorder()

	newTestHandler(t, t.TempDir()).ServeHTTP(res, req)

	if res.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d; body = %s", res.Code, http.StatusNotFound, res.Body.String())
	}
	if !strings.Contains(res.Body.String(), "no matching operation was found") {
		t.Fatalf("body = %q, want OpenAPI validation error", res.Body.String())
	}
}

func TestSPAFallback(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	index := []byte("<!doctype html><title>Calendar</title>")
	if err := os.WriteFile(filepath.Join(dir, "index.html"), index, 0o600); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/booking/some/route", nil)
	res := httptest.NewRecorder()

	newTestHandler(t, dir).ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusOK)
	}
	if !strings.Contains(res.Body.String(), "<title>Calendar</title>") {
		t.Fatalf("body = %q, want index.html", res.Body.String())
	}
}

func TestRootWithoutFrontendBuild(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	res := httptest.NewRecorder()

	newTestHandler(t, t.TempDir()).ServeHTTP(res, req)

	if res.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusNotFound)
	}
}

func newTestHandler(t *testing.T, staticDir string) http.Handler {
	t.Helper()
	handler, err := New(staticDir)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return handler
}
