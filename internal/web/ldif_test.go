package web

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"dappy/internal/directory"
)

func TestEntryLDIFEncodesAndFiltersValues(t *testing.T) {
	entry := directory.DirectoryEntry{
		DN:            "cn=Åsa,ou=People,dc=example,dc=test",
		ObjectClasses: []string{"top", "inetOrgPerson"},
		Fields: []directory.EntryField{
			{Name: "cn", Values: []string{"Åsa"}},
			{Name: "description", Values: []string{":starts with a colon", strings.Repeat("a", 100)}},
			{Name: "entryUUID", Values: []string{"server-value"}, ReadOnly: true},
			{Name: "entryCSN", Values: []string{"server-value-without-schema-flag"}},
			{Name: "userPassword", Values: []string{"secret"}, Sensitive: true},
			{Name: "objectClass", Values: []string{"duplicate"}},
			{Name: "invalid\nname", Values: []string{"injected"}},
		},
	}

	got := entryLDIF(entry)
	encodedDN := base64.StdEncoding.EncodeToString([]byte(entry.DN))
	encodedName := base64.StdEncoding.EncodeToString([]byte("Åsa"))
	encodedDescription := base64.StdEncoding.EncodeToString([]byte(":starts with a colon"))
	for _, expected := range []string{
		"# Sensitive and server-managed fields are not included.\n",
		"dn:: " + encodedDN,
		"objectClass: top",
		"objectClass: inetOrgPerson",
		"cn:: " + encodedName,
		"description:: " + encodedDescription,
	} {
		if !strings.Contains(got, expected) {
			t.Fatalf("LDIF does not contain %q; output = %q", expected, got)
		}
	}
	for _, excluded := range []string{"entryUUID", "entryCSN", "userPassword", "duplicate", "injected"} {
		if strings.Contains(got, excluded) {
			t.Fatalf("LDIF contains excluded value %q; output = %q", excluded, got)
		}
	}
	for _, line := range strings.Split(strings.TrimSuffix(got, "\n"), "\n") {
		if len(line) > ldifLineLimit {
			t.Fatalf("LDIF line has %d bytes, want at most %d: %q", len(line), ldifLineLimit, line)
		}
	}
	if !strings.Contains(got, "\n ") {
		t.Fatalf("LDIF does not fold the long value; output = %q", got)
	}
}

func TestDirectoryLDIFReturnsPlainText(t *testing.T) {
	s := testServer(t)
	recorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/directory/admin/ldif", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d; body = %s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
	for _, expected := range []string{"dn: cn=admin,fake", "objectClass: organizationalRole", "cn: Directory administrator"} {
		if !strings.Contains(recorder.Body.String(), expected) {
			t.Fatalf("LDIF does not contain %q; body = %s", expected, recorder.Body.String())
		}
	}
}
