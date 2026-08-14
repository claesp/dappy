package web

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"dappy/internal/audit"
	"dappy/internal/auth"
	"dappy/internal/directory"
	"dappy/internal/management"
	"dappy/internal/pki"

	"github.com/go-ldap/ldap/v3"
)

//go:embed templates/*.html static/*
var assets embed.FS

type Server struct {
	store                  directory.Store
	authenticator          directory.Authenticator
	sessions               *auth.Sessions
	templates              *template.Template
	mux                    *http.ServeMux
	authenticationDisabled bool
	secureCookies          bool
	operationalStore       OperationalStore
	certificateRepository  pki.Repository
}

type OperationalStore interface {
	management.RootRepository
	management.PolicyRepository
	management.LinkRepository
	management.CatalogRepository
	audit.Repository
	Ping(context.Context) error
}
type pageData struct {
	Title, Section, Query, Status, Flash string
	Users                                []directory.User
	User                                 directory.User
	Groups                               []directory.Group
	Group                                directory.Group
	Computers                            []directory.Computer
	Computer                             directory.Computer
	Stats                                stats
	Errors                               map[string]string
	Editing                              bool
	Schema                               directory.SchemaInfo
	Identity                             directory.Identity
	Server                               directory.ServerInfo
	CSRFToken, LoginError                string
	Entries                              []directory.DirectoryEntry
	Entry                                directory.DirectoryEntry
	Classes                              []directory.ObjectClass
	AuxClasses                           []directory.ObjectClass
	SelectedClasses                      []string
	NamingAttributes                     []string
	StructureNodes                       []structureNode
	StructureParent, StructureUpURL      string
	StructureActions                     []structureAction
	Pagination                           pagination
	PageError                            string
	EffectivePolicy                      management.EffectivePolicy
	AppleTranslation, AndroidTranslation management.Translation
	ManagedRoots                         []management.ManagedRoot
	PolicyRevisions                      []management.PolicyRevision
	PolicyRevision                       management.PolicyRevision
	PolicySettings                       []policySettingView
	PlatformMappings                     []platformMappingView
	Catalog                              management.Catalog
	CatalogJSON, ImportJSON              string
	PlatformDefinition                   management.PlatformDefinition
	SettingDefinition                    management.SettingDefinition
	AvailableSettings                    []management.SettingDefinition
	PolicyValueFields                    []policyValueField
	ValueTypes                           []management.ValueType
	ValueModes                           []management.ValueMode
	AuditEvents                          []audit.Event
	DirectoryLinks                       []management.DirectoryLink
	Certificates                         []certificateView
}
type stats struct{ Users, ActiveUsers, Groups, Computers, ActiveComputers int }
type structureAction struct{ Label, URL string }
type structureNode struct {
	directory.DirectoryEntry
	BrowseURL, DetailsURL, Kind, Icon, Style string
}
type pagination struct {
	Page, Count, Total   int
	PreviousURL, NextURL string
}
type directoryPathPart struct {
	Label, URL string
	Current    bool
}
type directoryPathView struct {
	Parts []directoryPathPart
	UpURL string
}
type certificateView struct {
	ID, Name, Purpose, SerialNumber, State string
	NotAfter, CreatedAt                    time.Time
	Revoked                                bool
}
type policySettingView struct {
	Key, Label, Value, EditURL, DeleteURL string
}
type platformMappingView struct {
	Key, DisplayName, URL string
	Active                bool
	Translation           management.Translation
}
type policyValueField struct {
	Name, Label, Value, Help, InputType string
	Options                             []string
	Multiple, Required                  bool
}

type Option func(*Server)

func WithSecureCookies(secure bool) Option {
	return func(s *Server) { s.sessions = auth.NewSessions(8*time.Hour, secure); s.secureCookies = secure }
}
func WithAuthenticationDisabled() Option { return func(s *Server) { s.authenticationDisabled = true } }
func WithOperationalStore(store OperationalStore) Option {
	return func(s *Server) { s.operationalStore = store }
}
func WithCertificateRepository(repository pki.Repository) Option {
	return func(s *Server) { s.certificateRepository = repository }
}

func New(store directory.Store, options ...Option) (*Server, error) {
	funcs := template.FuncMap{"initials": initials, "relativeTime": relativeTime, "date": func(t time.Time) string {
		if t.IsZero() {
			return "Never"
		}
		return t.Format("2 Jan 2006")
	}, "timestamp": func(t time.Time) string {
		if t.IsZero() {
			return "Unknown"
		}
		return t.Local().Format("2 Jan 2006 15:04:05 MST")
	}, "selected": func(a, b any) bool { return fmt.Sprint(a) == fmt.Sprint(b) }, "friendly": directory.FriendlyName, "directoryPath": directoryPath, "locationPath": locationPath, "valueMapText": func(values map[string]string) string {
		keys := make([]string, 0, len(values))
		for key := range values {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		lines := make([]string, 0, len(keys))
		for _, key := range keys {
			lines = append(lines, key+"="+values[key])
		}
		return strings.Join(lines, "\n")
	}, "linesText": func(values []string) string {
		return strings.Join(values, "\n")
	}, "platformMapping": func(setting management.SettingDefinition, key management.Platform) management.PlatformMapping {
		for _, mapping := range setting.Mappings {
			if mapping.Platform == key {
				return mapping
			}
		}
		return management.PlatformMapping{Platform: key}
	}, "platformName": func(catalog management.Catalog, key management.Platform) string {
		if platform, ok := catalog.Platform(key); ok {
			return platform.DisplayName
		}
		return string(key)
	}}
	t, err := template.New("layout.html").Funcs(funcs).ParseFS(assets, "templates/*.html")
	if err != nil {
		return nil, err
	}
	authenticator, ok := store.(directory.Authenticator)
	if !ok {
		return nil, errors.New("directory store does not support authentication")
	}
	s := &Server{store: store, authenticator: authenticator, sessions: auth.NewSessions(8*time.Hour, false), templates: t, mux: http.NewServeMux()}
	for _, option := range options {
		option(s)
	}
	s.routes()
	return s, nil
}
func (s *Server) Handler() http.Handler {
	return securityHeaders(s.authentication(s.mux), s.secureCookies)
}
func (s *Server) routes() {
	static, _ := fs.Sub(assets, "static")
	s.mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(static))))
	s.mux.HandleFunc("GET /{$}", s.dashboard)
	s.mux.HandleFunc("GET /users", s.users)
	s.mux.HandleFunc("GET /users/new", s.userNew)
	s.mux.HandleFunc("POST /users", s.userCreate)
	s.mux.HandleFunc("GET /users/{id}", s.userDetail)
	s.mux.HandleFunc("GET /users/{id}/edit", s.userEdit)
	s.mux.HandleFunc("POST /users/{id}", s.userUpdate)
	s.mux.HandleFunc("POST /users/{id}/delete", s.userDelete)
	s.mux.HandleFunc("GET /groups", s.groups)
	s.mux.HandleFunc("GET /groups/{id}", s.groupDetail)
	s.mux.HandleFunc("GET /computers", s.computers)
	s.mux.HandleFunc("GET /computers/new", s.computerNew)
	s.mux.HandleFunc("POST /computers", s.computerCreate)
	s.mux.HandleFunc("GET /computers/{id}", s.computerDetail)
	s.mux.HandleFunc("GET /computers/{id}/policy", s.computerPolicy)
	s.mux.HandleFunc("GET /computers/{id}/edit", s.computerEdit)
	s.mux.HandleFunc("POST /computers/{id}", s.computerUpdate)
	s.mux.HandleFunc("POST /computers/{id}/delete", s.computerDelete)
	s.mux.HandleFunc("GET /structure", s.structure)
	s.mux.HandleFunc("GET /directory", s.directoryEntries)
	s.mux.HandleFunc("GET /directory/new", s.directoryNew)
	s.mux.HandleFunc("POST /directory", s.directoryCreate)
	s.mux.HandleFunc("GET /directory/{id}/ldif", s.directoryLDIF)
	s.mux.HandleFunc("GET /directory/{id}", s.directoryDetail)
	s.mux.HandleFunc("GET /directory/{id}/edit", s.directoryEdit)
	s.mux.HandleFunc("POST /directory/{id}", s.directoryUpdate)
	s.mux.HandleFunc("POST /directory/{id}/delete", s.directoryDelete)
	s.mux.HandleFunc("GET /directory-schema", s.schemaPage)
	s.mux.HandleFunc("GET /server-status", s.serverStatus)
	s.mux.HandleFunc("GET /policies", s.policies)
	s.mux.HandleFunc("GET /policies/new", s.policyNew)
	s.mux.HandleFunc("POST /policies", s.policyCreate)
	s.mux.HandleFunc("POST /policies/import", s.policyImport)
	s.mux.HandleFunc("GET /policies/{id}", s.policyDetail)
	s.mux.HandleFunc("GET /policies/{id}/edit", s.policyEdit)
	s.mux.HandleFunc("POST /policies/{id}", s.policyUpdate)
	s.mux.HandleFunc("GET /policies/{id}/export", s.policyExport)
	s.mux.HandleFunc("GET /policies/{id}/settings/new", s.policyValueNew)
	s.mux.HandleFunc("POST /policies/{id}/settings", s.policyValueCreate)
	s.mux.HandleFunc("GET /policies/{id}/settings/{key}/edit", s.policyValueEdit)
	s.mux.HandleFunc("POST /policies/{id}/settings/{key}", s.policyValueUpdate)
	s.mux.HandleFunc("POST /policies/{id}/settings/{key}/delete", s.policyValueDelete)
	s.mux.HandleFunc("GET /policy-catalog", s.policyCatalog)
	s.mux.HandleFunc("POST /policy-catalog", s.policyCatalogImport)
	s.mux.HandleFunc("GET /policy-catalog/platforms/new", s.policyPlatformNew)
	s.mux.HandleFunc("POST /policy-catalog/platforms", s.policyPlatformCreate)
	s.mux.HandleFunc("GET /policy-catalog/platforms/{key}/edit", s.policyPlatformEdit)
	s.mux.HandleFunc("POST /policy-catalog/platforms/{key}", s.policyPlatformUpdate)
	s.mux.HandleFunc("POST /policy-catalog/platforms/{key}/delete", s.policyPlatformDelete)
	s.mux.HandleFunc("GET /policy-catalog/settings/new", s.policySettingNew)
	s.mux.HandleFunc("POST /policy-catalog/settings", s.policySettingCreate)
	s.mux.HandleFunc("GET /policy-catalog/settings/{key}/edit", s.policySettingEdit)
	s.mux.HandleFunc("POST /policy-catalog/settings/{key}", s.policySettingUpdate)
	s.mux.HandleFunc("POST /policy-catalog/settings/{key}/delete", s.policySettingDelete)
	s.mux.HandleFunc("GET /managed-roots", s.managedRoots)
	s.mux.HandleFunc("POST /managed-roots", s.managedRootCreate)
	s.mux.HandleFunc("POST /managed-roots/{id}/delete", s.managedRootDelete)
	s.mux.HandleFunc("POST /managed-roots/check-links", s.checkDirectoryLinks)
	s.mux.HandleFunc("GET /certificates", s.certificates)
	s.mux.HandleFunc("POST /certificates/{id}/revoke", s.certificateRevoke)
	s.mux.HandleFunc("GET /audit", s.auditEvents)
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if _, err := s.store.EntryPage("", nil, directory.PageRequest{Size: 1}); err != nil {
			http.Error(w, "directory unavailable", http.StatusServiceUnavailable)
			return
		}
		if s.operationalStore != nil {
			if err := s.operationalStore.Ping(r.Context()); err != nil {
				http.Error(w, "operational database unavailable", http.StatusServiceUnavailable)
				return
			}
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	s.mux.HandleFunc("GET /login", s.loginPage)
	s.mux.HandleFunc("POST /login", s.login)
	s.mux.HandleFunc("POST /logout", s.logout)
}
func (s *Server) render(w http.ResponseWriter, r *http.Request, name string, data pageData) {
	data.Schema = s.store.Schema()
	if data.Server.Name == "" {
		data.Server, _ = s.store.ServerInfo()
	}
	if data.Server.Name == "" {
		data.Server.Name = "Directory server"
	}
	if session, ok := auth.SessionFromContext(r.Context()); ok {
		data.Identity = session.Identity
		data.CSRFToken = session.CSRFToken
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.templates.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, "The page could not be rendered.", http.StatusInternalServerError)
	}
}
func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	const overviewEntryLimit = 5

	users := s.store.Users("", "")
	groups, groupErr := s.dashboardGroups()
	computers := s.store.Computers("", "")
	st := stats{Users: len(users), Groups: len(groups), Computers: len(computers)}
	for _, v := range users {
		if v.Status == directory.StatusActive {
			st.ActiveUsers++
		}
	}
	for _, v := range computers {
		if v.Status == directory.StatusActive {
			st.ActiveComputers++
		}
	}
	if len(users) > overviewEntryLimit {
		users = users[:overviewEntryLimit]
	}
	if len(computers) > overviewEntryLimit {
		computers = computers[:overviewEntryLimit]
	}
	if len(groups) > overviewEntryLimit {
		groups = groups[:overviewEntryLimit]
	}
	data := pageData{
		Title:     "Overview",
		Section:   "dashboard",
		Users:     users,
		Groups:    groups,
		Computers: computers,
		Stats:     st,
		Flash:     r.URL.Query().Get("notice"),
	}
	if groupErr != nil {
		data.PageError = "Dappy could not read the Group entries."
	}
	s.render(w, r, "dashboard.html", data)
}

