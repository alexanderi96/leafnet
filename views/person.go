package views

import (
	"errors"
	"net/http"
	"time"

	"github.com/alexanderi96/leafnet/db"
	"github.com/alexanderi96/leafnet/types"
)

// dateLayout is the value format of <input type="date">.
const dateLayout = "2006-01-02"

// personForm shows the form for a new person, or for the person in ?uuid=.
// The form is read-only for users who cannot edit the person.
func personForm(w http.ResponseWriter, r *http.Request, c types.Context) {
	if id := r.URL.Query().Get("uuid"); id != "" {
		p, ok := loadPerson(w, c, id)
		if !ok {
			return
		}
		c.Person = p
	}
	c.Page.IsOwner = c.Person.EditableBy(c.User.UserName)
	c.Page.IsDisabled = !c.Page.IsOwner
	render(w, http.StatusOK, "manage_person", c)
}

// savePerson creates a person, or updates one the user is allowed to edit.
func savePerson(w http.ResponseWriter, r *http.Request, c types.Context) {
	p, err := personFromForm(r)
	if err != nil {
		clientError(w, c, http.StatusBadRequest, err.Error())
		return
	}
	if p.UUID != "" && !checkEditable(w, c, p.UUID) {
		return
	}

	p.Owner = c.User.UserName // only stored when the person is created
	if err := db.SavePerson(&p); err != nil {
		serverError(w, c, err)
		return
	}
	http.Redirect(w, r, "/view", http.StatusSeeOther)
}

// deletePerson deletes a person the user is allowed to edit.
func deletePerson(w http.ResponseWriter, r *http.Request, c types.Context) {
	id := r.FormValue("uuid")
	if !checkEditable(w, c, id) {
		return
	}
	if err := db.DeletePerson(id); err != nil {
		serverError(w, c, err)
		return
	}
	http.Redirect(w, r, "/view", http.StatusSeeOther)
}

func people(w http.ResponseWriter, r *http.Request, c types.Context) {
	render(w, http.StatusOK, "people", c)
}

// graph shows the whole tree, or only the person in ?uuid= and its ancestors.
func graph(w http.ResponseWriter, r *http.Request, c types.Context) {
	if id := r.URL.Query().Get("uuid"); id != "" {
		persons, err := db.FetchAncestors(id)
		if err != nil {
			serverError(w, c, err)
			return
		}
		c.Persons = persons
	}
	render(w, http.StatusOK, "graph", c)
}

// loadPerson fetches a person, writing a 404 or 500 response if that fails.
func loadPerson(w http.ResponseWriter, c types.Context, id string) (types.Person, bool) {
	p, err := db.GetPerson(id)
	if errors.Is(err, db.ErrNotFound) {
		clientError(w, c, http.StatusNotFound, "Person not found.")
		return p, false
	}
	if err != nil {
		serverError(w, c, err)
		return p, false
	}
	return p, true
}

// checkEditable reports whether the user may edit the person, writing a
// 403, 404 or 500 response if not.
func checkEditable(w http.ResponseWriter, c types.Context, id string) bool {
	p, ok := loadPerson(w, c, id)
	if !ok {
		return false
	}
	if !p.EditableBy(c.User.UserName) {
		clientError(w, c, http.StatusForbidden, "You can only change people you created.")
		return false
	}
	return true
}

func personFromForm(r *http.Request) (types.Person, error) {
	p := types.Person{
		Node:      types.Node{UUID: r.FormValue("uuid")},
		FirstName: r.FormValue("first_name"),
		LastName:  r.FormValue("last_name"),
		Parent1:   r.FormValue("parent1"),
		Parent2:   r.FormValue("parent2"),
		Bio:       r.FormValue("bio"),
	}
	if p.FirstName == "" || p.LastName == "" {
		return p, errors.New("first and last name are required")
	}

	var err error
	if p.BirthDate, err = parseDate(r.FormValue("birth_date")); err != nil {
		return p, errors.New("invalid birth date")
	}
	if p.DeathDate, err = parseDate(r.FormValue("death_date")); err != nil {
		return p, errors.New("invalid death date")
	}
	return p, nil
}

// parseDate converts a YYYY-MM-DD date to Unix seconds; an empty string is 0.
func parseDate(s string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		return 0, err
	}
	return t.Unix(), nil
}
