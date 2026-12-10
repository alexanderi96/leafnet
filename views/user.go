package views

import (
	"net/http"

	"github.com/alexanderi96/leafnet/db"
	"github.com/alexanderi96/leafnet/sessions"
	"github.com/alexanderi96/leafnet/types"
)

func userProfile(w http.ResponseWriter, r *http.Request, c types.Context) {
	render(w, http.StatusOK, "user_profile", c)
}

// deleteAccount deletes the logged-in user's own account and ends the session.
func deleteAccount(w http.ResponseWriter, r *http.Request, c types.Context) {
	if err := db.DeleteUser(c.User.Email); err != nil {
		serverError(w, c, err)
		return
	}
	if err := sessions.Logout(w, r); err != nil {
		serverError(w, types.Context{}, err)
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
