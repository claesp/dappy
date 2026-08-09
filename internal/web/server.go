package web

import (
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"time"

	"dappy/internal/directory"
)

//go:embed templates/*.html static/*
var assets embed.FS

type Server struct {
	store     directory.Store
	templates *template.Template
	mux       *http.ServeMux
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
}
type stats struct{ Users, ActiveUsers, Computers, ActiveComputers int }

func New(store directory.Store) (*Server, error) {
	funcs := template.FuncMap{"initials": initials, "relativeTime": relativeTime, "date": func(t time.Time) string {
		if t.IsZero() {
			return "Never"
		}
		return t.Format("2 Jan 2006")
	}, "selected": func(a, b any) bool { return fmt.Sprint(a) == fmt.Sprint(b) }}
	t, err := template.New("layout.html").Funcs(funcs).ParseFS(assets, "templates/*.html")
	if err != nil {
		return nil, err
	}
	s := &Server{store: store, templates: t, mux: http.NewServeMux()}
	s.routes()
	return s, nil
}
func (s *Server) Handler() http.Handler { return securityHeaders(s.mux) }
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
	s.mux.HandleFunc("GET /computers/{id}/edit", s.computerEdit)
	s.mux.HandleFunc("POST /computers/{id}", s.computerUpdate)
	s.mux.HandleFunc("POST /computers/{id}/delete", s.computerDelete)
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
}
func (s *Server) render(w http.ResponseWriter, name string, data pageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.templates.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, "The page could not be rendered.", http.StatusInternalServerError)
	}
}
func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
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
	if len(users) > 5 {
		users = users[:5]
	}
	if len(computers) > 4 {
		computers = computers[:4]
	}
	s.render(w, "dashboard.html", pageData{Title: "Overview", Section: "dashboard", Users: users, Computers: computers, Stats: st, Flash: r.URL.Query().Get("notice")})
}
func (s *Server) users(w http.ResponseWriter, r *http.Request) {
	q, st := r.URL.Query().Get("q"), r.URL.Query().Get("status")
	s.render(w, "users.html", pageData{Title: "People", Section: "users", Query: q, Status: st, Users: s.store.Users(q, st), Flash: r.URL.Query().Get("notice")})
}
func (s *Server) userDetail(w http.ResponseWriter, r *http.Request) {
	v, ok := s.store.User(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.render(w, "user-detail.html", pageData{Title: v.DisplayName, Section: "users", User: v, Flash: r.URL.Query().Get("notice")})
}
func (s *Server) userNew(w http.ResponseWriter, r *http.Request) {
	s.render(w, "user-form.html", pageData{Title: "Add person", Section: "users", User: directory.User{Status: directory.StatusActive}})
}
func userInput(r *http.Request) directory.UserInput {
	return directory.UserInput{Username: strings.TrimSpace(r.FormValue("username")), FirstName: strings.TrimSpace(r.FormValue("first_name")), LastName: strings.TrimSpace(r.FormValue("last_name")), Email: strings.TrimSpace(r.FormValue("email")), Department: strings.TrimSpace(r.FormValue("department")), Title: strings.TrimSpace(r.FormValue("title")), Phone: strings.TrimSpace(r.FormValue("phone")), Status: directory.Status(r.FormValue("status"))}
}
func validateUser(v directory.UserInput) map[string]string {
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
	return e
}
func userFromInput(v directory.UserInput) directory.User {
	return directory.User{Username: v.Username, FirstName: v.FirstName, LastName: v.LastName, DisplayName: strings.TrimSpace(v.FirstName + " " + v.LastName), Email: v.Email, Department: v.Department, Title: v.Title, Phone: v.Phone, Status: v.Status}
}
func (s *Server) userCreate(w http.ResponseWriter, r *http.Request) {
	v := userInput(r)
	if e := validateUser(v); len(e) > 0 {
		s.render(w, "user-form.html", pageData{Title: "Add person", Section: "users", User: userFromInput(v), Errors: e})
		return
	}
	u, _ := s.store.CreateUser(v)
	redirect(w, r, "/users/"+u.ID, "Person created.")
}
func (s *Server) userEdit(w http.ResponseWriter, r *http.Request) {
	v, ok := s.store.User(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.render(w, "user-form.html", pageData{Title: "Edit " + v.DisplayName, Section: "users", User: v, Editing: true})
}
func (s *Server) userUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	v := userInput(r)
	if e := validateUser(v); len(e) > 0 {
		u := userFromInput(v)
		u.ID = id
		s.render(w, "user-form.html", pageData{Title: "Edit " + u.DisplayName, Section: "users", User: u, Errors: e, Editing: true})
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
	s.render(w, "computers.html", pageData{Title: "Computers", Section: "computers", Query: q, Status: st, Computers: s.store.Computers(q, st), Flash: r.URL.Query().Get("notice")})
}
func (s *Server) computerDetail(w http.ResponseWriter, r *http.Request) {
	v, ok := s.store.Computer(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.render(w, "computer-detail.html", pageData{Title: v.Name, Section: "computers", Computer: v, Flash: r.URL.Query().Get("notice")})
}
func (s *Server) computerNew(w http.ResponseWriter, r *http.Request) {
	s.render(w, "computer-form.html", pageData{Title: "Add computer", Section: "computers", Computer: directory.Computer{Status: directory.StatusActive}})
}
func computerInput(r *http.Request) directory.ComputerInput {
	return directory.ComputerInput{Name: strings.TrimSpace(r.FormValue("name")), FQDN: strings.TrimSpace(r.FormValue("fqdn")), IPAddress: strings.TrimSpace(r.FormValue("ip_address")), OS: strings.TrimSpace(r.FormValue("os")), Owner: strings.TrimSpace(r.FormValue("owner")), Location: strings.TrimSpace(r.FormValue("location")), Description: strings.TrimSpace(r.FormValue("description")), Status: directory.Status(r.FormValue("status"))}
}
func validateComputer(v directory.ComputerInput) map[string]string {
	e := map[string]string{}
	if v.Name == "" {
		e["name"] = "Enter a computer name."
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
		s.render(w, "computer-form.html", pageData{Title: "Add computer", Section: "computers", Computer: computerFromInput(v), Errors: e})
		return
	}
	c, _ := s.store.CreateComputer(v)
	redirect(w, r, "/computers/"+c.ID, "Computer created.")
}
func (s *Server) computerEdit(w http.ResponseWriter, r *http.Request) {
	v, ok := s.store.Computer(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.render(w, "computer-form.html", pageData{Title: "Edit " + v.Name, Section: "computers", Computer: v, Editing: true})
}
func (s *Server) computerUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	v := computerInput(r)
	if e := validateComputer(v); len(e) > 0 {
		c := computerFromInput(v)
		c.ID = id
		s.render(w, "computer-form.html", pageData{Title: "Edit " + c.Name, Section: "computers", Computer: c, Errors: e, Editing: true})
		return
	}
	if _, err := s.store.UpdateComputer(id, v); err != nil {
		http.NotFound(w, r)
		return
	}
	redirect(w, r, "/computers/"+id, "Computer updated.")
}
func (s *Server) computerDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteComputer(r.PathValue("id")); err != nil {
		http.NotFound(w, r)
		return
	}
	redirect(w, r, "/computers", "Computer deleted.")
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
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; img-src 'self' data:; form-action 'self'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}
