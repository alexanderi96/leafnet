package db

import (
	"errors"

	"github.com/alexanderi96/leafnet/types"
	"github.com/neo4j/neo4j-go-driver/neo4j"
)

// userColumns are the RETURN columns that recordToUser expects, for a User
// bound to u. The password hash is not among them.
const userColumns = `u.uuid AS uuid, u.creation_date AS creation_date, u.last_update AS last_update,
	u.user_name AS user_name, u.email AS email, u.person AS person`

// GetUserPasswordHash returns the bcrypt hash stored for the email, or ""
// if no such user exists.
func GetUserPasswordHash(email string) (string, error) {
	var hash string
	err := read(`MATCH (u:User {email: $email}) RETURN u.password AS password`,
		map[string]interface{}{"email": email},
		func(r neo4j.Record) { hash = str(r, "password") })
	return hash, err
}

// GetUserByEmail returns the user with the given email, or ErrNotFound.
func GetUserByEmail(email string) (types.User, error) {
	return getUser(`MATCH (u:User {email: $value}) RETURN `+userColumns, email)
}

// GetUserByUserName returns the user with the given user name, or ErrNotFound.
func GetUserByUserName(userName string) (types.User, error) {
	return getUser(`MATCH (u:User {user_name: $value}) RETURN `+userColumns, userName)
}

func getUser(query, value string) (types.User, error) {
	var user types.User
	err := read(query, map[string]interface{}{"value": value},
		func(r neo4j.Record) { user = recordToUser(r) })
	if err != nil {
		return types.User{}, err
	}
	if user.UUID == "" {
		return types.User{}, ErrNotFound
	}
	return user, nil
}

// ErrUserExists is returned by CreateUser when the email or user name is taken.
var ErrUserExists = errors.New("user already exists")

// CreateUser stores a new user with the given bcrypt password hash. The
// unique constraints on email and user name reject duplicates, also under
// concurrent sign-ups.
func CreateUser(u *types.User, passwordHash string) error {
	u.CreateUUID()
	err := write(`
		CREATE (u:User {uuid: $uuid, user_name: $user_name, email: $email, password: $password,
			person: $person, creation_date: timestamp(), last_update: timestamp()})`,
		map[string]interface{}{
			"uuid":      u.UUID,
			"user_name": u.UserName,
			"email":     u.Email,
			"password":  passwordHash,
			"person":    u.Person,
		})
	// The query text is fixed, so the only client error it can raise is a
	// constraint violation.
	if neo4j.IsClientError(err) {
		return ErrUserExists
	}
	return err
}

// DeleteUser removes the user with the given email. The people the user
// created are kept.
func DeleteUser(email string) error {
	return write(`MATCH (u:User {email: $email}) DETACH DELETE u`, map[string]interface{}{"email": email})
}

func recordToUser(r neo4j.Record) types.User {
	return types.User{
		Node: types.Node{
			UUID:         str(r, "uuid"),
			CreationDate: i64(r, "creation_date"),
			LastUpdate:   i64(r, "last_update"),
		},
		UserName: str(r, "user_name"),
		Email:    str(r, "email"),
		Person:   str(r, "person"),
	}
}
