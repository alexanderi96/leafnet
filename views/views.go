// Package views holds the HTTP routes, the handlers and the template rendering.
package views

import (
	"bytes"
	"errors"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"

	"github.com/alexanderi96/leafnet/db"
	"github.com/alexanderi96/leafnet/sessions"
	"github.com/alexanderi96/leafnet/templates"
	"github.com/alexanderi96/leafnet/types"
)

// pages maps a page name (its file name without extension) to the parsed
// page plus the shared layouts. It is written once by LoadTemplates and only
// read afterwards.
var pages map[string]*template.Template

// LoadTemplates parses every embedded page together with the shared layouts.
func LoadTemplates() error {
	entries, err := fs.ReadDir(templates.FS, ".")
	if err != nil {
		return err
	}
	pages = make(map[string]*template.Template)
	for _, e := range entries {
		if e.IsDir() || path.Ext(e.Name()) != ".gohtml" {
			continue
		}
		t, err := template.ParseFS(templates.FS, e.Name(), "layouts/*.gohtml")
		if err != nil {
			return err
		}
		pages[strings.TrimSuffix(e.Name(), ".gohtml")] = t
	}
	return nil
}

// Routes returns the application's HTTP handler. State-changing routes only
// accept POST, and cross-origin POSTs are rejected (CSRF protection).
func Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /login", loginPage)
	mux.HandleFunc("POST /login", login)
	mux.HandleFunc("POST /signup", signUp)
	mux.HandleFunc("GET /logout", logout)
	mux.HandleFunc("GET /healthz", healthz)

	mux.Handle("GET /{$}", requiresLogin(home))
	mux.Handle("GET /my-profile", requiresLogin(userProfile))
	mux.Handle("POST /delete-user", requiresLogin(deleteAccount))
	mux.Handle("GET /view", requiresLogin(people))
	mux.Handle("GET /graph", requiresLogin(graph))
	mux.Handle("GET /manage-person", requiresLogin(personForm))
	mux.Handle("POST /manage-person", requiresLogin(savePerson))
	mux.Handle("POST /delete", requiresLogin(deletePerson))

	return http.NewCrossOriginProtection().Handler(mux)
}

// handler is a handler that runs for a logged-in user, with the template
// context already loaded.
type handler func(w http.ResponseWriter, r *http.Request, c types.Context)

// requiresLogin redirects anonymous requests to the login page; otherwise it
// builds a fresh context for this request and calls h.
func requiresLogin(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		email := sessions.CurrentUser(r)
		if email == "" {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}

		user, err := db.GetUserByEmail(email)
		if errors.Is(err, db.ErrNotFound) { // the account was deleted
			_ = sessions.Logout(w, r)
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		if err != nil {
			serverError(w, types.Context{}, err)
			return
		}

		// ponytail: every page loads all people (select boxes, events table);
		// paginate if trees grow past a few thousand nodes.
		persons, err := db.GetPersons()
		if err != nil {
			serverError(w, types.Context{User: user}, err)
			return
		}
		h(w, r, types.Context{User: user, Persons: persons})
	}
}

func healthz(w http.ResponseWriter, r *http.Request) {
	if err := db.Ping(); err != nil {
		slog.Error("health check failed", "err", err)
		http.Error(w, "database unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Write([]byte("ok"))
}

// render executes the page into a buffer first, so a template error still
// produces a clean 500 instead of a half-written page.
func render(w http.ResponseWriter, status int, name string, c types.Context) {
	var buf bytes.Buffer
	if err := pages[name].Execute(&buf, c); err != nil {
		slog.Error("render template", "page", name, "err", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	buf.WriteTo(w)
}

// clientError shows msg on the error page with a 4xx status.
func clientError(w http.ResponseWriter, c types.Context, status int, msg string) {
	c.Error = msg
	render(w, status, "error", c)
}

// serverError logs err and shows a generic message, so internals do not leak.
func serverError(w http.ResponseWriter, c types.Context, err error) {
	slog.Error("request failed", "err", err)
	c.Error = "Something went wrong, please try again later."
	render(w, http.StatusInternalServerError, "error", c)
}
