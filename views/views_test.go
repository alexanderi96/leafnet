package views

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/alexanderi96/leafnet/db"
	"github.com/alexanderi96/leafnet/internal/dbtest"
	"github.com/alexanderi96/leafnet/sessions"
)

// dbAvailable is true when LEAFNET_NEO4J_* points at a test database.
var dbAvailable bool

func TestMain(m *testing.M) {
	if err := LoadTemplates(); err != nil {
		fmt.Fprintln(os.Stderr, "load templates:", err)
		os.Exit(1)
	}
	// httptest serves plain HTTP, so the cookie cannot be Secure here.
	if err := sessions.Init(strings.Repeat("k", 32), false); err != nil {
		fmt.Fprintln(os.Stderr, "init sessions:", err)
		os.Exit(1)
	}

	var err error
	dbAvailable, err = dbtest.Configure()
	if err == nil && dbAvailable {
		err = db.Init()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "connect to test database:", err)
		os.Exit(1)
	}

	code := m.Run()
	if dbAvailable {
		db.Close()
	}
	os.Exit(code)
}

func requireDB(t *testing.T) {
	t.Helper()
	if !dbAvailable {
		t.Skip("LEAFNET_NEO4J_ENDPOINT not set")
	}
}

func serve(r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	Routes().ServeHTTP(w, r)
	return w
}

func TestProtectedPagesRedirectAnonymousUsers(t *testing.T) {
	for _, path := range []string{"/", "/view", "/graph", "/my-profile", "/manage-person"} {
		w := serve(httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusFound || w.Header().Get("Location") != "/login" {
			t.Errorf("GET %s = %d to %q, want 302 to /login", path, w.Code, w.Header().Get("Location"))
		}
	}
}

func TestLoginPageRenders(t *testing.T) {
	w := serve(httptest.NewRequest(http.MethodGet, "/login", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Leafnet") {
		t.Errorf("GET /login = %d, body %.80q", w.Code, w.Body.String())
	}
}

func TestStateChangingRoutesRejectGET(t *testing.T) {
	for _, path := range []string{"/delete", "/delete-user", "/signup"} {
		if w := serve(httptest.NewRequest(http.MethodGet, path, nil)); w.Code != http.StatusMethodNotAllowed {
			t.Errorf("GET %s = %d, want 405", path, w.Code)
		}
	}
}

func TestCrossOriginPostsAreRejected(t *testing.T) {
	form := url.Values{"uuid": {"some-person"}}.Encode()
	headers := []map[string]string{
		{"Sec-Fetch-Site": "cross-site"},
		{"Origin": "https://evil.example"},
	}
	for _, h := range headers {
		r := httptest.NewRequest(http.MethodPost, "/delete", strings.NewReader(form))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for k, v := range h {
			r.Header.Set(k, v)
		}
		if w := serve(r); w.Code != http.StatusForbidden {
			t.Errorf("cross-origin POST with %v = %d, want 403", h, w.Code)
		}
	}
}

func TestParseDate(t *testing.T) {
	if got, err := parseDate(""); got != 0 || err != nil {
		t.Errorf(`parseDate("") = %d, %v`, got, err)
	}
	if got, err := parseDate("1970-01-02"); got != 86400 || err != nil {
		t.Errorf(`parseDate("1970-01-02") = %d, %v`, got, err)
	}
	if _, err := parseDate("02/01/1970"); err == nil {
		t.Error("parseDate accepted a malformed date")
	}
}
