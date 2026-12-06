// Package accounts keeps the people who may sign in to a server that
// runs with accounts, and the sessions of those who have. Both live in
// one file in the home folder, beside the list of libraries: a library
// can be closed, moved or synced elsewhere, and the people must outlive
// that.
package accounts

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// File is the name of the file in the home folder that holds the
// accounts and their sessions.
const File = "accounts.json"

// MinPassword is the shortest password a person may choose.
const MinPassword = 15

// TemporaryFor is how long a temporary password can be used.
const TemporaryFor = 7 * 24 * time.Hour

// IdleFor is how long a session lasts without being used.
const IdleFor = 30 * 24 * time.Hour

// saveEvery bounds how often the file is written just to remember when
// people were last seen.
const saveEvery = time.Minute

// Role says what a person may do.
type Role string

// The roles.
const (
	// Admin manages the books and the people.
	Admin Role = "admin"
	// Reader browses, reads and downloads.
	Reader Role = "reader"
)

// Errors the interface words for the person.
var (
	// ErrTaken is returned when a username is already in use.
	ErrTaken = errors.New("that username is taken")
	// ErrName is returned for a username that cannot be used.
	ErrName = errors.New("a username is 1 to 32 letters, digits, dots, dashes or underscores")
	// ErrRole is returned for a role that does not exist.
	ErrRole = errors.New("the role is admin or reader")
	// ErrUnknown is returned when no account has the username.
	ErrUnknown = errors.New("there is no such account")
	// ErrLastAdmin is returned when a change would leave no admin able
	// to sign in.
	ErrLastAdmin = errors.New("another admin is needed first")
	// ErrCredentials is returned when a sign-in does not match, whatever
	// the reason.
	ErrCredentials = errors.New("that username and password do not match")
	// ErrShort is returned for a password that is too short.
	ErrShort = fmt.Errorf("a password has at least %d characters", MinPassword)
	// ErrSame is returned when the new password is the one it replaces.
	ErrSame = errors.New("the new password must differ from the current one")
	// ErrCurrent is returned when the current password is wrong.
	ErrCurrent = errors.New("the current password is not right")
	// ErrSetUp is returned when the first admin is created twice.
	ErrSetUp = errors.New("this server is already set up")
)

// Iterations is how many rounds of PBKDF2 a password goes through.
// Tests lower it, since it is slow on purpose.
var Iterations = 600_000

// names matches the usernames that can be used.
var names = regexp.MustCompile(`^[a-z0-9._-]{1,32}$`)

// User is an account as the interface shows it.
type User struct {
	// Name is what the person signs in with.
	Name string `json:"name"`
	// Role says what the person may do.
	Role Role `json:"role"`
	// Disabled accounts are kept and cannot sign in.
	Disabled bool `json:"disabled"`
	// Temporary marks a password an admin issued, which the person must
	// replace before doing anything else.
	Temporary bool `json:"temporary"`
	// LastSeen is when the person last used the server.
	LastSeen *time.Time `json:"last_seen,omitempty"`
	// Created is when the account was made.
	Created time.Time `json:"created"`
}

// record is an account as the file holds it.
type record struct {
	User
	// Hash is the password, hashed.
	Hash string `json:"hash"`
	// Expires is when a temporary password stops working.
	Expires *time.Time `json:"expires,omitempty"`
}

// session is a signed-in browser as the file holds it.
type session struct {
	// ID is the hash of the token the browser holds.
	ID string `json:"id"`
	// User is the name of the account.
	User string `json:"user"`
	// Library is the folder of the library the session looks at, or
	// empty for the default one.
	Library string `json:"library,omitempty"`
	// Used is when the session last asked for something.
	Used time.Time `json:"used"`
}

// content is what the file holds.
type content struct {
	// Users holds the accounts, oldest first.
	Users []*record `json:"users"`
	// Sessions holds the signed-in browsers.
	Sessions []*session `json:"sessions"`
}

// Session is a signed-in browser as the server sees it.
type Session struct {
	// User is the account.
	User User
	// Library is the folder of the library the session looks at, or
	// empty for the default one.
	Library string
}

