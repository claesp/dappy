package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"sync"
	"time"

	"dappy/internal/directory"
)

const CookieName = "dappy_session"

type contextKey struct{}

type Session struct {
	Token, CSRFToken string
	Identity         directory.Identity
	ExpiresAt        time.Time
}

func (s Session) Authenticated() bool { return s.Identity.DN != "" }
func NewContext(ctx context.Context, session Session) context.Context {
	return context.WithValue(ctx, contextKey{}, session)
}
func SessionFromContext(ctx context.Context) (Session, bool) {
	session, ok := ctx.Value(contextKey{}).(Session)
	return session, ok
}

type Sessions struct {
	mu       sync.RWMutex
	values   map[string]Session
	lifetime time.Duration
	secure   bool
}

func NewSessions(lifetime time.Duration, secure bool) *Sessions {
	return &Sessions{values: make(map[string]Session), lifetime: lifetime, secure: secure}
}

func (s *Sessions) Ensure(w http.ResponseWriter, r *http.Request) (Session, error) {
	if existing, ok := s.Get(r); ok {
		return existing, nil
	}
	return s.create(w, directory.Identity{})
}

func (s *Sessions) Login(w http.ResponseWriter, r *http.Request, identity directory.Identity) (Session, error) {
	if cookie, err := r.Cookie(CookieName); err == nil {
		s.mu.Lock()
		delete(s.values, cookie.Value)
		s.mu.Unlock()
	}
	return s.create(w, identity)
}

func (s *Sessions) Get(r *http.Request) (Session, bool) {
	cookie, err := r.Cookie(CookieName)
	if err != nil {
		return Session{}, false
	}
	s.mu.RLock()
	session, ok := s.values[cookie.Value]
	s.mu.RUnlock()
	if !ok || time.Now().After(session.ExpiresAt) {
		if ok {
			s.mu.Lock()
			delete(s.values, cookie.Value)
			s.mu.Unlock()
		}
		return Session{}, false
	}
	return session, true
}

func (s *Sessions) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(CookieName); err == nil {
		s.mu.Lock()
		delete(s.values, cookie.Value)
		s.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteStrictMode})
}

func (s *Sessions) ValidCSRF(session Session, value string) bool {
	return value != "" && subtle.ConstantTimeCompare([]byte(session.CSRFToken), []byte(value)) == 1
}

func (s *Sessions) create(w http.ResponseWriter, identity directory.Identity) (Session, error) {
	token, err := randomToken()
	if err != nil {
		return Session{}, err
	}
	csrf, err := randomToken()
	if err != nil {
		return Session{}, err
	}
	session := Session{Token: token, CSRFToken: csrf, Identity: identity, ExpiresAt: time.Now().Add(s.lifetime)}
	s.mu.Lock()
	for existingToken, existing := range s.values {
		if time.Now().After(existing.ExpiresAt) {
			delete(s.values, existingToken)
		}
	}
	s.values[token] = session
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: token, Path: "/", MaxAge: int(s.lifetime.Seconds()), HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteStrictMode})
	return session, nil
}

func randomToken() (string, error) {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return "", errors.New("create secure session token")
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}
