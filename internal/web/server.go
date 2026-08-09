package web

import (
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"dappy/internal/auth"
	"dappy/internal/directory"
	"dappy/internal/mdm"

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
}

type OperationalStore interface {
	mdm.RootRepository
	mdm.PolicyRepository
	Ping(context.Context) error
}
type pageData struct {
	Title, Section, Query, Status, Flash string
	Users                                []directory.User
	User                                 directory.User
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
	MDMPolicy                            mdm.EffectivePolicy
	AppleMDM, AndroidMDM                 mdm.Translation
}
type stats struct{ Users, ActiveUsers, Computers, ActiveComputers int }
type structureAction struct{ Label, URL string }
type structureNode struct {
	directory.DirectoryEntry
	BrowseURL, Kind string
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

type Option func(*Server)

func WithSecureCookies(secure bool) Option {
	return func(s *Server) { s.sessions = auth.NewSessions(8*time.Hour, secure); s.secureCookies = secure }
}
func WithAuthenticationDisabled() Option { return func(s *Server) { s.authenticationDisabled = true } }
func WithOperationalStore(store OperationalStore) Option {
	return func(s *Server) { s.operationalStore = store }
}

func New(store directory.Store, options ...Option) (*Server, error) {
	funcs := template.FuncMap{"initials": initials, "relativeTime": relativeTime, "date": func(t time.Time) string {
		if t.IsZero() {
			return "Never"
		}
		return t.Format("2 Jan 2006")
	}, "selected": func(a, b any) bool { return fmt.Sprint(a) == fmt.Sprint(b) }, "friendly": directory.FriendlyName, "directoryPath": directoryPath, "locationPath": locationPath}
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
	s.mux.HandleFunc("GET /directory/{id}", s.directoryDetail)
	s.mux.HandleFunc("GET /directory/{id}/edit", s.directoryEdit)
	s.mux.HandleFunc("POST /directory/{id}", s.directoryUpdate)
	s.mux.HandleFunc("POST /directory/{id}/delete", s.directoryDelete)
	s.mux.HandleFunc("GET /directory-schema", s.schemaPage)
	s.mux.HandleFunc("GET /server-status", s.serverStatus)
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
	computers := s.store.Computers("", "")
	st := stats{Users: len(users), Computers: len(computers)}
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
	s.render(w, r, "dashboard.html", pageData{Title: "Overview", Section: "dashboard", Users: users, Computers: computers, Stats: st, Flash: r.URL.Query().Get("notice")})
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
	s.render(w, r, "user-detail.html", pageData{Title: v.DisplayName, Section: "users", User: v, Flash: r.URL.Query().Get("notice")})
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
	if _, err := s.store.UpdateUser(id, v); err != nil {
		http.NotFound(w, r)
		return
	}
	redirect(w, r, "/users/"+id, "Person updated.")
}
func (s *Server) userDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteUser(r.PathValue("id")); err != nil {
		http.NotFound(w, r)
		return
	}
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
	effective, err := mdm.Resolve(
		rootDNs,
		mdm.Device{ID: device.ID, DN: device.DN, OwnerDN: device.Owner},
		policies,
	)
	data := pageData{Title: "Management policy for " + device.Name, Section: "computers", Computer: device}
	if err != nil {
		data.PageError = "Dappy could not calculate a management policy for this device."
	} else {
		data.MDMPolicy = effective
		data.AppleMDM = mdm.Simulate(effective, mdm.PlatformApple)
		data.AndroidMDM = mdm.Simulate(effective, mdm.PlatformAndroid)
	}
	s.render(w, r, "computer-policy.html", data)
}

func previewPolicies(rootDN string, device directory.Computer) []mdm.Policy {
	policies := []mdm.Policy{
		{
			ID:      "directory-baseline",
			Name:    "Directory baseline",
			RootDN:  rootDN,
			Scope:   mdm.ScopeRoot,
			ScopeDN: rootDN,
			Settings: []mdm.Setting{
				{Key: mdm.SettingPasscode, Value: "required"},
				{Key: mdm.SettingEncryption, Value: "required"},
				{Key: mdm.SettingMinimumOSVersion, Value: "17.0"},
			},
		},
		{
			ID:       "device-preview",
			Name:     "Device preview",
			RootDN:   rootDN,
			Scope:    mdm.ScopeDevice,
			ScopeDN:  device.DN,
			Settings: []mdm.Setting{{Key: mdm.SettingBlockScreenshots, Value: "true"}},
		},
	}
	if comma := strings.Index(device.DN, ","); comma >= 0 {
		containerDN := device.DN[comma+1:]
		policies = append(policies, mdm.Policy{
			ID:       "location-policy",
			Name:     "Device location policy",
			RootDN:   rootDN,
			Scope:    mdm.ScopeContainer,
			ScopeDN:  containerDN,
			Settings: []mdm.Setting{{Key: mdm.SettingRequiredApp, Value: "org.example.authenticator"}},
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
	if _, err := s.store.UpdateComputer(id, v); err != nil {
		http.NotFound(w, r)
		return
	}
	redirect(w, r, "/computers/"+id, "Device updated.")
}
func (s *Server) computerDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteComputer(r.PathValue("id")); err != nil {
		http.NotFound(w, r)
		return
	}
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
	page, err := s.store.ChildEntryPage(parentDN, r.URL.Query().Get("q"), []string{"organizationalUnit", "organization", "domain", "dcObject"}, directoryPageRequest(r))
	data := pageData{Title: "Directory structure", Section: "structure", Query: r.URL.Query().Get("q"), Flash: r.URL.Query().Get("notice"), StructureParent: parentDN}
	data.Pagination = paginationFor(r, page.NextCookie, len(page.Items), page.Total)
	if err != nil {
		data.PageError = "Dappy could not read the directory structure."
	} else {
		for _, entry := range page.Items {
			kind := "Organization"
			if hasClass(entry.ObjectClasses, "organizationalUnit") {
				kind = "Organizational unit"
			}
			data.StructureNodes = append(data.StructureNodes, structureNode{DirectoryEntry: entry, BrowseURL: "/structure?parent=" + url.QueryEscape(entry.DN), Kind: kind})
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

func hasClass(classes []string, want string) bool {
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
	redirect(w, r, "/directory/"+entry.ID, "Directory entry updated.")
}
func (s *Server) directoryDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteEntry(r.PathValue("id")); err != nil {
		http.NotFound(w, r)
		return
	}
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