// Store keeps the accounts and the sessions.
type Store struct {
	// path is the file.
	path string
	// mu guards what follows.
	mu sync.Mutex
	// data is what the file holds.
	data content
	// saved is when the file was last written.
	saved time.Time
	// stamp is the file as this store last read or wrote it, or nil
	// when there was none; a different file means something else
	// changed it.
	stamp fs.FileInfo
	// now tells the time; the tests replace it.
	now func() time.Time
}

// Open reads the accounts kept in the folder dir. A folder without the
// file has none.
func Open(dir string) (*Store, error) {
	s := &Store{path: filepath.Join(dir, File), now: time.Now}
	return s, s.read()
}

// read loads the file, or nothing when there is none.
func (s *Store) read() error {
	s.data, s.stamp = content{}, nil
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &s.data); err != nil {
		return fmt.Errorf("reading %s: %w", s.path, err)
	}
	s.stamp = stat(s.path)
	return nil
}

// lock takes the store for one operation, first reading the file again
// when something else changed it: the command that resets a password
// while the server runs, or its owner deleting the file to start over.
func (s *Store) lock() {
	s.mu.Lock()
	if changed(s.stamp, stat(s.path)) {
		if err := s.read(); err != nil {
			slog.Error("reading the accounts again", "error", err)
		}
	}
}

// stat describes the file at path, or returns nil when there is none.
func stat(path string) fs.FileInfo {
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	return info
}

// changed reports whether the file is no longer the one seen before.
// Every save puts a new file in place, so a change shows as another
// file even when it lands within one tick of the clock that stamps
// modification times, which on Linux is several milliseconds long.
func changed(before, now fs.FileInfo) bool {
	if before == nil || now == nil {
		return before != nil || now != nil
	}
	return !os.SameFile(before, now) || !before.ModTime().Equal(now.ModTime()) || before.Size() != now.Size()
}

// Empty reports whether there is no account yet.
func (s *Store) Empty() bool {
	s.lock()
	defer s.mu.Unlock()
	return len(s.data.Users) == 0
}

// Users returns the accounts, oldest first.
func (s *Store) Users() []User {
	s.lock()
	defer s.mu.Unlock()
	users := make([]User, len(s.data.Users))
	for i, account := range s.data.Users {
		users[i] = account.User
	}
	return users
}

// SetUp creates the first admin with a password of their choosing. It
// fails once any account exists.
func (s *Store) SetUp(name, password string) (User, error) {
	name, err := clean(name)
	if err != nil {
		return User{}, err
	}
	if len(password) < MinPassword {
		return User{}, ErrShort
	}
	hash := hashOf(password)
	s.lock()
	defer s.mu.Unlock()
	if len(s.data.Users) > 0 {
		return User{}, ErrSetUp
	}
	account := &record{User: User{Name: name, Role: Admin, Created: s.now().UTC()}, Hash: hash}
	s.data.Users = append(s.data.Users, account)
	return account.User, s.save()
}

// Add creates an account and returns it with the temporary password the
// person first signs in with.
func (s *Store) Add(name string, role Role) (User, string, error) {
	name, err := clean(name)
	if err != nil {
		return User{}, "", err
	}
	if role != Admin && role != Reader {
		return User{}, "", ErrRole
	}
	password := temporary()
	hash := hashOf(password)
	s.lock()
	defer s.mu.Unlock()
	if s.find(name) != nil {
		return User{}, "", ErrTaken
	}
	expires := s.now().UTC().Add(TemporaryFor)
	account := &record{
		User: User{Name: name, Role: role, Temporary: true, Created: s.now().UTC()},
		Hash: hash, Expires: &expires,
	}
	s.data.Users = append(s.data.Users, account)
	return account.User, password, s.save()
}

// Reset replaces a person's password with a temporary one, which it
// returns, and signs them out everywhere.
func (s *Store) Reset(name string) (string, error) {
	password := temporary()
	hash := hashOf(password)
	s.lock()
	defer s.mu.Unlock()
	account := s.find(name)
	if account == nil {
		return "", ErrUnknown
	}
	expires := s.now().UTC().Add(TemporaryFor)
	account.Hash, account.Expires, account.Temporary = hash, &expires, true
	s.endSessions(name, "")
	return password, s.save()
}

