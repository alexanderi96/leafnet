package types

// User is an account. The password hash is deliberately not part of it, so
// it can never end up in a template.
type User struct {
	Node
	UserName string
	Email    string
	Person   string // UUID of the Person linked to the account, if any
}

// Context is the data passed to every template.
type Context struct {
	User    User
	Person  Person
	Persons []Person
	Page    Page
	Error   string
}

// Page holds per-page rendering flags.
type Page struct {
	IsDisabled bool
	IsOwner    bool
}
