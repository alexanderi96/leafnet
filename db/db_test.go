package db

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"testing"

	"github.com/alexanderi96/leafnet/internal/dbtest"
	"github.com/alexanderi96/leafnet/types"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

func TestMain(m *testing.M) {
	ok, err := dbtest.Configure()
	if err == nil && ok {
		err = Init()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "connect to test database:", err)
		os.Exit(1)
	}
	if !ok {
		fmt.Println("LEAFNET_NEO4J_ENDPOINT not set, skipping db integration tests")
		os.Exit(0)
	}
	code := m.Run()
	Close()
	os.Exit(code)
}

// newPerson saves a person owned by owner and deletes it when the test ends.
func newPerson(t *testing.T, owner, name string, parents ...string) types.Person {
	t.Helper()
	p := types.Person{Node: types.Node{Owner: owner}, FirstName: name, LastName: "Test"}
	if len(parents) > 0 {
		p.Parent1 = parents[0]
	}
	if len(parents) > 1 {
		p.Parent2 = parents[1]
	}
	if err := SavePerson(&p); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { DeletePerson(p.UUID) })
	return p
}

func ancestorNames(t *testing.T, id string) []string {
	t.Helper()
	persons, err := FetchAncestors(id)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range persons {
		names = append(names, p.FirstName)
	}
	sort.Strings(names)
	return names
}

// TestQueriesTreatInputAsData feeds Cypher injection payloads to every
// function that takes user input. They must behave as plain, unmatched
// values and leave the database untouched.
func TestQueriesTreatInputAsData(t *testing.T) {
	victim := newPerson(t, "alice", "Victim")

	hash, err := bcrypt.GenerateFromPassword([]byte("attacker-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	payloads := []string{
		`x'}) MATCH (n) DETACH DELETE n //`,
		`' OR 1=1 //`,
		// Would make the login query return a hash chosen by the attacker.
		fmt.Sprintf(`x'}) RETURN '%s' AS password //`, hash),
		`\' })`,
	}

	for _, payload := range payloads {
		if _, err := GetPerson(payload); !errors.Is(err, ErrNotFound) {
			t.Errorf("GetPerson(%q) error = %v, want ErrNotFound", payload, err)
		}
		if persons, err := FetchAncestors(payload); err != nil || len(persons) != 0 {
			t.Errorf("FetchAncestors(%q) = %d persons, %v", payload, len(persons), err)
		}
		if err := DeletePerson(payload); err != nil {
			t.Errorf("DeletePerson(%q) error = %v", payload, err)
		}
		if h, err := GetUserPasswordHash(payload); err != nil || h != "" {
			t.Errorf("GetUserPasswordHash(%q) = %q, %v; want empty", payload, h, err)
		}
		if _, err := GetUserByEmail(payload); !errors.Is(err, ErrNotFound) {
			t.Errorf("GetUserByEmail(%q) error = %v, want ErrNotFound", payload, err)
		}
		if err := DeleteUser(payload); err != nil {
			t.Errorf("DeleteUser(%q) error = %v", payload, err)
		}
	}

	if _, err := GetPerson(victim.UUID); err != nil {
		t.Fatalf("victim person is gone after the payloads: %v", err)
	}
}

func TestSavePersonKeepsOwnerAndReplacesParents(t *testing.T) {
	grandparent := newPerson(t, "alice", "Grandparent")
	p1 := newPerson(t, "alice", "P1")
	p2 := newPerson(t, "alice", "P2")
	p3 := newPerson(t, "alice", "P3", grandparent.UUID)
	child := newPerson(t, "alice", "Child", p1.UUID, p2.UUID)

	if got, want := ancestorNames(t, child.UUID), []string{"Child", "P1", "P2"}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("ancestors = %v, want %v", got, want)
	}

	// Update: another owner is submitted, and one parent does not exist.
	ghost := uuid.NewString()
	update := child
	update.Owner = "mallory"
	update.Parent1 = p3.UUID
	update.Parent2 = ghost
	if err := SavePerson(&update); err != nil {
		t.Fatal(err)
	}

	got, err := GetPerson(child.UUID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Owner != "alice" {
		t.Errorf("owner = %q after update, want alice", got.Owner)
	}
	if got, want := ancestorNames(t, child.UUID), []string{"Child", "Grandparent", "P3"}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("ancestors after update = %v, want %v", got, want)
	}
	if _, err := GetPerson(ghost); !errors.Is(err, ErrNotFound) {
		t.Errorf("a missing parent was created as a node (err = %v)", err)
	}
}

func TestSavePersonIgnoresSelfAsParent(t *testing.T) {
	p := newPerson(t, "alice", "Loop")
	p.Parent1 = p.UUID
	if err := SavePerson(&p); err != nil {
		t.Fatal(err)
	}
	if got := ancestorNames(t, p.UUID); fmt.Sprint(got) != "[Loop]" {
		t.Errorf("ancestors = %v, want only the person itself", got)
	}
}

func TestCreateUserRejectsDuplicates(t *testing.T) {
	id := uuid.NewString()[:8]
	u := types.User{UserName: "user-" + id, Email: id + "@example.com"}
	if err := CreateUser(&u, "hash"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { DeleteUser(u.Email) })

	sameEmail := types.User{UserName: "other-" + id, Email: u.Email}
	if err := CreateUser(&sameEmail, "hash"); !errors.Is(err, ErrUserExists) {
		t.Errorf("duplicate email: err = %v, want ErrUserExists", err)
	}
	sameName := types.User{UserName: u.UserName, Email: "other-" + u.Email}
	if err := CreateUser(&sameName, "hash"); !errors.Is(err, ErrUserExists) {
		t.Errorf("duplicate user name: err = %v, want ErrUserExists", err)
	}

	got, err := GetUserByEmail(u.Email)
	if err != nil || got.UserName != u.UserName {
		t.Errorf("GetUserByEmail = %+v, %v", got, err)
	}
}