// SetRole changes what a person may do.
func (s *Store) SetRole(name string, role Role) error {
	if role != Admin && role != Reader {
		return ErrRole
	}
	s.lock()
	defer s.mu.Unlock()
	account := s.find(name)
	if account == nil {
		return ErrUnknown
	}
	if role != Admin && s.lastAdmin(account) {
		return ErrLastAdmin
	}
	account.Role = role
	return s.save()
}

// SetDisabled stops a person from signing in, signing them out
// everywhere, or lets them sign in again.
func (s *Store) SetDisabled(name string, disabled bool) error {
	s.lock()
	defer s.mu.Unlock()
	account := s.find(name)
	if account == nil {
		return ErrUnknown
	}
	if disabled && s.lastAdmin(account) {
		return ErrLastAdmin
	}
	account.Disabled = disabled
	if disabled {
		s.endSessions(name, "")
	}
	return s.save()
}

// Remove deletes an account and its sessions.
func (s *Store) Remove(name string) error {
	s.lock()
	defer s.mu.Unlock()
	account := s.find(name)
	if account == nil {
		return ErrUnknown
	}
	if s.lastAdmin(account) {
		return ErrLastAdmin
	}
	s.data.Users = slices.DeleteFunc(s.data.Users, func(known *record) bool { return known == account })
	s.endSessions(name, "")
	return s.save()
}

// SignIn starts a session for the person with that username and
// password and returns the token their browser keeps. Every reason for
// refusing reads the same, so that a guess learns nothing.
func (s *Store) SignIn(name, password string) (string, User, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	s.lock()
	account := s.find(name)
	hash := ""
	if account != nil {
		hash = account.Hash
	}
	s.mu.Unlock()
	// The hash is checked without the lock, since it is slow on purpose,
	// and for unknown usernames too, so that they take as long.
	matches := verify(hash, password)
	s.lock()
	defer s.mu.Unlock()
	account = s.find(name)
	if account == nil || !matches || account.Hash != hash || account.Disabled {
		return "", User{}, ErrCredentials
	}
	if account.Temporary && account.Expires != nil && s.now().After(*account.Expires) {
		return "", User{}, ErrCredentials
	}
	token := random(32)
	now := s.now().UTC()
	account.LastSeen = &now
	s.data.Sessions = append(s.data.Sessions, &session{ID: idOf(token), User: name, Used: now})
	return token, account.User, s.save()
}

// Session returns the session a token belongs to. A session that has
// not been used for IdleFor, or whose account is gone or disabled, has
// ended.
func (s *Store) Session(token string) (Session, bool) {
	if token == "" {
		return Session{}, false
	}
	id := idOf(token)
	s.lock()
	defer s.mu.Unlock()
	now := s.now().UTC()
	for _, known := range s.data.Sessions {
		if subtle.ConstantTimeCompare([]byte(known.ID), []byte(id)) != 1 {
			continue
		}
		account := s.find(known.User)
		if account == nil || account.Disabled || now.Sub(known.Used) > IdleFor {
			s.data.Sessions = slices.DeleteFunc(s.data.Sessions, func(other *session) bool { return other == known })
			s.save()
			return Session{}, false
		}
		known.Used, account.LastSeen = now, &now
		if now.Sub(s.saved) > saveEvery {
			s.save()
		}
		return Session{User: account.User, Library: known.Library}, true
	}
	return Session{}, false
}

// SignOut ends the session a token belongs to.
func (s *Store) SignOut(token string) error {
	id := idOf(token)
	s.lock()
	defer s.mu.Unlock()
	s.data.Sessions = slices.DeleteFunc(s.data.Sessions, func(known *session) bool { return known.ID == id })
	return s.save()
}

// SignOutOthers ends every session of a person but the one keep belongs
// to.
func (s *Store) SignOutOthers(name, keep string) error {
	s.lock()
	defer s.mu.Unlock()
	s.endSessions(name, keep)
	return s.save()
}

