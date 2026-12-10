// Package sessions wraps the signed cookie store that tracks logged-in users.
package sessions

import (
	"errors"
	"net/http"

	"github.com/gorilla/sessions"
)

const (
	cookieName = "session"
	userKey    = "user_email"
	maxAge     = 3600 // seconds; enforced by the browser and by the signature check
)

// Store is the cookie store holding the session data.
var Store *sessions.CookieStore

// Init creates the cookie store. The key signs the cookie and must be at
// least 32 bytes. secure restricts the cookie to HTTPS.
func Init(key string, secure bool) error {
	if len(key) < 32 {
		return errors.New("session key must be at least 32 bytes")
	}
	Store = sessions.NewCookieStore([]byte(key))
	Store.MaxAge(maxAge)
	Store.Options.HttpOnly = true
	Store.Options.SameSite = http.SameSiteLaxMode
	Store.Options.Secure = secure
	return nil
}

// Login marks the session as authenticated for the given email.
func Login(w http.ResponseWriter, r *http.Request, email string) error {
	session, _ := Store.Get(r, cookieName) // an invalid cookie just yields a fresh session
	session.Values[userKey] = email
	return session.Save(r, w)
}

// Logout deletes the session cookie.
func Logout(w http.ResponseWriter, r *http.Request) error {
	session, _ := Store.Get(r, cookieName)
	session.Values = map[interface{}]interface{}{}
	session.Options.MaxAge = -1
	return session.Save(r, w)
}

// CurrentUser returns the email of the logged-in user, or "" if there is none.
func CurrentUser(r *http.Request) string {
	session, err := Store.Get(r, cookieName)
	if err != nil {
		return ""
	}
	email, _ := session.Values[userKey].(string)
	return email
}
