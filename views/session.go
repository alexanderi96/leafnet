package views

import (
	"errors"
	"net/http"
	"strings"

	"github.com/alexanderi96/leafnet/db"
	"github.com/alexanderi96/leafnet/sessions"
	"github.com/alexanderi96/leafnet/types"
	"golang.org/x/crypto/bcrypt"
)

func loginPage(w http.ResponseWriter, r *http.Request) {
	render(w, http.StatusOK, "login", types.Context{})
}

func login(w http.ResponseWriter, r *http.Request) {
	email := r.FormValue("email")
	password := r.FormValue("password")

	hash, err := db.GetUserPasswordHash(email)
	if err != nil {
		serverError(w, types.Context{}, err)
		return
	}
	if hash == "" || bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		clientError(w, types.Context{}, http.StatusUnauthorized, "Wrong email or password.")
		return
	}

	if err := sessions.Login(w, r, email); err != nil {
		serverError(w, types.Context{}, err)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func logout(w http.ResponseWriter, r *http.Request) {
	if err := sessions.Logout(w, r); err != nil {
		serverError(w, types.Context{}, err)
		return
	}
	http.Redirect(w, r, "/login", http.StatusFound)
}

func signUp(w http.ResponseWriter, r *http.Request) {
	u := types.User{
		UserName: strings.TrimSpace(r.FormValue("user_name")),
		Email:    strings.TrimSpace(r.FormValue("email")),
	}
	password := r.FormValue("password")

	// bcrypt only uses the first 72 bytes of a password.
	if u.UserName == "" || u.Email == "" || len(password) < 8 || len(password) > 72 {
		clientError(w, types.Context{}, http.StatusBadRequest,
			"User name, email and a password of 8 to 72 characters are required.")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		serverError(w, types.Context{}, err)
		return
	}

	err = db.CreateUser(&u, string(hash))
	if errors.Is(err, db.ErrUserExists) {
		clientError(w, types.Context{}, http.StatusConflict, "A user with this email or user name already exists.")
		return
	}
	if err != nil {
		serverError(w, types.Context{}, err)
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func home(w http.ResponseWriter, r *http.Request, c types.Context) {
	render(w, http.StatusOK, "home", c)
}
