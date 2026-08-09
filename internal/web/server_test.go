package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"dappy/internal/directory"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	s, err := New(directory.NewMemoryStore())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPagesRender(t *testing.T) {
	s := testServer(t)
	for _, path := range []string{"/", "/users", "/users/u-101", "/users/new", "/computers", "/computers/c-201", "/computers/new", "/healthz"} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			s.Handler().ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d; body = %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestCreateUserValidation(t *testing.T) {
	s := testServer(t)
	req := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(url.Values{"first_name": {"Only"}, "status": {"active"}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Enter a last name") {
		t.Fatal("validation message is missing")
	}
}

func TestCreateUserRedirectsToDetail(t *testing.T) {
	s := testServer(t)
	form := url.Values{"first_name": {"Nora"}, "last_name": {"Test"}, "username": {"nora.test"}, "email": {"nora@example.test"}, "status": {"active"}}
	req := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.HasPrefix(rec.Header().Get("Location"), "/users/u-") {
		t.Fatalf("location = %q", rec.Header().Get("Location"))
	}
}

func TestSecurityHeaders(t *testing.T) {
	s := testServer(t)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("CSP is missing")
	}
}
