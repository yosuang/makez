package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestOpenAPIAndDocs(t *testing.T) {
	h := (&Server{Development: true}).Handler()

	t.Run("serves Scalar docs with security headers on loopback", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/docs", nil)
		req.RemoteAddr = "127.0.0.1:12345"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /docs status = %d, want 200", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
			t.Fatalf("GET /docs Content-Type = %q, want text/html", ct)
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
		}
		if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
			t.Fatalf("X-Frame-Options = %q, want DENY", got)
		}
		if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Fatalf("CSP missing frame-ancestors 'none': %q", csp)
		}
		if !strings.Contains(rec.Body.String(), `data-url="/openapi.yaml"`) {
			t.Fatalf("GET /docs missing /openapi.yaml reference")
		}
	})

	t.Run("serves valid OpenAPI 3.0 YAML on loopback", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/openapi.yaml", nil)
		req.RemoteAddr = "[::1]:12345"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /openapi.yaml status = %d, want 200", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/yaml") {
			t.Fatalf("GET /openapi.yaml Content-Type = %q, want application/yaml", ct)
		}
		var doc struct {
			OpenAPI string                    `yaml:"openapi"`
			Paths   map[string]map[string]any `yaml:"paths"`
		}
		if err := yaml.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatalf("invalid openapi.yaml: %v", err)
		}
		if !strings.HasPrefix(doc.OpenAPI, "3.0.") {
			t.Fatalf("openapi = %q, want 3.0.x", doc.OpenAPI)
		}
		for _, check := range [][2]string{
			{"/v1/tasks", "post"},
			{"/v1/tasks/{id}/events", "get"},
			{"/v1/workspaces/{workspaceID}/members/{userID}", "patch"},
			{"/v1/artifacts/{id}/content", "get"},
		} {
			if _, ok := doc.Paths[check[0]][check[1]]; !ok {
				t.Fatalf("openapi.yaml missing %s %s", strings.ToUpper(check[1]), check[0])
			}
		}
	})

	t.Run("rejects non-loopback and legacy swagger paths", func(t *testing.T) {
		for _, target := range []string{"/docs", "/openapi.yaml"} {
			req := httptest.NewRequest(http.MethodGet, target, nil)
			req.RemoteAddr = "192.0.2.1:12345"
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("non-loopback GET %s status = %d, want 404", target, rec.Code)
			}
		}
		req := httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil)
		req.RemoteAddr = "127.0.0.1:12345"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET /swagger/index.html status = %d, want 404", rec.Code)
		}
	})

	t.Run("disabled outside development or in operations-only mode", func(t *testing.T) {
		for _, srv := range []*Server{
			{Development: false},
			{Development: true, OperationsOnly: true},
		} {
			handler := srv.Handler()
			for _, target := range []string{"/docs", "/openapi.yaml"} {
				req := httptest.NewRequest(http.MethodGet, target, nil)
				req.RemoteAddr = "127.0.0.1:12345"
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)
				if rec.Code != http.StatusNotFound {
					t.Fatalf("GET %s (dev=%v opsOnly=%v) status = %d, want 404", target, srv.Development, srv.OperationsOnly, rec.Code)
				}
			}
		}
		ops := (&Server{Development: true, OperationsOnly: true}).Handler()
		rec := httptest.NewRecorder()
		ops.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /healthz status = %d, want 200", rec.Code)
		}
	})
}
