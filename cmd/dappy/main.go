package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"dappy/internal/database"
	"dappy/internal/directory"
	"dappy/internal/management"
	"dappy/internal/pki"
	"dappy/internal/web"
)

func main() {
	addr := envOr("DAPPY_ADDR", ":8080")
	startupContext, startupCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer startupCancel()
	operationalDB, err := database.OpenSQLite(startupContext, envOr("DAPPY_DATABASE_PATH", "data/dappy.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := operationalDB.Close(); err != nil {
			log.Printf("close operational database: %v", err)
		}
	}()
	certificateRepository, err := pki.NewFileRepository(envOr("DAPPY_CERTIFICATE_DIR", "data/certificates"))
	if err != nil {
		log.Fatal(err)
	}
	var store directory.Store
	if ldapURL := os.Getenv("DAPPY_LDAP_URL"); ldapURL != "" {
		store, err = directory.NewLDAPStore(directory.LDAPConfig{URL: ldapURL, BaseDN: envOr("DAPPY_LDAP_BASE_DN", "dc=example,dc=test"), PeopleDN: os.Getenv("DAPPY_LDAP_PEOPLE_DN"), ComputersDN: os.Getenv("DAPPY_LDAP_COMPUTERS_DN"), BindDN: envOr("DAPPY_LDAP_BIND_DN", "cn=admin,dc=example,dc=test"), BindPassword: os.Getenv("DAPPY_LDAP_BIND_PASSWORD"), AdminDN: os.Getenv("DAPPY_LDAP_ADMIN_DN"), CAFile: os.Getenv("DAPPY_LDAP_CA_FILE"), InsecureSkipVerify: envBool("DAPPY_LDAP_INSECURE_SKIP_VERIFY")})
	} else {
		store = directory.NewMemoryStore()
	}
	if err != nil {
		log.Fatal(err)
	}
	baseDN := store.Schema().BaseDN
	if baseDN != "" {
		rootHash := sha256.Sum256([]byte(strings.ToLower(baseDN)))
		rootID := fmt.Sprintf("directory-%x", rootHash[:8])
		if err := operationalDB.PutManagedRoot(startupContext, management.ManagedRoot{
			ID: rootID, Name: "Primary directory root", BaseDN: baseDN,
		}); err != nil {
			log.Fatal(err)
		}
		policies, err := operationalDB.Policies(startupContext, rootID)
		if err != nil {
			log.Fatal(err)
		}
		if len(policies) == 0 {
			if err := operationalDB.PutPolicyRevision(startupContext, management.PolicyRevision{
				Policy: management.Policy{
					ID: "directory-baseline", Name: "Directory baseline", RootDN: baseDN,
					Scope: management.ScopeRoot, ScopeDN: baseDN,
					Settings: []management.Setting{
						{Key: management.SettingPasscode, Value: "required"},
						{Key: management.SettingEncryption, Value: "required"},
						{Key: management.SettingMinimumOSVersion, Value: "17.0"},
					},
				},
				Revision: 1, RootID: rootID, Enabled: true,
			}); err != nil {
				log.Fatal(err)
			}
		}
	}
	server, err := web.New(store, web.WithSecureCookies(envBool("DAPPY_SECURE_COOKIES")), web.WithOperationalStore(operationalDB), web.WithCertificateRepository(certificateRepository))
	if err != nil {
		log.Fatal(err)
	}

	certFile, keyFile := os.Getenv("DAPPY_TLS_CERT_FILE"), os.Getenv("DAPPY_TLS_KEY_FILE")
	if (certFile == "") != (keyFile == "") {
		log.Fatal("DAPPY_TLS_CERT_FILE and DAPPY_TLS_KEY_FILE must be set together")
	}
	if envBool("DAPPY_REQUIRE_TLS") {
		if !strings.HasPrefix(os.Getenv("DAPPY_LDAP_URL"), "ldaps://") {
			log.Fatal("DAPPY_REQUIRE_TLS requires an ldaps:// LDAP URL")
		}
		if certFile == "" || keyFile == "" {
			log.Fatal("DAPPY_REQUIRE_TLS requires an HTTPS certificate and key")
		}
	}
	scheme := "http"
	if certFile != "" {
		scheme = "https"
	}
	log.Printf("Dappy is ready at %s://localhost%s", scheme, addr)
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		TLSConfig:         &tls.Config{MinVersion: tls.VersionTLS12},
	}
	var serveErr error
	if certFile != "" && keyFile != "" {
		serveErr = httpServer.ListenAndServeTLS(certFile, keyFile)
	} else {
		serveErr = httpServer.ListenAndServe()
	}
	if serveErr != nil {
		log.Fatal(serveErr)
	}
}

func envBool(name string) bool {
	value, err := strconv.ParseBool(os.Getenv(name))
	return err == nil && value
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
