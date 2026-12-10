// Package db holds the Neo4j driver and every Cypher query leafnet runs.
// User input always reaches Cypher as a query parameter, never through
// string formatting.
package db

import (
	"errors"
	"fmt"

	"github.com/alexanderi96/leafnet/config"
	"github.com/alexanderi96/leafnet/types"
	"github.com/neo4j/neo4j-go-driver/neo4j"
)

// ErrNotFound is returned when the requested node does not exist.
var ErrNotFound = errors.New("not found")

var (
	driver   neo4j.Driver
	database string // empty means the server's default database
)

// schema lists the constraints the application relies on. Each statement is
// idempotent, so it runs on every start.
var schema = []string{
	`CREATE CONSTRAINT person_uuid IF NOT EXISTS FOR (p:Person) REQUIRE p.uuid IS UNIQUE`,
	`CREATE CONSTRAINT user_uuid IF NOT EXISTS FOR (u:User) REQUIRE u.uuid IS UNIQUE`,
	`CREATE CONSTRAINT user_email IF NOT EXISTS FOR (u:User) REQUIRE u.email IS UNIQUE`,
	`CREATE CONSTRAINT user_user_name IF NOT EXISTS FOR (u:User) REQUIRE u.user_name IS UNIQUE`,
}

// Init connects to Neo4j with the loaded configuration and creates the schema.
func Init() error {
	cfg := config.Config
	target := fmt.Sprintf("bolt://%s:%s", cfg["neo4j_endpoint"], cfg["neo4j_port"])
	database = cfg["neo4j_database"]

	var err error
	// Plain Bolt: the database is expected on a private network (see docker-compose.yml).
	driver, err = neo4j.NewDriver(target,
		neo4j.BasicAuth(cfg["neo4j_username"], cfg["neo4j_password"], ""),
		func(c *neo4j.Config) { c.Encrypted = false })
	if err != nil {
		return fmt.Errorf("create neo4j driver: %w", err)
	}
	if err := driver.VerifyConnectivity(); err != nil {
		return fmt.Errorf("connect to neo4j at %s: %w", target, err)
	}
	for _, q := range schema {
		if err := write(q, nil); err != nil {
			return fmt.Errorf("create schema: %w", err)
		}
	}
	return nil
}

// Ping checks that the database is reachable.
func Ping() error {
	return driver.VerifyConnectivity()
}

// Close releases the driver's connections.
func Close() error {
	return driver.Close()
}

// write runs a statement that returns no rows and waits for it to finish,
// so execution errors are not lost.
func write(query string, params map[string]interface{}) error {
	session, err := driver.NewSession(neo4j.SessionConfig{AccessMode: neo4j.AccessModeWrite, DatabaseName: database})
	if err != nil {
		return err
	}
	defer session.Close()

	res, err := session.Run(query, params)
	if err != nil {
		return err
	}
	_, err = res.Consume()
	return err
}

// read runs a query and calls fn for every returned record.
func read(query string, params map[string]interface{}, fn func(neo4j.Record)) error {
	session, err := driver.NewSession(neo4j.SessionConfig{AccessMode: neo4j.AccessModeRead, DatabaseName: database})
	if err != nil {
		return err
	}
	defer session.Close()

	res, err := session.Run(query, params)
	if err != nil {
		return err
	}
	for res.Next() {
		fn(res.Record())
	}
	return res.Err()
}

// personColumns are the RETURN columns that recordToPerson expects, for a
// Person bound to p.
const personColumns = `p.uuid AS uuid, p.creation_date AS creation_date, p.last_update AS last_update,
	p.owner AS owner, p.first_name AS first_name, p.last_name AS last_name,
	p.birth_date AS birth_date, p.death_date AS death_date,
	p.parent1 AS parent1, p.parent2 AS parent2, p.bio AS bio`