// SetLibrary makes the session a token belongs to look at the library
// in the folder path.
func (s *Store) SetLibrary(token, path string) error {
	id := idOf(token)
	s.lock()
	defer s.mu.Unlock()
	for _, known := range s.data.Sessions {
		if known.ID == id {
			known.Library = path
		}
	}
	return s.save()
}

// ChangePassword gives a person the password they chose and ends their
// other sessions. The current password is asked for unless it is a
// temporary one, which the person has just signed in with.
func (s *Store) ChangePassword(name, current, chosen, keep string) error {
	if len(chosen) < MinPassword {
		return ErrShort
	}
	s.lock()
	account := s.find(name)
	if account == nil {
		s.mu.Unlock()
		return ErrUnknown
	}
	hash, issued := account.Hash, account.Temporary
	s.mu.Unlock()
	if !issued && !verify(hash, current) {
		return ErrCurrent
	}
	if verify(hash, chosen) {
		return ErrSame
	}
	fresh := hashOf(chosen)
	s.lock()
	defer s.mu.Unlock()
	account = s.find(name)
	if account == nil || account.Hash != hash {
		return ErrUnknown
	}
	account.Hash, account.Temporary, account.Expires = fresh, false, nil
	s.endSessions(name, keep)
	return s.save()
}

// find returns the account with the username, or nil.
func (s *Store) find(name string) *record {
	for _, account := range s.data.Users {
		if account.Name == name {
			return account
		}
	}
	return nil
}

// lastAdmin reports whether account is the only admin who can sign in.
func (s *Store) lastAdmin(account *record) bool {
	if account.Role != Admin || account.Disabled {
		return false
	}
	for _, other := range s.data.Users {
		if other != account && other.Role == Admin && !other.Disabled {
			return false
		}
	}
	return true
}

// endSessions drops the sessions of a person, but the one the token
// keep belongs to.
func (s *Store) endSessions(name, keep string) {
	kept := ""
	if keep != "" {
		kept = idOf(keep)
	}
	s.data.Sessions = slices.DeleteFunc(s.data.Sessions, func(known *session) bool {
		return known.User == name && known.ID != kept
	})
}

// save writes the file, through a temporary one so that a crash does
// not leave half of it behind. Only its owner can read it.
func (s *Store) save() error {
	data, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(s.path+".tmp", append(data, '\n'), 0o600); err != nil {
		return err
	}
	s.saved = s.now()
	if err := os.Rename(s.path+".tmp", s.path); err != nil {
		return err
	}
	s.stamp = stat(s.path)
	return nil
}

// clean returns a username as it is kept, or why it cannot be used.
func clean(name string) (string, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if !names.MatchString(name) {
		return "", ErrName
	}
	return name, nil
}

// random returns n random bytes as text.
func random(n int) string {
	buf := make([]byte, n)
	rand.Read(buf)
	return base64.RawURLEncoding.EncodeToString(buf)
}

// temporary returns a password to hand to someone: 80 random bits in
// four groups that are easy to read out.
func temporary() string {
	buf := make([]byte, 10)
	rand.Read(buf)
	text := strings.ToLower(base32.StdEncoding.EncodeToString(buf))
	return text[0:4] + "-" + text[4:8] + "-" + text[8:12] + "-" + text[12:16]
}

// idOf returns what the file keeps of a session token.
func idOf(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// hashOf returns a password as the file keeps it.
func hashOf(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	return encode(password, salt, Iterations)
}

// encode hashes a password with a salt and a number of rounds.
func encode(password string, salt []byte, rounds int) string {
	key, err := pbkdf2.Key(sha256.New, password, salt, rounds, 32)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", rounds,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
}

// verify reports whether a password is the one that was hashed. An
// empty or malformed hash still costs a hashing.
func verify(hash, password string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 4 {
		encode(password, make([]byte, 16), Iterations)
		return false
	}
	rounds, err := strconv.Atoi(parts[1])
	salt, saltErr := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil || saltErr != nil || rounds < 1 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(encode(password, salt, rounds)), []byte(hash)) == 1
}
