package views

import (
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/alexanderi96/leafnet/db"
	"github.com/alexanderi96/leafnet/types"
	"github.com/google/uuid"
)

// browser is an HTTP client with its own cookie jar, i.e. one logged-in user.
type browser struct {
	t      *testing.T
	base   string
	client *http.Client
}

func newBrowser(t *testing.T, base string) *browser {
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &browser{t: t, base: base, client: &http.Client{Jar: jar}}
}

// do sends the request, follows redirects and returns the final status and body.
func (b *browser) do(method, path string, form url.Values) (int, string) {
	b.t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequest(method, b.base+path, body)
	if err != nil {
		b.t.Fatal(err)
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := b.client.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		b.t.Fatal(err)
	}
	return resp.StatusCode, string(data)
}

func (b *browser) get(path string) (int, string) { return b.do(http.MethodGet, path, nil) }

func (b *browser) post(path string, form url.Values) (int, string) {
	return b.do(http.MethodPost, path, form)
}

// signUpAndLogin creates a user with a random name and logs the browser in.
func (b *browser) signUpAndLogin(prefix string) types.User {
	b.t.Helper()
	id := uuid.NewString()[:8]
	u := types.User{UserName: prefix + "-" + id, Email: prefix + "-" + id + "@example.com"}
	creds := url.Values{"user_name": {u.UserName}, "email": {u.Email}, "password": {"correct horse"}}
	if code, _ := b.post("/signup", creds); code != http.StatusOK {
		b.t.Fatalf("sign up %s: status %d", u.UserName, code)
	}
	b.t.Cleanup(func() { db.DeleteUser(u.Email) })
	if code, _ := b.post("/login", url.Values{"email": {u.Email}, "password": {"correct horse"}}); code != http.StatusOK {
		b.t.Fatalf("log in %s: status %d", u.UserName, code)
	}
	return u
}

// findPerson returns the person with the given first name.
func findPerson(t *testing.T, firstName string) types.Person {
	t.Helper()
	persons, err := db.GetPersons()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range persons {
		if p.FirstName == firstName {
			return p
		}
	}
	t.Fatalf("person %q not found", firstName)
	return types.Person{}
}

func TestAccountsAndOwnership(t *testing.T) {
	requireDB(t)
	srv := httptest.NewServer(Routes())
	defer srv.Close()

	alice := newBrowser(t, srv.URL)
	aliceUser := alice.signUpAndLogin("alice")

	// Signing up twice and logging in with a wrong password both fail.
	anon := newBrowser(t, srv.URL)
	dup := url.Values{"user_name": {aliceUser.UserName}, "email": {"x" + aliceUser.Email}, "password": {"correct horse"}}
	if code, _ := anon.post("/signup", dup); code != http.StatusConflict {
		t.Errorf("duplicate sign up = %d, want 409", code)
	}
	if code, _ := anon.post("/login", url.Values{"email": {aliceUser.Email}, "password": {"wrong password"}}); code != http.StatusUnauthorized {
		t.Errorf("wrong password = %d, want 401", code)
	}

	// Alice creates a person.
	name := "Ada-" + uuid.NewString()[:8]
	if code, _ := alice.post("/manage-person", url.Values{"first_name": {name}, "last_name": {"Lovelace"}, "birth_date": {"1815-12-10"}}); code != http.StatusOK {
		t.Fatalf("create person = %d", code)
	}
	ada := findPerson(t, name)
	t.Cleanup(func() { db.DeletePerson(ada.UUID) })
	if ada.Owner != aliceUser.UserName {
		t.Errorf("owner = %q, want %q", ada.Owner, aliceUser.UserName)
	}
	if code, _ := alice.post("/manage-person", url.Values{"first_name": {"X"}, "last_name": {"Y"}, "birth_date": {"10/12/1815"}}); code != http.StatusBadRequest {
		t.Errorf("malformed date = %d, want 400", code)
	}

	// Bob can see Ada but can neither change nor delete her.
	bob := newBrowser(t, srv.URL)
	bob.signUpAndLogin("bob")
	if code, _ := bob.get("/manage-person?uuid=" + ada.UUID); code != http.StatusOK {
		t.Errorf("bob views person = %d, want 200", code)
	}
	if code, _ := bob.post("/manage-person", url.Values{"uuid": {ada.UUID}, "first_name": {"Hacked"}, "last_name": {"Hacked"}}); code != http.StatusForbidden {
		t.Errorf("bob edits alice's person = %d, want 403", code)
	}
	if code, _ := bob.post("/delete", url.Values{"uuid": {ada.UUID}}); code != http.StatusForbidden {
		t.Errorf("bob deletes alice's person = %d, want 403", code)
	}
	if got := findPerson(t, name); got.LastName != "Lovelace" {
		t.Errorf("person changed by bob: %+v", got)
	}

	// The profile page never shows a password hash.
	if _, body := bob.get("/my-profile"); strings.Contains(body, "$2a$") {
		t.Error("profile page contains a bcrypt hash")
	}

	// Alice deletes her person, then her account.
	if code, _ := alice.post("/delete", url.Values{"uuid": {ada.UUID}}); code != http.StatusOK {
		t.Errorf("alice deletes her person = %d", code)
	}
	if _, err := db.GetPerson(ada.UUID); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("person still exists after delete: %v", err)
	}
	if code, _ := alice.post("/delete-user", url.Values{}); code != http.StatusOK {
		t.Errorf("delete account = %d", code)
	}
	if _, err := db.GetUserByEmail(aliceUser.Email); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("user still exists after delete: %v", err)
	}
	if _, body := alice.get("/"); !strings.Contains(body, "Sign in or sign up") {
		t.Error("deleted user is still logged in")
	}
}

// TestConcurrentUsersSeeOnlyTheirOwnData guards against per-request state
// leaking between users (leafnet used to keep it in a package variable).
func TestConcurrentUsersSeeOnlyTheirOwnData(t *testing.T) {
	requireDB(t)
	srv := httptest.NewServer(Routes())
	defer srv.Close()

	alice, bob := newBrowser(t, srv.URL), newBrowser(t, srv.URL)
	aliceUser, bobUser := alice.signUpAndLogin("alice"), bob.signUpAndLogin("bob")

	var wg sync.WaitGroup
	check := func(b *browser, own, other string) {
		defer wg.Done()
		for range 20 {
			_, body := b.get("/my-profile")
			if !strings.Contains(body, own) || strings.Contains(body, other) {
				t.Errorf("profile for %s shows the wrong user", own)
				return
			}
		}
	}
	wg.Add(2)
	go check(alice, aliceUser.Email, bobUser.Email)
	go check(bob, bobUser.Email, aliceUser.Email)
	wg.Wait()
}
