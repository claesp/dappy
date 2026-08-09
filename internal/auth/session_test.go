package auth

import (
	"net/http/httptest"
	"testing"
	"time"

	"dappy/internal/directory"
)

func TestSessionLifecycle(t *testing.T) {
	sessions := NewSessions(time.Hour, false)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest("GET", "/", nil)
	anonymous, err := sessions.Ensure(recorder, request)
	if err != nil {
		t.Fatal(err)
	}
	if anonymous.Authenticated() {
		t.Fatal("new session must be anonymous")
	}
	request.AddCookie(recorder.Result().Cookies()[0])
	if !sessions.ValidCSRF(anonymous, anonymous.CSRFToken) {
		t.Fatal("valid CSRF token was rejected")
	}
	loginRecorder := httptest.NewRecorder()
	loggedIn, err := sessions.Login(loginRecorder, request, directory.Identity{DN: "cn=admin,dc=example,dc=test", Name: "Administrator", Username: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	if !loggedIn.Authenticated() {
		t.Fatal("login session is not authenticated")
	}
	if _, ok := sessions.Get(request); ok {
		t.Fatal("old session survived rotation")
	}
}
