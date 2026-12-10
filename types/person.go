// Package types holds the graph entities and the data passed to templates.
package types

import (
	"github.com/google/uuid"
)

// Node holds the fields shared by every graph node.
type Node struct {
	UUID         string `json:"uuid"`
	CreationDate int64  `json:"creation_date"` // Unix milliseconds, set by Neo4j
	LastUpdate   int64  `json:"last_update"`   // Unix milliseconds, set by Neo4j
	Owner        string `json:"owner"`         // user name of the user who created the node
}

// Person is a member of the family tree.
type Person struct {
	Node
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	BirthDate int64  `json:"birth_date,omitempty"` // Unix seconds
	DeathDate int64  `json:"death_date,omitempty"` // Unix seconds
	Parent1   string `json:"parent1,omitempty"`    // UUID of the first parent
	Parent2   string `json:"parent2,omitempty"`    // UUID of the second parent
	Bio       string `json:"bio,omitempty"`
}

// CreateUUID assigns a random UUID if the node does not have one yet.
func (n *Node) CreateUUID() {
	if n.UUID == "" {
		n.UUID = uuid.New().String()
	}
}

// EditableBy reports whether the given user may modify the person.
// Nodes created before ownership was recorded have no owner and stay editable.
func (p Person) EditableBy(userName string) bool {
	return p.Owner == "" || p.Owner == userName
}