// SavePerson creates the person, or updates it if the UUID already exists,
// and replaces its incoming PARENT_OF edges with the ones to Parent1 and
// Parent2. The owner is only set on creation. Parents that do not exist are
// ignored, and so is a person listed as its own parent.
func SavePerson(p *types.Person) error {
	p.CreateUUID()

	query := `
		MERGE (p:Person {uuid: $uuid})
		ON CREATE SET p.creation_date = timestamp(), p.owner = $owner
		SET p.last_update = timestamp(),
			p.first_name = $first_name, p.last_name = $last_name,
			p.birth_date = $birth_date, p.death_date = $death_date,
			p.parent1 = $parent1, p.parent2 = $parent2, p.bio = $bio
		WITH p
		OPTIONAL MATCH (:Person)-[old:PARENT_OF]->(p)
		DELETE old
		WITH DISTINCT p
		OPTIONAL MATCH (p1:Person {uuid: $parent1}) WHERE p1 <> p
		OPTIONAL MATCH (p2:Person {uuid: $parent2}) WHERE p2 <> p
		FOREACH (x IN CASE WHEN p1 IS NULL THEN [] ELSE [p1] END | MERGE (x)-[:PARENT_OF]->(p))
		FOREACH (x IN CASE WHEN p2 IS NULL THEN [] ELSE [p2] END | MERGE (x)-[:PARENT_OF]->(p))
	`
	return write(query, map[string]interface{}{
		"uuid":       p.UUID,
		"owner":      p.Owner,
		"first_name": p.FirstName,
		"last_name":  p.LastName,
		"birth_date": p.BirthDate,
		"death_date": p.DeathDate,
		"parent1":    p.Parent1,
		"parent2":    p.Parent2,
		"bio":        p.Bio,
	})
}

// GetPerson returns the person with the given UUID, or ErrNotFound.
func GetPerson(uuid string) (types.Person, error) {
	persons, err := readPersons(`MATCH (p:Person {uuid: $uuid}) RETURN `+personColumns,
		map[string]interface{}{"uuid": uuid})
	if err != nil {
		return types.Person{}, err
	}
	if len(persons) == 0 {
		return types.Person{}, ErrNotFound
	}
	return persons[0], nil
}

// GetPersons returns every person in the database.
func GetPersons() ([]types.Person, error) {
	return readPersons(`MATCH (p:Person) RETURN `+personColumns, nil)
}

// DeletePerson removes the person and its relationships.
func DeletePerson(uuid string) error {
	return write(`MATCH (p:Person {uuid: $uuid}) DETACH DELETE p`, map[string]interface{}{"uuid": uuid})
}

// FetchAncestors returns the person together with all of its ancestors.
func FetchAncestors(uuid string) ([]types.Person, error) {
	return readPersons(`MATCH (:Person {uuid: $uuid})<-[:PARENT_OF*0..]-(p:Person) RETURN DISTINCT `+personColumns,
		map[string]interface{}{"uuid": uuid})
}

func readPersons(query string, params map[string]interface{}) ([]types.Person, error) {
	persons := []types.Person{}
	err := read(query, params, func(r neo4j.Record) {
		persons = append(persons, recordToPerson(r))
	})
	return persons, err
}

func recordToPerson(r neo4j.Record) types.Person {
	return types.Person{
		Node: types.Node{
			UUID:         str(r, "uuid"),
			CreationDate: i64(r, "creation_date"),
			LastUpdate:   i64(r, "last_update"),
			Owner:        str(r, "owner"),
		},
		FirstName: str(r, "first_name"),
		LastName:  str(r, "last_name"),
		BirthDate: i64(r, "birth_date"),
		DeathDate: i64(r, "death_date"),
		Parent1:   str(r, "parent1"),
		Parent2:   str(r, "parent2"),
		Bio:       str(r, "bio"),
	}
}

// str returns the string column key, or "" if it is missing, null or not a string.
func str(r neo4j.Record, key string) string {
	v, _ := r.Get(key)
	s, _ := v.(string)
	return s
}

// i64 returns the integer column key, or 0 if it is missing, null or not an integer.
func i64(r neo4j.Record, key string) int64 {
	v, _ := r.Get(key)
	n, _ := v.(int64)
	return n
}
