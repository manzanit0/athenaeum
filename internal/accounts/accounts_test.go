package accounts

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const strong = "a password long enough"

// newStore opens a store in a fresh folder with fast hashing.
func newStore(t *testing.T) *Store {
	t.Helper()
	Iterations = 10
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// setUp creates the first admin.
func setUp(t *testing.T, s *Store) {
	t.Helper()
	if _, err := s.SetUp("Javier", strong); err != nil {
		t.Fatal(err)
	}
}

func TestSetUpHappensOnce(t *testing.T) {
	s := newStore(t)
	if !s.Empty() {
		t.Fatal("a new store should be empty")
	}
	if _, err := s.SetUp("javier", "short"); !errors.Is(err, ErrShort) {
		t.Fatalf("short password: got %v", err)
	}
	if _, err := s.SetUp("not a name", strong); !errors.Is(err, ErrName) {
		t.Fatalf("bad name: got %v", err)
	}
	setUp(t, s)
	if _, err := s.SetUp("other", strong); !errors.Is(err, ErrSetUp) {
		t.Fatalf("second setup: got %v", err)
	}
	users := s.Users()
	if len(users) != 1 || users[0].Name != "javier" || users[0].Role != Admin {
		t.Fatalf("unexpected users: %+v", users)
	}
}

func TestTemporaryPasswordJourney(t *testing.T) {
	s := newStore(t)
	setUp(t, s)
	user, password, err := s.Add("ines", Reader)
	if err != nil {
		t.Fatal(err)
	}
	if !user.Temporary || len(password) < MinPassword {
		t.Fatalf("unexpected account %+v with password of %d", user, len(password))
	}
	if _, _, err := s.Add("ines", Reader); !errors.Is(err, ErrTaken) {
		t.Fatalf("taken name: got %v", err)
	}
	token, _, err := s.SignIn("ines", password)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ChangePassword("ines", "", password, token); !errors.Is(err, ErrSame) {
		t.Fatalf("same password: got %v", err)
	}
	if err := s.ChangePassword("ines", "", strong, token); err != nil {
		t.Fatal(err)
	}
	session, ok := s.Session(token)
	if !ok || session.User.Temporary {
		t.Fatalf("the session should survive with a chosen password: %+v %v", session, ok)
	}
	if _, _, err := s.SignIn("ines", password); !errors.Is(err, ErrCredentials) {
		t.Fatalf("spent temporary password: got %v", err)
	}
	if err := s.ChangePassword("ines", "wrong", strong+"!", token); !errors.Is(err, ErrCurrent) {
		t.Fatalf("wrong current password: got %v", err)
	}
}

func TestTemporaryPasswordExpires(t *testing.T) {
	s := newStore(t)
	setUp(t, s)
	_, password, err := s.Add("ines", Reader)
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return time.Now().Add(TemporaryFor + time.Hour) }
	if _, _, err := s.SignIn("ines", password); !errors.Is(err, ErrCredentials) {
		t.Fatalf("expired temporary password: got %v", err)
	}
}

func TestResetSignsOutEverywhere(t *testing.T) {
	s := newStore(t)
	setUp(t, s)
	token, _, err := s.SignIn("javier", strong)
	if err != nil {
		t.Fatal(err)
	}
	password, err := s.Reset("javier")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Session(token); ok {
		t.Fatal("a reset should end the sessions")
	}
	if _, _, err := s.SignIn("javier", strong); !errors.Is(err, ErrCredentials) {
		t.Fatalf("old password: got %v", err)
	}
	if _, user, err := s.SignIn("javier", password); err != nil || !user.Temporary {
		t.Fatalf("temporary password: %+v %v", user, err)
	}
}

func TestLastAdminIsProtected(t *testing.T) {
	s := newStore(t)
	setUp(t, s)
	for name, change := range map[string]func() error{
		"demote":  func() error { return s.SetRole("javier", Reader) },
		"disable": func() error { return s.SetDisabled("javier", true) },
		"remove":  func() error { return s.Remove("javier") },
	} {
		if err := change(); !errors.Is(err, ErrLastAdmin) {
			t.Fatalf("%s the last admin: got %v", name, err)
		}
	}
	if _, _, err := s.Add("marta", Admin); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRole("javier", Reader); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove("marta"); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("removing the admin left: got %v", err)
	}
}

func TestDisablingEndsSessions(t *testing.T) {
	s := newStore(t)
	setUp(t, s)
	_, password, _ := s.Add("ines", Reader)
	token, _, err := s.SignIn("ines", password)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetDisabled("ines", true); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Session(token); ok {
		t.Fatal("disabling should end the sessions")
	}
	if _, _, err := s.SignIn("ines", password); !errors.Is(err, ErrCredentials) {
		t.Fatalf("disabled sign-in: got %v", err)
	}
	if err := s.SetDisabled("ines", false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.SignIn("ines", password); err != nil {
		t.Fatal(err)
	}
}

func TestSessionsEndWhenIdle(t *testing.T) {
	s := newStore(t)
	setUp(t, s)
	token, _, err := s.SignIn("javier", strong)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetLibrary(token, "/books"); err != nil {
		t.Fatal(err)
	}
	if session, ok := s.Session(token); !ok || session.Library != "/books" {
		t.Fatalf("unexpected session %+v %v", session, ok)
	}
	s.now = func() time.Time { return time.Now().Add(IdleFor + time.Hour) }
	if _, ok := s.Session(token); ok {
		t.Fatal("an idle session should have ended")
	}
}

func TestAccountsSurviveARestart(t *testing.T) {
	s := newStore(t)
	setUp(t, s)
	token, _, err := s.SignIn("javier", strong)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(s.path)
	again, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := again.Session(token); !ok {
		t.Fatal("the session should survive a restart")
	}
	data, err := os.ReadFile(filepath.Join(dir, File))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), token) || strings.Contains(string(data), strong) {
		t.Fatal("the file should hold neither tokens nor passwords")
	}
	if info, _ := os.Stat(filepath.Join(dir, File)); info.Mode().Perm() != 0o600 {
		t.Fatalf("the file is readable by others: %v", info.Mode().Perm())
	}
}

func TestChangesFromOutsideAreSeen(t *testing.T) {
	s := newStore(t)
	setUp(t, s)
	dir := filepath.Dir(s.path)
	other, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	password, err := other.Reset("javier")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.SignIn("javier", password); err != nil {
		t.Fatalf("a reset made by another process should work: %v", err)
	}
	if err := os.Remove(filepath.Join(dir, File)); err != nil {
		t.Fatal(err)
	}
	if !s.Empty() {
		t.Fatal("deleting the file should leave no accounts")
	}
}
