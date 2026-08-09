package main

import (
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"dappy/internal/directory"
	"dappy/internal/web"
)

func main() {
	addr := envOr("DAPPY_ADDR", ":8080")
	var store directory.Store
	var err error
	if ldapURL := os.Getenv("DAPPY_LDAP_URL"); ldapURL != "" {
		store, err = directory.NewLDAPStore(directory.LDAPConfig{URL: ldapURL, BaseDN: envOr("DAPPY_LDAP_BASE_DN", "dc=example,dc=test"), PeopleDN: os.Getenv("DAPPY_LDAP_PEOPLE_DN"), ComputersDN: os.Getenv("DAPPY_LDAP_COMPUTERS_DN"), BindDN: envOr("DAPPY_LDAP_BIND_DN", "cn=admin,dc=example,dc=test"), BindPassword: os.Getenv("DAPPY_LDAP_BIND_PASSWORD"), AdminDN: os.Getenv("DAPPY_LDAP_ADMIN_DN"), InsecureSkipVerify: envBool("DAPPY_LDAP_INSECURE_SKIP_VERIFY")})
	} else {
		store = directory.NewMemoryStore()
	}
	if err != nil {
		log.Fatal(err)
	}
	server, err := web.New(store, web.WithSecureCookies(envBool("DAPPY_SECURE_COOKIES")))
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("Dappy is ready at http://localhost%s", addr)
	httpServer := &http.Server{Addr: addr, Handler: server.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	if err := httpServer.ListenAndServe(); err != nil {
		log.Fatal(err)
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