func (s *Server) dashboardGroups() ([]directory.Group, error) {
	const pageSize = 500

	groups := []directory.Group{}
	request := directory.PageRequest{Size: pageSize}
	for {
		page, err := s.store.GroupPage("", request)
		if err != nil {
			return groups, err
		}
		groups = append(groups, page.Items...)
		if len(page.NextCookie) == 0 {
			break
		}
		request.Cookie = page.NextCookie
	}
	slices.SortFunc(groups, func(a, b directory.Group) int {
		return strings.Compare(a.Name, b.Name)
	})
	return groups, nil
}

func (s *Server) users(w http.ResponseWriter, r *http.Request) {
	q, st := r.URL.Query().Get("q"), r.URL.Query().Get("status")
	page, err := s.store.UserPage(q, st, directoryPageRequest(r))
	data := pageData{Title: "People", Section: "users", Query: q, Status: st, Users: page.Items, Flash: r.URL.Query().Get("notice"), Pagination: paginationFor(r, page.NextCookie, len(page.Items), page.Total)}
	if err != nil {
		data.PageError = "Dappy could not read the people entries."
	}
	s.render(w, r, "users.html", data)
}
func (s *Server) userDetail(w http.ResponseWriter, r *http.Request) {
	v, ok := s.store.User(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.trackDirectoryLink(r.Context(), v.ID, "person")
	s.render(w, r, "user-detail.html", pageData{Title: v.DisplayName, Section: "users", User: v, Flash: r.URL.Query().Get("notice")})
}

func (s *Server) groups(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("q")
	page, err := s.store.GroupPage(query, directoryPageRequest(r))
	data := pageData{Title: "Groups", Section: "groups", Query: query, Groups: page.Items, Pagination: paginationFor(r, page.NextCookie, len(page.Items), page.Total)}
	if err != nil {
		data.PageError = "Dappy could not read the Group entries."
	}
	s.render(w, r, "groups.html", data)
}

func (s *Server) groupDetail(w http.ResponseWriter, r *http.Request) {
	group, ok := s.store.Group(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.trackDirectoryLink(r.Context(), group.ID, "group")
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	const pageSize = 50
	total := len(group.Members)
	start := min((page-1)*pageSize, total)
	end := min(start+pageSize, total)
	group.Members = group.Members[start:end]
	s.render(w, r, "group-detail.html", pageData{Title: group.Name, Section: "groups", Group: group, Pagination: offsetPagination(r, page, pageSize, total)})
}
func (s *Server) userNew(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "user-form.html", pageData{Title: "Add person", Section: "users", User: directory.User{Status: directory.StatusActive, LoginShell: "/bin/bash"}})
}
func userInput(r *http.Request) directory.UserInput {
	return directory.UserInput{Username: strings.TrimSpace(r.FormValue("username")), FirstName: strings.TrimSpace(r.FormValue("first_name")), LastName: strings.TrimSpace(r.FormValue("last_name")), Email: strings.TrimSpace(r.FormValue("email")), Department: strings.TrimSpace(r.FormValue("department")), Title: strings.TrimSpace(r.FormValue("title")), Phone: strings.TrimSpace(r.FormValue("phone")), UIDNumber: strings.TrimSpace(r.FormValue("uid_number")), GIDNumber: strings.TrimSpace(r.FormValue("gid_number")), HomeFolder: strings.TrimSpace(r.FormValue("home_folder")), LoginShell: strings.TrimSpace(r.FormValue("login_shell")), Status: directory.Status(r.FormValue("status"))}
}
func validateUser(v directory.UserInput, schema directory.SchemaInfo) map[string]string {
	e := map[string]string{}
	if v.FirstName == "" {
		e["first_name"] = "Enter a first name."
	}
	if v.LastName == "" {
		e["last_name"] = "Enter a last name."
	}
	if v.Username == "" {
		e["username"] = "Enter a username."
	}
	if v.Email == "" || !strings.Contains(v.Email, "@") {
		e["email"] = "Enter a valid email address."
	}
	if v.Status != directory.StatusActive && v.Status != directory.StatusDisabled {
		e["status"] = "Select a valid status."
	}
	if v.UIDNumber != "" {
		if _, err := strconv.ParseUint(v.UIDNumber, 10, 32); err != nil {
			e["uid_number"] = "Enter a whole Linux user ID."
		}
	}
	if v.GIDNumber != "" {
		if _, err := strconv.ParseUint(v.GIDNumber, 10, 32); err != nil {
			e["gid_number"] = "Enter a whole primary group ID."
		}
	}
	if schema.Live && schema.LinuxAccountClass != "" {
		if v.UIDNumber == "" {
			e["uid_number"] = "Enter a Linux user ID."
		}
		if v.GIDNumber == "" {
			e["gid_number"] = "Enter a primary group ID."
		}
		if v.HomeFolder == "" {
			e["home_folder"] = "Enter a home folder."
		}
		if v.LoginShell == "" {
			e["login_shell"] = "Enter a login shell."
		}
	}
	return e
}
func userFromInput(v directory.UserInput) directory.User {
	return directory.User{Username: v.Username, FirstName: v.FirstName, LastName: v.LastName, DisplayName: strings.TrimSpace(v.FirstName + " " + v.LastName), Email: v.Email, Department: v.Department, Title: v.Title, Phone: v.Phone, Status: v.Status, UIDNumber: v.UIDNumber, GIDNumber: v.GIDNumber, HomeFolder: v.HomeFolder, LoginShell: v.LoginShell}
}
func (s *Server) userCreate(w http.ResponseWriter, r *http.Request) {
	v := userInput(r)
	if e := validateUser(v, s.store.Schema()); len(e) > 0 {
		s.render(w, r, "user-form.html", pageData{Title: "Add person", Section: "users", User: userFromInput(v), Errors: e})
		return
	}
	u, err := s.store.CreateUser(v)
	if err != nil {
		s.render(w, r, "user-form.html", pageData{Title: "Add person", Section: "users", User: userFromInput(v), PageError: "The server rejected the new person: " + friendlyLDAPError(err)})
		return
	}
	s.recordAudit(r, "create", "person", u.ID, u.DisplayName, "success", u.DN)
	redirect(w, r, "/users/"+u.ID, "Person created.")
}
func (s *Server) userEdit(w http.ResponseWriter, r *http.Request) {
	v, ok := s.store.User(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.render(w, r, "user-form.html", pageData{Title: "Edit " + v.DisplayName, Section: "users", User: v, Editing: true})
}
func (s *Server) userUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	v := userInput(r)
	if e := validateUser(v, s.store.Schema()); len(e) > 0 {
		u := userFromInput(v)
		u.ID = id
		s.render(w, r, "user-form.html", pageData{Title: "Edit " + u.DisplayName, Section: "users", User: u, Errors: e, Editing: true})
		return
	}
	updated, err := s.store.UpdateUser(id, v)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s.recordAudit(r, "update", "person", id, updated.DisplayName, "success", updated.DN)
	redirect(w, r, "/users/"+id, "Person updated.")
}
func (s *Server) userDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteUser(id); err != nil {
		http.NotFound(w, r)
		return
	}
	s.recordAudit(r, "delete", "person", id, "", "success", "")
	redirect(w, r, "/users", "Person deleted.")
}
func (s *Server) computers(w http.ResponseWriter, r *http.Request) {
	q, st := r.URL.Query().Get("q"), r.URL.Query().Get("status")
	page, err := s.store.ComputerPage(q, st, directoryPageRequest(r))
	data := pageData{Title: "Devices", Section: "computers", Query: q, Status: st, Computers: page.Items, Flash: r.URL.Query().Get("notice"), Pagination: paginationFor(r, page.NextCookie, len(page.Items), page.Total)}
	if err != nil {
		data.PageError = "Dappy could not read the device entries."
	}
	s.render(w, r, "computers.html", data)
}
func (s *Server) computerDetail(w http.ResponseWriter, r *http.Request) {
	v, ok := s.store.Computer(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.trackDirectoryLink(r.Context(), v.ID, "device")
	s.render(w, r, "computer-detail.html", pageData{Title: v.Name, Section: "computers", Computer: v, Flash: r.URL.Query().Get("notice")})
}

func (s *Server) computerPolicy(w http.ResponseWriter, r *http.Request) {
	device, ok := s.store.Computer(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	rootDNs := []string{s.store.Schema().BaseDN}
	policies := previewPolicies(rootDNs[0], device)
	if s.operationalStore != nil {
		roots, err := s.operationalStore.ManagedRoots(r.Context())
		if err != nil {
			s.render(w, r, "computer-policy.html", pageData{Title: "Management policy for " + device.Name, Section: "computers", Computer: device, PageError: "Dappy could not read management policies."})
			return
		}
		rootDNs = rootDNs[:0]
		policies = policies[:0]
		for _, root := range roots {
			rootDNs = append(rootDNs, root.BaseDN)
			revisions, err := s.operationalStore.Policies(r.Context(), root.ID)
			if err != nil {
				s.render(w, r, "computer-policy.html", pageData{Title: "Management policy for " + device.Name, Section: "computers", Computer: device, PageError: "Dappy could not read management policies."})
				return
			}
			for _, revision := range revisions {
				if revision.Enabled {
					policies = append(policies, revision.Policy)
				}
			}
		}
	}
	effective, err := management.Resolve(
		rootDNs,
		management.Device{ID: device.ID, DN: device.DN, OwnerDN: device.Owner},
		policies,
	)
	data := pageData{Title: "Management policy for " + device.Name, Section: "computers", Computer: device}
	if err != nil {
		data.PageError = "Dappy could not calculate a management policy for this device."
	} else {
		data.EffectivePolicy = effective
		catalog := management.BuiltInCatalog()
		if s.operationalStore != nil {
			if stored, catalogErr := s.operationalStore.Catalog(r.Context()); catalogErr == nil {
				catalog = stored
			}
		}
		// Pass a known Device platform as the final argument when directory
		// discovery provides one. An empty value keeps all catalog platforms.
		data.PlatformMappings = platformMappingViews("/computers/"+url.PathEscape(device.ID)+"/policy", catalog, effective, management.Platform(r.URL.Query().Get("platform")), "")
	}
	s.render(w, r, "computer-policy.html", data)
}

func (s *Server) policies(w http.ResponseWriter, r *http.Request) {
	if s.operationalStore == nil {
		http.Error(w, "Operational storage is unavailable.", http.StatusServiceUnavailable)
		return
	}
	roots, err := s.operationalStore.ManagedRoots(r.Context())
	data := pageData{Title: "Policies", Section: "policies", ManagedRoots: roots, Flash: r.URL.Query().Get("notice")}
	if err != nil {
		data.PageError = "Dappy could not read managed roots."
	} else {
		for _, root := range roots {
			revisions, readErr := s.operationalStore.Policies(r.Context(), root.ID)
			if readErr != nil {
				data.PageError = "Dappy could not read policies."
				break
			}
			data.PolicyRevisions = append(data.PolicyRevisions, revisions...)
		}
	}
	s.render(w, r, "policies.html", data)
}

func (s *Server) policyNew(w http.ResponseWriter, r *http.Request) {
	s.renderPolicyForm(w, r, management.PolicyRevision{Policy: management.Policy{Scope: management.ScopeRoot}, Enabled: true}, false, nil, "")
}

func (s *Server) policyCreate(w http.ResponseWriter, r *http.Request) {
	revision, validation := s.policyInput(r)
	if len(validation) > 0 {
		s.renderPolicyForm(w, r, revision, false, validation, "")
		return
	}
	id, err := randomWebID()
	if err != nil {
		s.renderPolicyForm(w, r, revision, false, nil, "Dappy could not create a policy identifier.")
		return
	}
	revision.Policy.ID, revision.Revision = id, 1
	revision.CreatedBy = auditActor(r)
	if err := s.operationalStore.PutPolicyRevision(r.Context(), revision); err != nil {
		s.renderPolicyForm(w, r, revision, false, nil, "Dappy could not store the policy.")
		return
	}
	s.recordAudit(r, "create", "policy", id, revision.Policy.Name, "success", "revision 1")
	redirect(w, r, "/policies/"+id, "Policy created.")
}

func (s *Server) policyDetail(w http.ResponseWriter, r *http.Request) {
	revisions, err := s.operationalStore.PolicyRevisions(r.Context(), r.PathValue("id"))
	if err != nil || len(revisions) == 0 {
		http.NotFound(w, r)
		return
	}
	data := pageData{Title: revisions[0].Policy.Name, Section: "policies", PolicyRevision: revisions[0], PolicyRevisions: revisions, Flash: r.URL.Query().Get("notice")}
	effective := management.EffectivePolicy{RootDN: revisions[0].Policy.RootDN, Settings: make([]management.ResolvedSetting, 0, len(revisions[0].Policy.Settings))}
	for _, setting := range revisions[0].Policy.Settings {
		effective.Settings = append(effective.Settings, management.ResolvedSetting{Key: setting.Key, Value: setting.Value, Values: setting.ValuesList(), Variants: setting.Variants, Policy: revisions[0].Policy.Name, Scope: revisions[0].Policy.Scope, ScopeDN: revisions[0].Policy.ScopeDN})
	}
	catalog, catalogErr := s.operationalStore.Catalog(r.Context())
	if catalogErr == nil {
		for _, setting := range revisions[0].Policy.Settings {
			label := string(setting.Key)
			if definition, exists := catalog.Definition(setting.Key); exists {
				label = definition.Label
			}
			baseURL := "/policies/" + revisions[0].Policy.ID + "/settings/" + url.PathEscape(string(setting.Key))
			data.PolicySettings = append(data.PolicySettings, policySettingView{Key: string(setting.Key), Label: label, Value: policySettingDisplayValue(setting, catalog), EditURL: baseURL + "/edit", DeleteURL: baseURL + "/delete"})
		}
		data.PlatformMappings = platformMappingViews("/policies/"+revisions[0].Policy.ID, catalog, effective, management.Platform(r.URL.Query().Get("platform")), "")
	} else {
		for _, setting := range revisions[0].Policy.Settings {
			baseURL := "/policies/" + revisions[0].Policy.ID + "/settings/" + url.PathEscape(string(setting.Key))
			data.PolicySettings = append(data.PolicySettings, policySettingView{Key: string(setting.Key), Label: string(setting.Key), Value: setting.DisplayValue(), EditURL: baseURL + "/edit", DeleteURL: baseURL + "/delete"})
		}
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	const settingsPageSize = 50
	settingsTotal := len(data.PolicySettings)
	start := min((page-1)*settingsPageSize, settingsTotal)
	end := min(start+settingsPageSize, settingsTotal)
	data.PolicySettings = data.PolicySettings[start:end]
	data.Pagination = offsetPagination(r, page, settingsPageSize, settingsTotal)
	s.render(w, r, "policy-detail.html", data)
}

func platformMappingViews(baseURL string, catalog management.Catalog, effective management.EffectivePolicy, requested, restrictedTo management.Platform) []platformMappingView {
	platforms := make([]management.PlatformDefinition, 0, len(catalog.Platforms))
	for _, platform := range catalog.Platforms {
		if restrictedTo == "" || platform.Key == restrictedTo {
			platforms = append(platforms, platform)
		}
	}
	activePlatform := requested
	if !slices.ContainsFunc(platforms, func(platform management.PlatformDefinition) bool { return platform.Key == activePlatform }) && len(platforms) > 0 {
		activePlatform = platforms[0].Key
	}
	views := make([]platformMappingView, 0, len(platforms))
	for _, platform := range platforms {
		views = append(views, platformMappingView{
			Key:         string(platform.Key),
			DisplayName: platform.DisplayName,
			URL:         baseURL + "?platform=" + url.QueryEscape(string(platform.Key)),
			Active:      platform.Key == activePlatform,
			Translation: catalog.Translate(effective, platform.Key),
		})
	}
	return views
}

func policySettingDisplayValue(setting management.Setting, catalog management.Catalog) string {
	if len(setting.Variants) == 0 {
		return setting.DisplayValue()
	}
	parts := make([]string, 0, len(setting.Variants))
	for _, variant := range setting.Variants {
		label := "Shared"
		if variant.Platform != "" {
			label = string(variant.Platform)
			if platform, exists := catalog.Platform(variant.Platform); exists {
				label = platform.DisplayName
			}
		}
		parts = append(parts, label+": "+strings.Join(variant.Values, ", "))
	}
	return strings.Join(parts, "; ")
}

func (s *Server) policyEdit(w http.ResponseWriter, r *http.Request) {
	revisions, err := s.operationalStore.PolicyRevisions(r.Context(), r.PathValue("id"))
	if err != nil || len(revisions) == 0 {
		http.NotFound(w, r)
		return
	}
	s.renderPolicyForm(w, r, revisions[0], true, nil, "")
}

func (s *Server) policyUpdate(w http.ResponseWriter, r *http.Request) {
	existing, err := s.operationalStore.PolicyRevisions(r.Context(), r.PathValue("id"))
	if err != nil || len(existing) == 0 {
		http.NotFound(w, r)
		return
	}
	revision, validation := s.policyInput(r)
	revision.Policy.ID = existing[0].Policy.ID
	revision.Policy.Settings = existing[0].Policy.Settings
	revision.Revision = existing[0].Revision + 1
	revision.CreatedBy = auditActor(r)
	if len(validation) > 0 {
		s.renderPolicyForm(w, r, revision, true, validation, "")
		return
	}
	if err := s.operationalStore.PutPolicyRevision(r.Context(), revision); err != nil {
		s.renderPolicyForm(w, r, revision, true, nil, "Dappy could not store the policy revision.")
		return
	}
	s.recordAudit(r, "revise", "policy", revision.Policy.ID, revision.Policy.Name, "success", fmt.Sprintf("revision %d", revision.Revision))
	redirect(w, r, "/policies/"+revision.Policy.ID, "Policy revision saved.")
}

func (s *Server) renderPolicyForm(w http.ResponseWriter, r *http.Request, revision management.PolicyRevision, editing bool, validation map[string]string, pageError string) {
	roots, _ := s.operationalStore.ManagedRoots(r.Context())
	catalog, _ := s.operationalStore.Catalog(r.Context())
	s.render(w, r, "policy-form.html", pageData{Title: "Policy", Section: "policies", PolicyRevision: revision, ManagedRoots: roots, Catalog: catalog, Editing: editing, Errors: validation, PageError: pageError})
}

func (s *Server) policyInput(r *http.Request) (management.PolicyRevision, map[string]string) {
	policy := management.Policy{Name: strings.TrimSpace(r.FormValue("name")), Scope: management.ScopeKind(r.FormValue("scope")), ScopeDN: strings.TrimSpace(r.FormValue("scope_dn")), ScopeID: strings.TrimSpace(r.FormValue("scope_id"))}
	revision := management.PolicyRevision{Policy: policy, RootID: r.FormValue("root_id"), Enabled: r.FormValue("enabled") == "true"}
	validation := map[string]string{}
	if policy.Name == "" {
		validation["name"] = "Enter a policy name."
	}
	roots, err := s.operationalStore.ManagedRoots(r.Context())
	rootIndex := slices.IndexFunc(roots, func(root management.ManagedRoot) bool { return root.ID == revision.RootID })
	if err != nil || rootIndex < 0 {
		validation["root_id"] = "Select a managed root."
	} else {
		revision.Policy.RootDN = roots[rootIndex].BaseDN
	}
	if policy.Scope != management.ScopeRoot && policy.Scope != management.ScopeContainer && policy.Scope != management.ScopeGroup && policy.Scope != management.ScopePerson && policy.Scope != management.ScopeDevice && policy.Scope != management.ScopeException {
		validation["scope"] = "Select a valid scope."
	}
	if policy.Scope == management.ScopeRoot {
		revision.Policy.ScopeDN = revision.Policy.RootDN
	} else if policy.Scope == management.ScopeGroup {
		if policy.ScopeID == "" {
			validation["scope_id"] = "Enter a group identifier."
		}
	} else if policy.ScopeDN == "" {
		validation["scope_dn"] = "Enter a directory location."
	}
	return revision, validation
}

func validatePolicyValue(definition management.SettingDefinition, value string) error {
	if len(definition.AllowedValues) > 0 && !slices.Contains(definition.AllowedValues, value) {
		return errors.New("Enter an allowed value.")
	}
	switch definition.ValueType {
	case management.ValueBoolean:
		if len(definition.AllowedValues) == 0 && value != "true" && value != "false" {
			return errors.New("Enter true or false.")
		}
	case management.ValueInteger:
		if _, err := strconv.ParseInt(value, 10, 64); err != nil {
			return errors.New("Enter a whole number.")
		}
	case management.ValueDecimal:
		if _, err := strconv.ParseFloat(value, 64); err != nil {
			return errors.New("Enter a number.")
		}
	case management.ValueURL:
		parsed, err := url.ParseRequestURI(value)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
			return errors.New("Enter a complete URL, including its scheme.")
		}
	case management.ValueDate:
		if _, err := time.Parse("2006-01-02", value); err != nil {
			return errors.New("Enter a date as YYYY-MM-DD.")
		}
	case management.ValueDateTime:
		if _, err := time.Parse(time.RFC3339, value); err != nil {
			return errors.New("Enter a date and time in RFC 3339 format.")
		}
	case management.ValueDuration:
		if _, err := time.ParseDuration(value); err != nil {
			return errors.New("Enter a duration such as 30m or 8h.")
		}
	case management.ValueVersion:
		if !validVersion(value) {
			return errors.New("Use letters, numbers, dots, dashes, or underscores.")
		}
	case management.ValueAppID:
		if strings.ContainsAny(value, " \t\r\n") {
			return errors.New("An application identifier cannot contain spaces.")
		}
	}
	return nil
}

func validVersion(value string) bool {
	if value == "" || len(value) > 100 {
		return false
	}
	for _, character := range value {
		if (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z') || (character >= '0' && character <= '9') || character == '.' || character == '-' || character == '_' || character == '+' {
			continue
		}
		return false
	}
	return true
}

func (s *Server) policyValueNew(w http.ResponseWriter, r *http.Request) {
	revision, catalog, ok := s.policyAndCatalog(w, r)
	if !ok {
		return
	}
	key := management.SettingKey(r.URL.Query().Get("setting"))
	if key == "" {
		query := strings.TrimSpace(r.URL.Query().Get("q"))
		existing := map[management.SettingKey]bool{}
		for _, setting := range revision.Policy.Settings {
			existing[setting.Key] = true
		}
		available := make([]management.SettingDefinition, 0, len(catalog.Settings))
		for _, definition := range catalog.Settings {
			if !existing[definition.Key] && (query == "" || strings.Contains(strings.ToLower(definition.Label+" "+string(definition.Key)), strings.ToLower(query))) {
				available = append(available, definition)
			}
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page < 1 {
			page = 1
		}
		const pageSize = 50
		start := min((page-1)*pageSize, len(available))
		end := min(start+pageSize, len(available))
		s.render(w, r, "policy-setting-picker.html", pageData{Title: "Add policy setting", Section: "policies", Query: query, PolicyRevision: revision, AvailableSettings: available[start:end], Pagination: offsetPagination(r, page, pageSize, len(available))})
		return
	}
	definition, exists := catalog.Definition(key)
	if !exists || slices.ContainsFunc(revision.Policy.Settings, func(setting management.Setting) bool { return setting.Key == key }) {
		http.NotFound(w, r)
		return
	}
	s.renderPolicyValueForm(w, r, revision, catalog, definition, management.Setting{Key: key}, false, nil, "")
}

func (s *Server) policyValueCreate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	revision, catalog, ok := s.policyAndCatalog(w, r)
	if !ok {
		return
	}
	key := management.SettingKey(r.FormValue("setting_key"))
	definition, exists := catalog.Definition(key)
	if !exists || slices.ContainsFunc(revision.Policy.Settings, func(setting management.Setting) bool { return setting.Key == key }) {
		http.NotFound(w, r)
		return
	}
	setting, validation := policyValueInput(r, definition, catalog)
	if len(validation) > 0 {
		s.renderPolicyValueForm(w, r, revision, catalog, definition, setting, false, validation, "")
		return
	}
	revision.Policy.Settings = append(revision.Policy.Settings, setting)
	if err := s.storePolicyValueRevision(r, &revision, "add", setting.Key); err != nil {
		s.renderPolicyValueForm(w, r, revision, catalog, definition, setting, false, nil, "Dappy could not store the setting revision.")
		return
	}
	redirect(w, r, "/policies/"+revision.Policy.ID, "Setting added in a new revision.")
}

func (s *Server) policyValueEdit(w http.ResponseWriter, r *http.Request) {
	revision, catalog, ok := s.policyAndCatalog(w, r)
	if !ok {
		return
	}
	key := management.SettingKey(r.PathValue("key"))
	index := slices.IndexFunc(revision.Policy.Settings, func(setting management.Setting) bool { return setting.Key == key })
	definition, exists := catalog.Definition(key)
	if index < 0 || !exists {
		http.NotFound(w, r)
		return
	}
	s.renderPolicyValueForm(w, r, revision, catalog, definition, revision.Policy.Settings[index], true, nil, "")
}

func (s *Server) policyValueUpdate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	revision, catalog, ok := s.policyAndCatalog(w, r)
	if !ok {
		return
	}
	key := management.SettingKey(r.PathValue("key"))
	index := slices.IndexFunc(revision.Policy.Settings, func(setting management.Setting) bool { return setting.Key == key })
	definition, exists := catalog.Definition(key)
	if index < 0 || !exists {
		http.NotFound(w, r)
		return
	}
	setting, validation := policyValueInput(r, definition, catalog)
	if len(validation) > 0 {
		s.renderPolicyValueForm(w, r, revision, catalog, definition, setting, true, validation, "")
		return
	}
	revision.Policy.Settings[index] = setting
	if err := s.storePolicyValueRevision(r, &revision, "edit", setting.Key); err != nil {
		s.renderPolicyValueForm(w, r, revision, catalog, definition, setting, true, nil, "Dappy could not store the setting revision.")
		return
	}
	redirect(w, r, "/policies/"+revision.Policy.ID, "Setting updated in a new revision.")
}

func (s *Server) policyValueDelete(w http.ResponseWriter, r *http.Request) {
	revision, _, ok := s.policyAndCatalog(w, r)
	if !ok {
		return
	}
	key := management.SettingKey(r.PathValue("key"))
	before := len(revision.Policy.Settings)
	revision.Policy.Settings = slices.DeleteFunc(revision.Policy.Settings, func(setting management.Setting) bool { return setting.Key == key })
	if len(revision.Policy.Settings) == before {
		http.NotFound(w, r)
		return
	}
	if err := s.storePolicyValueRevision(r, &revision, "delete", key); err != nil {
		redirect(w, r, "/policies/"+revision.Policy.ID, "Dappy could not delete the setting.")
		return
	}
	redirect(w, r, "/policies/"+revision.Policy.ID, "Setting deleted in a new revision.")
}

func (s *Server) policyAndCatalog(w http.ResponseWriter, r *http.Request) (management.PolicyRevision, management.Catalog, bool) {
	revisions, err := s.operationalStore.PolicyRevisions(r.Context(), r.PathValue("id"))
	if err != nil || len(revisions) == 0 {
		http.NotFound(w, r)
		return management.PolicyRevision{}, management.Catalog{}, false
	}
	catalog, err := s.operationalStore.Catalog(r.Context())
	if err != nil {
		http.Error(w, "Dappy could not read the policy catalog.", http.StatusInternalServerError)
		return management.PolicyRevision{}, management.Catalog{}, false
	}
	return revisions[0], catalog, true
}

func (s *Server) renderPolicyValueForm(w http.ResponseWriter, r *http.Request, revision management.PolicyRevision, catalog management.Catalog, definition management.SettingDefinition, setting management.Setting, editing bool, validation map[string]string, pageError string) {
	s.render(w, r, "policy-value-form.html", pageData{Title: definition.Label, Section: "policies", PolicyRevision: revision, SettingDefinition: definition, PolicyValueFields: policyValueFields(definition, catalog, setting), Editing: editing, Errors: validation, PageError: pageError})
}

func policyValueFields(definition management.SettingDefinition, catalog management.Catalog, setting management.Setting) []policyValueField {
	fields := []policyValueField{}
	if definition.ValueMode == "" || definition.ValueMode == management.ValueShared || definition.ValueMode == management.ValuePlatformOverridable {
		fields = append(fields, newPolicyValueField(definition, "value.shared", "Shared value", setting.VariantValues(""), definition.ValueMode != management.ValuePlatformOverridable))
	}
	if definition.ValueMode == management.ValuePlatformOverridable || definition.ValueMode == management.ValuePlatformRequired {
		legacyValues := []string(nil)
		if definition.ValueMode == management.ValuePlatformRequired && len(setting.Variants) == 0 {
			legacyValues = setting.ValuesList()
		}
		seen := map[management.Platform]bool{}
		for _, mapping := range definition.Mappings {
			if seen[mapping.Platform] {
				continue
			}
			seen[mapping.Platform] = true
			label := string(mapping.Platform)
			if platform, exists := catalog.Platform(mapping.Platform); exists {
				label = platform.DisplayName
			}
			values := setting.VariantValues(mapping.Platform)
			if len(values) == 0 && len(legacyValues) > 0 {
				values = legacyValues
			}
			fields = append(fields, newPolicyValueField(definition, "value.platform."+string(mapping.Platform), label+" value", values, definition.ValueMode == management.ValuePlatformRequired))
		}
	}
	return fields
}

func newPolicyValueField(definition management.SettingDefinition, name, label string, values []string, required bool) policyValueField {
	field := policyValueField{Name: name, Label: label, Multiple: definition.Multiple, Required: required, Options: append([]string(nil), definition.AllowedValues...), InputType: "text", Help: valueTypeHelp(definition.ValueType)}
	if definition.Multiple {
		field.Value = strings.Join(values, "\n")
	} else if len(values) > 0 {
		field.Value = values[0]
	}
	if len(field.Options) == 0 && definition.ValueType == management.ValueBoolean {
		field.Options = []string{"true", "false"}
	}
	if len(field.Options) == 0 {
		switch definition.ValueType {
		case management.ValueInteger:
			field.InputType = "number"
		case management.ValueDecimal:
			field.InputType = "number"
		case management.ValueURL:
			field.InputType = "url"
		case management.ValueDate:
			field.InputType = "date"
		}
	}
	return field
}

func valueTypeHelp(valueType management.ValueType) string {
	switch valueType {
	case management.ValueBoolean:
		return "Select true or false."
	case management.ValueInteger:
		return "Enter a whole number."
	case management.ValueDecimal:
		return "Enter a number. Decimals are permitted."
	case management.ValueVersion:
		return "Enter a version such as 17, 17.4, or 12.1.2."
	case management.ValueAppID:
		return "Enter an application identifier without spaces."
	case management.ValueURL:
		return "Enter a complete URL, including https://."
	case management.ValueDate:
		return "Enter a date as YYYY-MM-DD."
	case management.ValueDateTime:
		return "Enter an RFC 3339 date and time, such as 2026-08-09T17:00:00Z."
	case management.ValueDuration:
		return "Enter a duration such as 30m, 8h, or 168h."
	default:
		return "Enter the setting value."
	}
}

func policyValueInput(r *http.Request, definition management.SettingDefinition, catalog management.Catalog) (management.Setting, map[string]string) {
	setting := management.Setting{Key: definition.Key}
	validation := map[string]string{}
	fields := policyValueFields(definition, catalog, setting)
	for _, field := range fields {
		values := splitLines(r.FormValue(field.Name))
		if !definition.Multiple && len(values) > 1 {
			values = values[:1]
		}
		if len(values) == 0 {
			if field.Required {
				validation[field.Name] = "Enter a value."
			}
			continue
		}
		for _, value := range values {
			if err := validatePolicyValue(definition, value); err != nil {
				validation[field.Name] = err.Error()
				break
			}
		}
		platform := management.Platform(strings.TrimPrefix(field.Name, "value.platform."))
		if field.Name == "value.shared" {
			platform = ""
		}
		setting.Variants = append(setting.Variants, management.SettingVariant{Platform: platform, Values: values})
	}
	if len(setting.Variants) == 0 {
		validation["values"] = "Enter at least one value."
	}
	return setting, validation
}

func (s *Server) storePolicyValueRevision(r *http.Request, revision *management.PolicyRevision, action string, key management.SettingKey) error {
	revision.Revision++
	revision.CreatedAt = time.Time{}
	revision.CreatedBy = auditActor(r)
	if err := s.operationalStore.PutPolicyRevision(r.Context(), *revision); err != nil {
		return err
	}
	s.recordAudit(r, action, "policy setting", string(key), revision.Policy.Name, "success", fmt.Sprintf("policy revision %d", revision.Revision))
	return nil
}

func (s *Server) policyExport(w http.ResponseWriter, r *http.Request) {
	revisions, err := s.operationalStore.PolicyRevisions(r.Context(), r.PathValue("id"))
	if err != nil || len(revisions) == 0 {
		http.NotFound(w, r)
		return
	}
	catalog, _ := s.operationalStore.Catalog(r.Context())
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="dappy-policy.json"`)
	_ = json.NewEncoder(w).Encode(management.PolicyBundle{FormatVersion: management.ExchangeFormatVersion, CatalogID: catalog.ID, ExportedAt: time.Now().UTC(), Policy: revisions[0]})
}

func (s *Server) policyImport(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var bundle management.PolicyBundle
	if err := json.Unmarshal([]byte(r.FormValue("document")), &bundle); err != nil || bundle.FormatVersion != management.ExchangeFormatVersion {
		redirect(w, r, "/policies", "Policy import failed.")
		return
	}
	id, err := randomWebID()
	if err != nil {
		http.Error(w, "Policy import failed.", http.StatusInternalServerError)
		return
	}
	bundle.Policy.Policy.ID, bundle.Policy.Revision = id, 1
	bundle.Policy.CreatedBy = auditActor(r)
	if err := s.operationalStore.PutPolicyRevision(r.Context(), bundle.Policy); err != nil {
		redirect(w, r, "/policies", "Policy import failed.")
		return
	}
	s.recordAudit(r, "import", "policy", id, bundle.Policy.Policy.Name, "success", "portable policy document")
	redirect(w, r, "/policies/"+id, "Policy imported.")
}

func (s *Server) policyCatalog(w http.ResponseWriter, r *http.Request) {
	catalog, err := s.operationalStore.Catalog(r.Context())
	data := pageData{Title: "Policy catalog", Section: "policies", Catalog: catalog, Flash: r.URL.Query().Get("notice")}
	if err != nil {
		data.PageError = "Dappy could not read the policy catalog."
	} else if document, marshalErr := json.MarshalIndent(catalog, "", "  "); marshalErr == nil {
		data.CatalogJSON = string(document)
	}
	s.render(w, r, "policy-catalog.html", data)
}

func (s *Server) policyCatalogImport(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	catalog, err := management.ParseCatalog([]byte(r.FormValue("document")))
	if err != nil {
		s.render(w, r, "policy-catalog.html", pageData{Title: "Policy catalog", Section: "policies", CatalogJSON: r.FormValue("document"), PageError: "The policy catalog is not valid."})
		return
	}
	if err := s.operationalStore.PutCatalog(r.Context(), catalog); err != nil {
		s.render(w, r, "policy-catalog.html", pageData{Title: "Policy catalog", Section: "policies", CatalogJSON: r.FormValue("document"), PageError: "Dappy could not store the policy catalog."})
		return
	}
	s.recordAudit(r, "import", "policy catalog", catalog.ID, catalog.ID, "success", catalog.Revision)
	redirect(w, r, "/policy-catalog", "Policy catalog imported.")
}

func (s *Server) policyPlatformNew(w http.ResponseWriter, r *http.Request) {
	catalog, err := s.operationalStore.Catalog(r.Context())
	if err != nil {
		http.Error(w, "Dappy could not read the policy catalog.", http.StatusInternalServerError)
		return
	}
	s.renderPolicyPlatformForm(w, r, catalog, management.PlatformDefinition{}, false, nil, "")
}

func (s *Server) policyPlatformCreate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	catalog, err := s.operationalStore.Catalog(r.Context())
	if err != nil {
		http.Error(w, "Dappy could not read the policy catalog.", http.StatusInternalServerError)
		return
	}
	platform, validation := policyPlatformInput(r, "")
	if _, exists := catalog.Platform(platform.Key); exists {
		validation["key"] = "This platform name already exists."
	}
	if len(validation) > 0 {
		s.renderPolicyPlatformForm(w, r, catalog, platform, false, validation, "")
		return
	}
	catalog.Platforms = append(catalog.Platforms, platform)
	slices.SortFunc(catalog.Platforms, func(a, b management.PlatformDefinition) int { return strings.Compare(a.DisplayName, b.DisplayName) })
	if err := s.storeCatalogRevision(r, &catalog, "create", "platform", string(platform.Key), platform.DisplayName); err != nil {
		s.renderPolicyPlatformForm(w, r, catalog, platform, false, nil, "Dappy could not store the platform.")
		return
	}
	redirect(w, r, "/policy-catalog", "Platform created.")
}

func (s *Server) policyPlatformEdit(w http.ResponseWriter, r *http.Request) {
	catalog, err := s.operationalStore.Catalog(r.Context())
	if err != nil {
		http.Error(w, "Dappy could not read the policy catalog.", http.StatusInternalServerError)
		return
	}
	platform, exists := catalog.Platform(management.Platform(r.PathValue("key")))
	if !exists {
		http.NotFound(w, r)
		return
	}
	s.renderPolicyPlatformForm(w, r, catalog, platform, true, nil, "")
}

func (s *Server) policyPlatformUpdate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	catalog, err := s.operationalStore.Catalog(r.Context())
	if err != nil {
		http.Error(w, "Dappy could not read the policy catalog.", http.StatusInternalServerError)
		return
	}
	key := management.Platform(r.PathValue("key"))
	index := slices.IndexFunc(catalog.Platforms, func(platform management.PlatformDefinition) bool { return platform.Key == key })
	if index < 0 {
		http.NotFound(w, r)
		return
	}
	platform, validation := policyPlatformInput(r, key)
	if len(validation) > 0 {
		s.renderPolicyPlatformForm(w, r, catalog, platform, true, validation, "")
		return
	}
	catalog.Platforms[index] = platform
	if err := s.storeCatalogRevision(r, &catalog, "edit", "platform", string(key), platform.DisplayName); err != nil {
		s.renderPolicyPlatformForm(w, r, catalog, platform, true, nil, "Dappy could not store the platform.")
		return
	}
	redirect(w, r, "/policy-catalog", "Platform updated.")
}

func (s *Server) policyPlatformDelete(w http.ResponseWriter, r *http.Request) {
	catalog, err := s.operationalStore.Catalog(r.Context())
	if err != nil {
		redirect(w, r, "/policy-catalog", "Dappy could not read the policy catalog.")
		return
	}
	key := management.Platform(r.PathValue("key"))
	platform, exists := catalog.Platform(key)
	if !exists {
		http.NotFound(w, r)
		return
	}
	for _, setting := range catalog.Settings {
		if slices.ContainsFunc(setting.Mappings, func(mapping management.PlatformMapping) bool { return mapping.Platform == key }) {
			redirect(w, r, "/policy-catalog", "Remove this platform from all setting mappings first.")
			return
		}
	}
	catalog.Platforms = slices.DeleteFunc(catalog.Platforms, func(item management.PlatformDefinition) bool { return item.Key == key })
	if err := s.storeCatalogRevision(r, &catalog, "delete", "platform", string(key), platform.DisplayName); err != nil {
		redirect(w, r, "/policy-catalog", "Dappy could not delete the platform.")
		return
	}
	redirect(w, r, "/policy-catalog", "Platform deleted.")
}

func (s *Server) renderPolicyPlatformForm(w http.ResponseWriter, r *http.Request, catalog management.Catalog, platform management.PlatformDefinition, editing bool, validation map[string]string, pageError string) {
	s.render(w, r, "policy-platform-form.html", pageData{Title: "Policy platform", Section: "policies", Catalog: catalog, PlatformDefinition: platform, Editing: editing, Errors: validation, PageError: pageError})
}

func policyPlatformInput(r *http.Request, existingKey management.Platform) (management.PlatformDefinition, map[string]string) {
	key := existingKey
	if key == "" {
		key = management.Platform(strings.ToLower(strings.TrimSpace(r.FormValue("key"))))
	}
	platform := management.PlatformDefinition{Key: key, DisplayName: strings.TrimSpace(r.FormValue("display_name"))}
	validation := map[string]string{}
	if !validCatalogKey(string(platform.Key)) || len(platform.Key) > 64 {
		validation["key"] = "Use 1 to 64 lowercase letters, numbers, dots, dashes, or underscores."
	}
	if platform.DisplayName == "" || len(platform.DisplayName) > 100 {
		validation["display_name"] = "Enter a display name with 1 to 100 characters."
	}
	return platform, validation
}

func (s *Server) policySettingNew(w http.ResponseWriter, r *http.Request) {
	catalog, err := s.operationalStore.Catalog(r.Context())
	if err != nil {
		http.Error(w, "Dappy could not read the policy catalog.", http.StatusInternalServerError)
		return
	}
	s.renderPolicySettingForm(w, r, catalog, management.SettingDefinition{ValueType: management.ValueString, ValueMode: management.ValueShared}, false, nil, "")
}

func (s *Server) policySettingCreate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	catalog, err := s.operationalStore.Catalog(r.Context())
	if err != nil {
		http.Error(w, "Dappy could not read the policy catalog.", http.StatusInternalServerError)
		return
	}
	setting, validation := policySettingInput(r, catalog, "")
	if _, exists := catalog.Definition(setting.Key); exists {
		validation["key"] = "This setting name already exists."
	}
	if len(validation) > 0 {
		s.renderPolicySettingForm(w, r, catalog, setting, false, validation, "")
		return
	}
	catalog.Settings = append(catalog.Settings, setting)
	slices.SortFunc(catalog.Settings, func(a, b management.SettingDefinition) int { return strings.Compare(a.Label, b.Label) })
	if err := s.storeCatalogRevision(r, &catalog, "create", "policy setting", string(setting.Key), setting.Label); err != nil {
		s.renderPolicySettingForm(w, r, catalog, setting, false, nil, "Dappy could not store the setting.")
		return
	}
	redirect(w, r, "/policy-catalog", "Setting created.")
}

func (s *Server) policySettingEdit(w http.ResponseWriter, r *http.Request) {
	catalog, err := s.operationalStore.Catalog(r.Context())
	if err != nil {
		http.Error(w, "Dappy could not read the policy catalog.", http.StatusInternalServerError)
		return
	}
	setting, exists := catalog.Definition(management.SettingKey(r.PathValue("key")))
	if !exists {
		http.NotFound(w, r)
		return
	}
	s.renderPolicySettingForm(w, r, catalog, setting, true, nil, "")
}

func (s *Server) policySettingUpdate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	catalog, err := s.operationalStore.Catalog(r.Context())
	if err != nil {
		http.Error(w, "Dappy could not read the policy catalog.", http.StatusInternalServerError)
		return
	}
	key := management.SettingKey(r.PathValue("key"))
	index := slices.IndexFunc(catalog.Settings, func(setting management.SettingDefinition) bool { return setting.Key == key })
	if index < 0 {
		http.NotFound(w, r)
		return
	}
	setting, validation := policySettingInput(r, catalog, key)
	if len(validation) > 0 {
		s.renderPolicySettingForm(w, r, catalog, setting, true, validation, "")
		return
	}
	catalog.Settings[index] = setting
	if err := s.storeCatalogRevision(r, &catalog, "edit", "policy setting", string(key), setting.Label); err != nil {
		s.renderPolicySettingForm(w, r, catalog, setting, true, nil, "Dappy could not store the setting.")
		return
	}
	redirect(w, r, "/policy-catalog", "Setting updated.")
}

func (s *Server) policySettingDelete(w http.ResponseWriter, r *http.Request) {
	catalog, err := s.operationalStore.Catalog(r.Context())
	if err != nil {
		redirect(w, r, "/policy-catalog", "Dappy could not read the policy catalog.")
		return
	}
	key := management.SettingKey(r.PathValue("key"))
	setting, exists := catalog.Definition(key)
	if !exists {
		http.NotFound(w, r)
		return
	}
	catalog.Settings = slices.DeleteFunc(catalog.Settings, func(item management.SettingDefinition) bool { return item.Key == key })
	if err := s.storeCatalogRevision(r, &catalog, "delete", "policy setting", string(key), setting.Label); err != nil {
		redirect(w, r, "/policy-catalog", "Dappy could not delete the setting.")
		return
	}
	redirect(w, r, "/policy-catalog", "Setting deleted. Existing policy revisions keep their stored values.")
}

func (s *Server) renderPolicySettingForm(w http.ResponseWriter, r *http.Request, catalog management.Catalog, setting management.SettingDefinition, editing bool, validation map[string]string, pageError string) {
	s.render(w, r, "policy-setting-form.html", pageData{Title: "Policy setting", Section: "policies", Catalog: catalog, SettingDefinition: setting, ValueTypes: management.ValueTypes(), ValueModes: management.ValueModes(), Editing: editing, Errors: validation, PageError: pageError})
}

func policySettingInput(r *http.Request, catalog management.Catalog, existingKey management.SettingKey) (management.SettingDefinition, map[string]string) {
	key := existingKey
	if key == "" {
		key = management.SettingKey(strings.ToLower(strings.TrimSpace(r.FormValue("key"))))
	}
	setting := management.SettingDefinition{
		Key:         key,
		Label:       strings.TrimSpace(r.FormValue("display_name")),
		Description: strings.TrimSpace(r.FormValue("description")),
		ValueType:   management.ValueType(r.FormValue("value_type")),
		ValueMode:   management.ValueMode(r.FormValue("value_mode")),
		Multiple:    r.FormValue("multiple") == "true",
	}
	validation := map[string]string{}
	if !validCatalogKey(string(setting.Key)) {
		validation["key"] = "Use 1 to 100 lowercase letters, numbers, dots, dashes, or underscores."
	}
	if setting.Label == "" || len(setting.Label) > 160 {
		validation["display_name"] = "Enter a display name with 1 to 160 characters."
	}
	if !slices.Contains(management.ValueTypes(), setting.ValueType) {
		validation["value_type"] = "Select a valid value type."
	}
	if !slices.Contains(management.ValueModes(), setting.ValueMode) {
		validation["value_mode"] = "Select a valid value mode."
	}
	setting.AllowedValues = splitLines(r.FormValue("allowed_values"))
	if hasDuplicate(setting.AllowedValues) {
		validation["allowed_values"] = "Each allowed value must be unique."
	}
	for _, platform := range catalog.Platforms {
		prefix := "mapping." + string(platform.Key) + "."
		target := strings.TrimSpace(r.FormValue(prefix + "target"))
		minimumOS := strings.TrimSpace(r.FormValue(prefix + "minimum_os"))
		valueMap, err := parseValueMap(r.FormValue(prefix + "value_map"))
		if err != nil {
			validation[prefix+"value_map"] = err.Error()
		}
		if target == "" {
			if minimumOS != "" || len(valueMap) > 0 {
				validation[prefix+"target"] = "Enter a target before other mapping values."
			}
			continue
		}
		setting.Mappings = append(setting.Mappings, management.PlatformMapping{Platform: platform.Key, Target: target, MinimumOS: minimumOS, ValueMap: valueMap})
	}
	return setting, validation
}

func (s *Server) storeCatalogRevision(r *http.Request, catalog *management.Catalog, action, targetType, targetID, targetName string) error {
	now := time.Now().UTC()
	catalog.Revision = now.Format("20060102T150405.000000000Z")
	catalog.GeneratedAt = now
	catalog.Source = management.CatalogSource{Name: "Dappy administrator", Version: catalog.Revision}
	if err := s.operationalStore.PutCatalog(r.Context(), *catalog); err != nil {
		return err
	}
	s.recordAudit(r, action, targetType, targetID, targetName, "success", "catalog revision "+catalog.Revision)
	return nil
}

func validCatalogKey(value string) bool {
	if len(value) < 1 || len(value) > 100 {
		return false
	}
	for _, character := range value {
		if (character >= 'a' && character <= 'z') || (character >= '0' && character <= '9') || character == '.' || character == '-' || character == '_' {
			continue
		}
		return false
	}
	return true
}

func splitLines(value string) []string {
	values := []string{}
	for _, line := range strings.FieldsFunc(value, func(character rune) bool { return character == '\n' || character == '\r' }) {
		if line = strings.TrimSpace(line); line != "" {
			values = append(values, line)
		}
	}
	return values
}

func hasDuplicate(values []string) bool {
	seen := map[string]bool{}
	for _, value := range values {
		if seen[value] {
			return true
		}
		seen[value] = true
	}
	return false
}

func parseValueMap(value string) (map[string]string, error) {
	result := map[string]string{}
	for _, line := range splitLines(value) {
		left, right, found := strings.Cut(line, "=")
		left, right = strings.TrimSpace(left), strings.TrimSpace(right)
		if !found || left == "" || right == "" {
			return result, errors.New("Use one source=target pair per line.")
		}
		if _, exists := result[left]; exists {
			return result, errors.New("Each source value must be unique.")
		}
		result[left] = right
	}
	return result, nil
}

func (s *Server) managedRoots(w http.ResponseWriter, r *http.Request) {
	roots, err := s.operationalStore.ManagedRoots(r.Context())
	links, linkErr := s.operationalStore.DirectoryLinks(r.Context(), "")
	data := pageData{Title: "Managed roots", Section: "policies", ManagedRoots: roots, DirectoryLinks: links, Flash: r.URL.Query().Get("notice")}
	if err != nil || linkErr != nil {
		data.PageError = "Dappy could not read managed roots."
	}
	s.render(w, r, "managed-roots.html", data)
}

func (s *Server) managedRootCreate(w http.ResponseWriter, r *http.Request) {
	name, baseDN := strings.TrimSpace(r.FormValue("name")), strings.TrimSpace(r.FormValue("base_dn"))
	if name == "" || baseDN == "" {
		s.render(w, r, "managed-roots.html", pageData{Title: "Managed roots", Section: "policies", PageError: "Enter a name and directory root."})
		return
	}
	entryID := base64.RawURLEncoding.EncodeToString([]byte(baseDN))
	entry, err := s.store.Entry(entryID)
	if err != nil || !strings.EqualFold(entry.DN, baseDN) {
		s.render(w, r, "managed-roots.html", pageData{Title: "Managed roots", Section: "policies", PageError: "The directory root does not exist or is not readable."})
		return
	}
	id, err := randomWebID()
	if err != nil {
		http.Error(w, "Dappy could not create the managed root.", http.StatusInternalServerError)
		return
	}
	if err := s.operationalStore.PutManagedRoot(r.Context(), management.ManagedRoot{ID: id, Name: name, BaseDN: entry.DN}); err != nil {
		s.render(w, r, "managed-roots.html", pageData{Title: "Managed roots", Section: "policies", PageError: "Dappy could not store the managed root."})
		return
	}
	s.recordAudit(r, "create", "managed root", id, name, "success", entry.DN)
	redirect(w, r, "/managed-roots", "Managed root created.")
}

func (s *Server) managedRootDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.operationalStore.DeleteManagedRoot(r.Context(), id); err != nil {
		redirect(w, r, "/managed-roots", "Remove policies from this root before you delete it.")
		return
	}
	s.recordAudit(r, "delete", "managed root", id, "", "success", "")
	redirect(w, r, "/managed-roots", "Managed root deleted.")
}

func (s *Server) checkDirectoryLinks(w http.ResponseWriter, r *http.Request) {
	finder, ok := s.store.(directory.StableEntryFinder)
	if !ok {
		redirect(w, r, "/managed-roots", "The directory cannot check stable links.")
		return
	}
	links, err := s.operationalStore.DirectoryLinks(r.Context(), "")
	if err != nil {
		redirect(w, r, "/managed-roots", "Dappy could not check stable links.")
		return
	}
	missing := 0
	for _, link := range links {
		entry, findErr := finder.EntryByUUID(link.EntryUUID)
		if findErr != nil {
			missing++
			_ = s.operationalStore.MarkDirectoryLinkMissing(r.Context(), link.EntryUUID, time.Now())
			continue
		}
		_ = s.operationalStore.PutDirectoryLink(r.Context(), management.DirectoryLink{EntryUUID: link.EntryUUID, Kind: link.Kind, CurrentDN: entry.DN})
	}
	s.recordAudit(r, "check", "directory links", "all", "Stable directory links", "success", fmt.Sprintf("%d missing", missing))
	redirect(w, r, "/managed-roots", fmt.Sprintf("Directory links checked. %d entries are missing or inaccessible.", missing))
}

func (s *Server) certificates(w http.ResponseWriter, r *http.Request) {
	data := pageData{Title: "Certificates", Section: "certificates"}
	if s.certificateRepository == nil {
		data.PageError = "Certificate storage is not configured."
	} else {
		records, err := s.certificateRepository.List(r.Context())
		if err != nil {
			data.PageError = "Dappy could not read certificates."
		} else {
			now := time.Now()
			for _, record := range records {
				state := "Valid"
				if record.RevokedAt != nil {
					state = "Revoked"
				} else if now.After(record.NotAfter) {
					state = "Expired"
				} else if record.NotAfter.Sub(now) <= 30*24*time.Hour {
					state = "Renew soon"
				}
				data.Certificates = append(data.Certificates, certificateView{ID: record.ID, Name: record.Name, Purpose: string(record.Purpose), SerialNumber: record.SerialNumber, State: state, NotAfter: record.NotAfter, CreatedAt: record.CreatedAt, Revoked: record.RevokedAt != nil})
			}
		}
	}
	s.render(w, r, "certificates.html", data)
}

func (s *Server) certificateRevoke(w http.ResponseWriter, r *http.Request) {
	if s.certificateRepository == nil {
		http.Error(w, "Certificate storage is unavailable.", http.StatusServiceUnavailable)
		return
	}
	id := r.PathValue("id")
	record, err := s.certificateRepository.Get(r.Context(), id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := s.certificateRepository.Revoke(r.Context(), id, time.Now().UTC()); err != nil {
		redirect(w, r, "/certificates", "Dappy could not mark the certificate as revoked.")
		return
	}
	s.recordAudit(r, "revoke", "certificate", id, record.Name, "success", record.SerialNumber)
	redirect(w, r, "/certificates", "Certificate marked as revoked.")
}

func (s *Server) auditEvents(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	const pageSize = 25
	events, total, err := s.operationalStore.Events(r.Context(), pageSize, (page-1)*pageSize)
	data := pageData{Title: "Audit history", Section: "audit", AuditEvents: events, Pagination: offsetPagination(r, page, pageSize, total)}
	if err != nil {
		data.PageError = "Dappy could not read the audit history."
	}
	s.render(w, r, "audit.html", data)
}

func (s *Server) trackDirectoryLink(ctx context.Context, entryID, kind string) {
	if s.operationalStore == nil {
		return
	}
	entry, err := s.store.Entry(entryID)
	if err != nil {
		return
	}
	for _, field := range entry.Fields {
		if strings.EqualFold(field.Name, "entryUUID") && len(field.Values) > 0 && field.Values[0] != "" {
			_ = s.operationalStore.PutDirectoryLink(ctx, management.DirectoryLink{EntryUUID: field.Values[0], Kind: kind, CurrentDN: entry.DN})
			return
		}
	}
}

func (s *Server) recordAudit(r *http.Request, action, targetType, targetID, targetName, result, detail string) {
	if s.operationalStore == nil {
		return
	}
	if err := s.operationalStore.Record(r.Context(), audit.Event{Actor: auditActor(r), Action: action, TargetType: targetType, TargetID: targetID, TargetName: targetName, Result: result, Detail: detail}); err != nil {
		log.Printf("record audit event: %v", err)
	}
}

func auditActor(r *http.Request) string {
	if session, ok := auth.SessionFromContext(r.Context()); ok && session.Identity.DN != "" {
		return session.Identity.DN
	}
	return "system"
}

func randomWebID() (string, error) {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}

func offsetPagination(r *http.Request, page, pageSize, total int) pagination {
	p := pagination{Page: page, Count: min(pageSize, max(0, total-(page-1)*pageSize)), Total: total}
	query := r.URL.Query()
	if page > 1 {
		query.Set("page", strconv.Itoa(page-1))
		p.PreviousURL = r.URL.Path + "?" + query.Encode()
	}
	if page*pageSize < total {
		query.Set("page", strconv.Itoa(page+1))
		p.NextURL = r.URL.Path + "?" + query.Encode()
	}
	return p
}

func previewPolicies(rootDN string, device directory.Computer) []management.Policy {
	policies := []management.Policy{
		{
			ID:      "directory-baseline",
			Name:    "Directory baseline",
			RootDN:  rootDN,
			Scope:   management.ScopeRoot,
			ScopeDN: rootDN,
			Settings: []management.Setting{
				{Key: management.SettingPasscode, Value: "required"},
				{Key: management.SettingEncryption, Value: "required"},
				{Key: management.SettingMinimumOSVersion, Value: "17.0"},
			},
		},
		{
			ID:       "device-preview",
			Name:     "Device preview",
			RootDN:   rootDN,
			Scope:    management.ScopeDevice,
			ScopeDN:  device.DN,
			Settings: []management.Setting{{Key: management.SettingBlockScreenshots, Value: "true"}},
		},
	}
	if comma := strings.Index(device.DN, ","); comma >= 0 {
		containerDN := device.DN[comma+1:]
		policies = append(policies, management.Policy{
			ID:       "location-policy",
			Name:     "Device location policy",
			RootDN:   rootDN,
			Scope:    management.ScopeContainer,
			ScopeDN:  containerDN,
			Settings: []management.Setting{{Key: management.SettingRequiredApp, Value: "org.example.authenticator"}},
		})
	}
	return policies
}
func (s *Server) computerNew(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "computer-form.html", pageData{Title: "Add device", Section: "computers", Computer: directory.Computer{Status: directory.StatusActive}, Users: s.store.Users("", "")})
}
func computerInput(r *http.Request) directory.ComputerInput {
	return directory.ComputerInput{Name: strings.TrimSpace(r.FormValue("name")), FQDN: strings.TrimSpace(r.FormValue("fqdn")), IPAddress: strings.TrimSpace(r.FormValue("ip_address")), OS: strings.TrimSpace(r.FormValue("os")), Owner: strings.TrimSpace(r.FormValue("owner")), Location: strings.TrimSpace(r.FormValue("location")), Description: strings.TrimSpace(r.FormValue("description")), Status: directory.Status(r.FormValue("status"))}
}
func validateComputer(v directory.ComputerInput) map[string]string {
	e := map[string]string{}
	if v.Name == "" {
		e["name"] = "Enter a device name."
	}
	if v.FQDN == "" || !strings.Contains(v.FQDN, ".") {
		e["fqdn"] = "Enter a valid full host name."
	}
	if v.Status != directory.StatusActive && v.Status != directory.StatusDisabled {
		e["status"] = "Select a valid status."
	}
	return e
}
func computerFromInput(v directory.ComputerInput) directory.Computer {
	return directory.Computer{Name: v.Name, FQDN: v.FQDN, IPAddress: v.IPAddress, OS: v.OS, Owner: v.Owner, Location: v.Location, Description: v.Description, Status: v.Status}
}
func (s *Server) computerCreate(w http.ResponseWriter, r *http.Request) {
	v := computerInput(r)
	if e := validateComputer(v); len(e) > 0 {
		s.render(w, r, "computer-form.html", pageData{Title: "Add device", Section: "computers", Computer: computerFromInput(v), Errors: e, Users: s.store.Users("", "")})
		return
	}
	c, err := s.store.CreateComputer(v)
	if err != nil {
		s.render(w, r, "computer-form.html", pageData{Title: "Add device", Section: "computers", Computer: computerFromInput(v), PageError: "The server rejected the new device: " + friendlyLDAPError(err), Users: s.store.Users("", "")})
		return
	}
	s.recordAudit(r, "create", "device", c.ID, c.Name, "success", c.DN)
	redirect(w, r, "/computers/"+c.ID, "Device created.")
}
func (s *Server) computerEdit(w http.ResponseWriter, r *http.Request) {
	v, ok := s.store.Computer(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.render(w, r, "computer-form.html", pageData{Title: "Edit " + v.Name, Section: "computers", Computer: v, Editing: true, Users: s.store.Users("", "")})
}
func (s *Server) computerUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	v := computerInput(r)
	if e := validateComputer(v); len(e) > 0 {
		c := computerFromInput(v)
		c.ID = id
		s.render(w, r, "computer-form.html", pageData{Title: "Edit " + c.Name, Section: "computers", Computer: c, Errors: e, Editing: true, Users: s.store.Users("", "")})
		return
	}
	updated, err := s.store.UpdateComputer(id, v)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s.recordAudit(r, "update", "device", id, updated.Name, "success", updated.DN)
	redirect(w, r, "/computers/"+id, "Device updated.")
}
func (s *Server) computerDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteComputer(id); err != nil {
		http.NotFound(w, r)
		return
	}
	s.recordAudit(r, "delete", "device", id, "", "success", "")
	redirect(w, r, "/computers", "Device deleted.")
}

func directoryPath(dn, baseDN string) directoryPathView {
	dn = strings.TrimSpace(dn)
	if dn == "" {
		return directoryPathView{Parts: []directoryPathPart{}}
	}
	parsed, err := ldap.ParseDN(dn)
	if err != nil {
		return directoryPathView{Parts: []directoryPathPart{{Label: dn, Current: true}}}
	}
	parts := make([]directoryPathPart, 0, len(parsed.RDNs))
	for i := len(parsed.RDNs) - 1; i >= 0; i-- {
		if len(parsed.RDNs[i].Attributes) == 0 {
			continue
		}
		values := make([]string, 0, len(parsed.RDNs[i].Attributes))
		for _, attribute := range parsed.RDNs[i].Attributes {
			values = append(values, attribute.Value)
		}
		part := directoryPathPart{Label: strings.Join(values, " + "), Current: i == 0}
		if !part.Current {
			targetDN := (&ldap.DN{RDNs: parsed.RDNs[i:]}).String()
			target := strings.ToLower(targetDN)
			base := strings.ToLower(strings.TrimSpace(baseDN))
			if base == "" || target == base || strings.HasSuffix(target, ","+base) {
				part.URL = "/structure?parent=" + url.QueryEscape(targetDN)
			}
		}
		parts = append(parts, part)
	}
	return directoryPathView{Parts: parts}
}

func locationPath(dn, baseDN, upURL string) directoryPathView {
	view := directoryPath(dn, baseDN)
	if len(view.Parts) > 2 {
		view.Parts = view.Parts[len(view.Parts)-2:]
	}
	view.UpURL = upURL
	return view
}

func (s *Server) schemaPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "schema.html", pageData{Title: "Directory fields", Section: "schema"})
}
func (s *Server) serverStatus(w http.ResponseWriter, r *http.Request) {
	info, err := s.store.ServerInfo()
	data := pageData{Title: "Server status", Section: "server", Server: info}
	if err != nil {
		data.Server.Name = "Directory server"
		data.PageError = "Dappy could not read the LDAP server."
	}
	s.render(w, r, "server-status.html", data)
}
func (s *Server) structure(w http.ResponseWriter, r *http.Request) {
	parentDN := strings.TrimSpace(r.URL.Query().Get("parent"))
	if parentDN == "" {
		parentDN = s.store.Schema().BaseDN
	}
	page, err := s.store.ChildEntryPage(parentDN, r.URL.Query().Get("q"), nil, directoryPageRequest(r))
	data := pageData{Title: "Directory structure", Section: "structure", Query: r.URL.Query().Get("q"), Flash: r.URL.Query().Get("notice"), StructureParent: parentDN}
	data.Pagination = paginationFor(r, page.NextCookie, len(page.Items), page.Total)
	if err != nil {
		data.PageError = "Dappy could not read the directory structure."
	} else {
		schema := s.store.Schema()
		for _, entry := range page.Items {
			kind, icon, style, detailsURL := structureEntryPresentation(schema, entry)
			data.StructureNodes = append(data.StructureNodes, structureNode{
				DirectoryEntry: entry,
				BrowseURL:      "/structure?parent=" + url.QueryEscape(entry.DN),
				DetailsURL:     detailsURL,
				Kind:           kind,
				Icon:           icon,
				Style:          style,
			})
		}
	}
	if !strings.EqualFold(parentDN, s.store.Schema().BaseDN) {
		if comma := strings.Index(parentDN, ","); comma >= 0 {
			data.StructureUpURL = "/structure?parent=" + url.QueryEscape(parentDN[comma+1:])
		}
	}
	schema := s.store.Schema()
	if directory.HasObjectClass(schema, "organizationalUnit", "STRUCTURAL") {
		data.StructureActions = append(data.StructureActions, structureAction{Label: "Add organizational unit", URL: "/directory/new?class=organizationalUnit"})
	}
	if directory.HasObjectClass(schema, "organization", "STRUCTURAL") {
		data.StructureActions = append(data.StructureActions, structureAction{Label: "Add organization", URL: "/directory/new?class=organization"})
	}
	if directory.HasObjectClass(schema, "domain", "STRUCTURAL") {
		data.StructureActions = append(data.StructureActions, structureAction{Label: "Add domain", URL: "/directory/new?class=domain"})
	} else if directory.HasObjectClass(schema, "organization", "STRUCTURAL") && directory.HasObjectClass(schema, "dcObject", "AUXILIARY") {
		data.StructureActions = append(data.StructureActions, structureAction{Label: "Add domain", URL: "/directory/new?class=organization&aux=dcObject"})
	}
	s.render(w, r, "structure.html", data)
}

func structureEntryPresentation(schema directory.SchemaInfo, entry directory.DirectoryEntry) (string, string, string, string) {
	detailsURL := "/directory/" + entry.ID
	if hasClass(entry.ObjectClasses, schema.PersonClass) {
		return "Person", "♙", "person", "/users/" + entry.ID
	}
	for _, groupClass := range schema.GroupClasses {
		if hasClass(entry.ObjectClasses, groupClass.Name) {
			return "Group", "●", "group", "/groups/" + entry.ID
		}
	}
	if hasClass(entry.ObjectClasses, schema.ComputerClass) {
		return "Device", "▣", "device", "/computers/" + entry.ID
	}
	knownTypes := []struct {
		class, kind, icon, style string
	}{
		{class: "organizationalUnit", kind: "Organizational unit", icon: "⌘", style: "unit"},
		{class: "organization", kind: "Organization", icon: "◎", style: "organization"},
		{class: "domain", kind: "Domain", icon: "◇", style: "domain"},
	}
	for _, knownType := range knownTypes {
		if hasClass(entry.ObjectClasses, knownType.class) {
			return knownType.kind, knownType.icon, knownType.style, detailsURL
		}
	}
	for _, class := range schema.ObjectClasses {
		if strings.EqualFold(class.Kind, "STRUCTURAL") && hasClass(entry.ObjectClasses, class.Name) {
			return directory.FriendlyName(class.Name), "◇", "entry", detailsURL
		}
	}
	return "Directory entry", "◇", "entry", detailsURL
}

func hasClass(classes []string, want string) bool {
	if want == "" {
		return false
	}
	for _, class := range classes {
		if strings.EqualFold(class, want) {
			return true
		}
	}
	return false
}
func (s *Server) directoryEntries(w http.ResponseWriter, r *http.Request) {
	page, err := s.store.EntryPage(r.URL.Query().Get("q"), nil, directoryPageRequest(r))
	data := pageData{Title: "Directory", Section: "directory", Query: r.URL.Query().Get("q"), Entries: page.Items, Pagination: paginationFor(r, page.NextCookie, len(page.Items), page.Total)}
	if err != nil {
		data.PageError = "Dappy could not read the directory."
	}
	s.render(w, r, "directory.html", data)
}

const entryPageSize = 50

func directoryPageRequest(r *http.Request) directory.PageRequest {
	cookie, _ := base64.RawURLEncoding.DecodeString(r.URL.Query().Get("cursor"))
	return directory.PageRequest{Size: entryPageSize, Cookie: cookie}
}

func paginationFor(r *http.Request, nextCookie []byte, count, total int) pagination {
	query := r.URL.Query()
	current := query.Get("cursor")
	var history []string
	if encoded := query.Get("history"); encoded != "" {
		if value, err := base64.RawURLEncoding.DecodeString(encoded); err == nil {
			_ = json.Unmarshal(value, &history)
		}
	}
	pager := pagination{Page: len(history) + 1, Count: count, Total: total}
	pageURL := func(cursor string, trail []string) string {
		values := r.URL.Query()
		values.Del("cursor")
		values.Del("history")
		if cursor != "" {
			values.Set("cursor", cursor)
		}
		if len(trail) > 0 {
			value, _ := json.Marshal(trail)
			values.Set("history", base64.RawURLEncoding.EncodeToString(value))
		}
		if encoded := values.Encode(); encoded != "" {
			return r.URL.Path + "?" + encoded
		}
		return r.URL.Path
	}
	if len(history) > 0 {
		pager.PreviousURL = pageURL(history[len(history)-1], history[:len(history)-1])
	}
	if len(nextCookie) > 0 {
		pager.NextURL = pageURL(base64.RawURLEncoding.EncodeToString(nextCookie), append(history, current))
	}
	return pager
}
func (s *Server) directoryDetail(w http.ResponseWriter, r *http.Request) {
	entry, err := s.store.Entry(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s.render(w, r, "entry-detail.html", pageData{Title: entry.Name, Section: "directory", Entry: entry, Flash: r.URL.Query().Get("notice")})
}
func (s *Server) directoryNew(w http.ResponseWriter, r *http.Request) {
	class := r.URL.Query().Get("class")
	data := pageData{Title: "Add directory entry", Section: "directory", Classes: creatableClasses(s.store.Schema()), AuxClasses: auxiliaryClasses(s.store.Schema())}
	if class != "" {
		data.SelectedClasses = []string{class}
		for _, auxiliary := range r.URL.Query()["aux"] {
			if s.store.Schema().AllowsAuxiliary(auxiliary, data.SelectedClasses) {
				data.SelectedClasses = append(data.SelectedClasses, auxiliary)
			}
		}
		data.Entry = directory.DirectoryEntry{ObjectClasses: data.SelectedClasses, Fields: s.store.Schema().FieldsFor(data.SelectedClasses, nil)}
		data.NamingAttributes = s.store.Schema().NamingAttributes(data.SelectedClasses)
	}
	s.render(w, r, "entry-form.html", data)
}
func (s *Server) directoryCreate(w http.ResponseWriter, r *http.Request) {
	classes := r.Form["object_class"]
	values := entryFormValues(r)
	data := pageData{Title: "Add directory entry", Section: "directory", SelectedClasses: classes, Classes: creatableClasses(s.store.Schema()), Entry: directory.DirectoryEntry{ObjectClasses: classes, Fields: s.store.Schema().FieldsFor(classes, values)}, NamingAttributes: s.store.Schema().NamingAttributes(classes)}
	if err := validateEntryFields(data.Entry.Fields); err != "" {
		data.PageError = err
		s.render(w, r, "entry-form.html", data)
		return
	}
	entry, err := s.store.CreateEntry(strings.TrimSpace(r.FormValue("parent_dn")), classes, r.FormValue("naming_attribute"), values)
	if err != nil {
		data.PageError = "The server rejected the new entry: " + friendlyLDAPError(err)
		s.render(w, r, "entry-form.html", data)
		return
	}
	s.recordAudit(r, "create", "directory entry", entry.ID, entry.Name, "success", entry.DN)
	redirect(w, r, "/directory/"+entry.ID, "Directory entry created.")
}
func (s *Server) directoryEdit(w http.ResponseWriter, r *http.Request) {
	entry, err := s.store.Entry(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s.render(w, r, "entry-form.html", pageData{Title: "Edit " + entry.Name, Section: "directory", Entry: entry, Editing: true, SelectedClasses: entry.ObjectClasses})
}
func (s *Server) directoryUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	current, err := s.store.Entry(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	values := entryFormValues(r)
	current.Fields = s.store.Schema().FieldsFor(current.ObjectClasses, values)
	data := pageData{Title: "Edit " + current.Name, Section: "directory", Entry: current, Editing: true, SelectedClasses: current.ObjectClasses}
	if message := validateEntryFields(current.Fields); message != "" {
		data.PageError = message
		s.render(w, r, "entry-form.html", data)
		return
	}
	entry, err := s.store.UpdateEntry(id, values)
	if err != nil {
		data.PageError = "The server rejected the changes: " + friendlyLDAPError(err)
		s.render(w, r, "entry-form.html", data)
		return
	}
	s.recordAudit(r, "update", "directory entry", entry.ID, entry.Name, "success", entry.DN)
	redirect(w, r, "/directory/"+entry.ID, "Directory entry updated.")
}
func (s *Server) directoryDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteEntry(id); err != nil {
		http.NotFound(w, r)
		return
	}
	s.recordAudit(r, "delete", "directory entry", id, "", "success", "")
	redirect(w, r, "/directory", "Directory entry deleted.")
}
func creatableClasses(schema directory.SchemaInfo) []directory.ObjectClass {
	classes := make([]directory.ObjectClass, 0)
	for _, class := range schema.ObjectClasses {
		if class.Kind == "STRUCTURAL" && !class.Obsolete && class.Name != "subentry" {
			classes = append(classes, class)
		}
	}
	return classes
}
func auxiliaryClasses(schema directory.SchemaInfo) []directory.ObjectClass {
	var classes []directory.ObjectClass
	for _, class := range schema.ObjectClasses {
		if class.Kind == "AUXILIARY" && !class.Obsolete {
			classes = append(classes, class)
		}
	}
	return classes
}
func entryFormValues(r *http.Request) map[string][]string {
	values := map[string][]string{}
	for name, formValues := range r.Form {
		if !strings.HasPrefix(name, "attr.") {
			continue
		}
		attribute := strings.TrimPrefix(name, "attr.")
		var parsed []string
		for _, formValue := range formValues {
			for _, line := range strings.Split(strings.ReplaceAll(formValue, "\r\n", "\n"), "\n") {
				if value := strings.TrimSpace(line); value != "" {
					parsed = append(parsed, value)
				}
			}
		}
		values[attribute] = parsed
	}
	return values
}
func validateEntryFields(fields []directory.EntryField) string {
	for _, field := range fields {
		if field.Required && !field.ReadOnly && len(field.Values) == 0 {
			return field.Label + " is required."
		}
	}
	return ""
}
func friendlyLDAPError(err error) string {
	message := err.Error()
	for code, friendly := range map[string]string{"Result Code 19": "A field value does not meet the directory rules.", "Result Code 32": "The selected directory location does not exist.", "Result Code 34": "The directory address is not valid.", "Result Code 50": "The administrator account cannot perform this action.", "Result Code 65": "The selected entry types do not allow one or more submitted fields.", "Result Code 66": "This entry cannot be changed in that way.", "Result Code 68": "An entry with this directory name already exists."} {
		if strings.Contains(message, code) {
			return friendly
		}
	}
	return "The directory did not accept this request."
}
func redirect(w http.ResponseWriter, r *http.Request, path, notice string) {
	http.Redirect(w, r, path+"?notice="+url.QueryEscape(notice), http.StatusSeeOther)
}
func initials(name string) string {
	parts := strings.Fields(name)
	if len(parts) == 0 {
		return "?"
	}
	out := string([]rune(parts[0])[0])
	if len(parts) > 1 {
		out += string([]rune(parts[len(parts)-1])[0])
	}
	return strings.ToUpper(out)
}
func relativeTime(t time.Time) string {
	if t.IsZero() {
		return "Never"
	}
	d := time.Since(t)
	if d < time.Minute {
		return "Just now"
	}
	if d < time.Hour {
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%d hr ago", int(d.Hours()))
	}
	return fmt.Sprintf("%d days ago", int(d.Hours()/24))
}
func securityHeaders(next http.Handler, strictTransport bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; img-src 'self' data:; form-action 'self'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		if strictTransport {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) authentication(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.authenticationDisabled {
			session := auth.Session{Identity: directory.Identity{ID: "admin", DN: "test", Name: "Test administrator", Username: "admin"}, CSRFToken: "test-csrf"}
			next.ServeHTTP(w, r.WithContext(auth.NewContext(r.Context(), session)))
			return
		}
		public := r.URL.Path == "/login" || r.URL.Path == "/healthz" || strings.HasPrefix(r.URL.Path, "/static/")
		session, err := s.sessions.Ensure(w, r)
		if err != nil {
			http.Error(w, "A secure session could not be created.", http.StatusInternalServerError)
			return
		}
		if r.Method == http.MethodPost {
			if err := r.ParseForm(); err != nil || !s.sessions.ValidCSRF(session, r.FormValue("csrf_token")) {
				http.Error(w, "The form has expired. Reload the page and try again.", http.StatusForbidden)
				return
			}
		}
		if !public && !session.Authenticated() {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r.WithContext(auth.NewContext(r.Context(), session)))
	})
}

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	if session, ok := auth.SessionFromContext(r.Context()); ok && session.Authenticated() {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.render(w, r, "login.html", pageData{Title: "Sign in"})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	identity, err := s.authenticator.Authenticate(strings.TrimSpace(r.FormValue("username")), r.FormValue("password"))
	if err != nil {
		s.render(w, r, "login.html", pageData{Title: "Sign in", LoginError: "The username or password is incorrect."})
		return
	}
	if _, err := s.sessions.Login(w, r, identity); err != nil {
		http.Error(w, "A secure session could not be created.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.sessions.Logout(w, r)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
