package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/manzanit0/athenaeum/internal/accounts"
)

// Codes that tell the interface what kind of refusal an error is.
const (
	// codeSignedOut marks a request that needs someone to be signed in.
	codeSignedOut = "signed_out"
	// codePasswordChange marks a request refused until the person has
	// replaced their temporary password.
	codePasswordChange = "password_change"
	// codeAdminOnly marks a request only an admin may make.
	codeAdminOnly = "admin_only"
)

// sessionCookie is the name of the cookie that holds the session token.
const sessionCookie = "athenaeum_session"

// access says who may call an endpoint.
type access int

// Who may call an endpoint.
const (
	// forAdmins endpoints change the library or the server.
	forAdmins access = iota
	// forReaders endpoints find, show and download books.
	forReaders
	// forAnyone endpoints answer before anybody has signed in.
	forAnyone
)

// route is an endpoint and who may call it. Naming who is not optional:
// an endpoint cannot be added without deciding.
type route struct {
	// access says who may call the endpoint.
	access access
	// pattern is the method and path, as http.ServeMux takes them.
	pattern string
	// handler answers the endpoint.
	handler http.HandlerFunc
}

// mount adds routes to mux, each behind the check of who may call it.
func mount(mux *http.ServeMux, routes []route) {
	for _, r := range routes {
		mux.HandleFunc(r.pattern, guard(r.access, r.handler))
	}
}

// guard refuses readers what is for admins. Whether anybody is signed
// in at all is checked earlier, for every endpoint at once.
func guard(who access, next http.HandlerFunc) http.HandlerFunc {
	if who != forAdmins {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if !isAdmin(r) {
			writeCoded(w, http.StatusForbidden, codeAdminOnly, "this is for admins")
			return
		}
		next(w, r)
	}
}

// identity is who a request comes from, on a server that runs with
// accounts.
type identity struct {
	// user is the account.
	user accounts.User
	// token is the session token the request carried.
	token string
	// library is the folder of the library the session looks at, or
	// empty for the default one.
	library string
}

// identityKey is the context key the identity is kept under.
type identityKey struct{}

// identityOf returns who r comes from, or nil on a server that runs
// without accounts.
func identityOf(r *http.Request) *identity {
	id, _ := r.Context().Value(identityKey{}).(*identity)
	return id
}

// isAdmin reports whether r may do what admins do. Without accounts
// everybody may, as before there were any.
func isAdmin(r *http.Request) bool {
	id := identityOf(r)
	return id == nil || id.user.Role == accounts.Admin
}

// openPaths lists the endpoints that answer before anybody has signed in.
var openPaths = map[string]bool{"/api/health": true, "/api/session": true, "/api/setup": true}

// gate lets a request to the API through only when it comes from
// someone signed in, and tells the handlers who. A person with a
// temporary password gets no further than replacing it. The interface
// itself is served to anyone: it is what shows the sign-in screen.
func (h *Host) gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		id := h.identify(r)
		if id != nil {
			r = r.WithContext(context.WithValue(r.Context(), identityKey{}, id))
		}
		switch {
		case openPaths[r.URL.Path]:
		case id == nil:
			writeCoded(w, http.StatusUnauthorized, codeSignedOut, "sign in first")
			return
		case id.user.Temporary && r.URL.Path != "/api/account/password":
			writeCoded(w, http.StatusForbidden, codePasswordChange, "choose your own password first")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// identify returns who r comes from, or nil for nobody signed in.
func (h *Host) identify(r *http.Request) *identity {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return nil
	}
	session, ok := h.Accounts.Session(cookie.Value)
	if !ok {
		return nil
	}
	return &identity{user: session.User, token: cookie.Value, library: session.Library}
}

// sessionView tells the interface whether the server runs with
// accounts and who is signed in.
type sessionView struct {
	// Accounts reports whether the server runs with accounts.
	Accounts bool `json:"accounts"`
	// Setup reports that there is no account yet, so the first admin
	// has to be created.
	Setup bool `json:"setup"`
	// User is who is signed in, when somebody is.
	User *accounts.User `json:"user,omitempty"`
}

// credentials is a username with a password.
type credentials struct {
	// Name is the username.
	Name string `json:"name"`
	// Password is the password.
	Password string `json:"password"`
}

// session says whether the server runs with accounts and who is signed
// in.
func (h *Host) session(w http.ResponseWriter, r *http.Request) {
	view := sessionView{Accounts: h.Accounts != nil}
	if h.Accounts != nil {
		view.Setup = h.Accounts.Empty()
		if id := identityOf(r); id != nil {
			view.User = &id.user
		}
	}
	writeJSON(w, http.StatusOK, view)
}

// setUp creates the first admin and signs them in.
func (h *Host) setUp(w http.ResponseWriter, r *http.Request) {
	var req credentials
	if err := decode(r, &req); err != nil {
		fail(w, err)
		return
	}
	if _, err := h.Accounts.SetUp(req.Name, req.Password); err != nil {
		fail(w, err)
		return
	}
	h.start(w, r, req)
}

// signIn starts a session. Repeated failures are slowed down, by
// address and by account; nobody is ever locked out.
func (h *Host) signIn(w http.ResponseWriter, r *http.Request) {
	var req credentials
	if err := decode(r, &req); err != nil {
		fail(w, err)
		return
	}
	keys := []string{"addr:" + clientAddr(r), "user:" + strings.ToLower(strings.TrimSpace(req.Name))}
	if wait := h.throttle.wait(keys...); wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		writeError(w, http.StatusTooManyRequests, "too many attempts: wait a moment and try again")
		return
	}
	if !h.start(w, r, req) {
		h.throttle.failed(keys...)
		return
	}
	h.throttle.passed(keys...)
}

// start signs a person in and answers with who they are. It reports
// whether it did.
func (h *Host) start(w http.ResponseWriter, r *http.Request, req credentials) bool {
	token, user, err := h.Accounts.SignIn(req.Name, req.Password)
	if err != nil {
		fail(w, err)
		return false
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", MaxAge: int(accounts.IdleFor.Seconds()),
		HttpOnly: true, Secure: secure(r), SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, sessionView{Accounts: true, User: &user})
	return true
}

// signOut ends the session of the request.
func (h *Host) signOut(w http.ResponseWriter, r *http.Request) {
	if id := identityOf(r); id != nil {
		if err := h.Accounts.SignOut(id.token); err != nil {
			fail(w, err)
			return
		}
	}
	h.clearSession(w, r)
}

// signOutEverywhere ends every session of the person, this one too.
func (h *Host) signOutEverywhere(w http.ResponseWriter, r *http.Request) {
	if err := h.Accounts.SignOutOthers(identityOf(r).user.Name, ""); err != nil {
		fail(w, err)
		return
	}
	h.clearSession(w, r)
}

// clearSession takes the session cookie back and answers that nobody is
// signed in.
func (h *Host) clearSession(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: secure(r), SameSite: http.SameSiteStrictMode,
	})
	writeJSON(w, http.StatusOK, sessionView{Accounts: true})
}

// passwordChange is a request to replace one's own password.
type passwordChange struct {
	// Current is the password being replaced; a temporary one need not
	// be repeated.
	Current string `json:"current"`
	// Password is the new password.
	Password string `json:"password"`
}

// changePassword replaces the person's own password and signs them out
// everywhere else.
func (h *Host) changePassword(w http.ResponseWriter, r *http.Request) {
	var req passwordChange
	if err := decode(r, &req); err != nil {
		fail(w, err)
		return
	}
	id := identityOf(r)
	if err := h.Accounts.ChangePassword(id.user.Name, req.Current, req.Password, id.token); err != nil {
		fail(w, err)
		return
	}
	user := id.user
	user.Temporary = false
	writeJSON(w, http.StatusOK, sessionView{Accounts: true, User: &user})
}

// listUsers returns the accounts.
func (h *Host) listUsers(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.Accounts.Users())
}

// newUser is a request to add someone.
type newUser struct {
	// Name is the username.
	Name string `json:"name"`
	// Role is admin or reader.
	Role accounts.Role `json:"role"`
}

// issued is an account with the temporary password to hand its owner,
// which is shown this once.
type issued struct {
	// User is the account.
	User accounts.User `json:"user"`
	// Password is the temporary password.
	Password string `json:"password"`
}

// addUser creates an account with a temporary password.
func (h *Host) addUser(w http.ResponseWriter, r *http.Request) {
	var req newUser
	if err := decode(r, &req); err != nil {
		fail(w, err)
		return
	}
	user, password, err := h.Accounts.Add(req.Name, req.Role)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, issued{User: user, Password: password})
}

// userChange is a change to an account; what is left out stays.
type userChange struct {
	// Role is the new role.
	Role *accounts.Role `json:"role"`
	// Disabled is whether the account can no longer sign in.
	Disabled *bool `json:"disabled"`
}

// changeUser changes the role of an account, or disables or enables it.
func (h *Host) changeUser(w http.ResponseWriter, r *http.Request) {
	var req userChange
	if err := decode(r, &req); err != nil {
		fail(w, err)
		return
	}
	name := r.PathValue("name")
	if req.Role != nil {
		if err := h.Accounts.SetRole(name, *req.Role); err != nil {
			fail(w, err)
			return
		}
	}
	if req.Disabled != nil {
		if err := h.Accounts.SetDisabled(name, *req.Disabled); err != nil {
			fail(w, err)
			return
		}
	}
	h.listUsers(w, r)
}

// resetUser replaces the password of an account with a temporary one.
func (h *Host) resetUser(w http.ResponseWriter, r *http.Request) {
	password, err := h.Accounts.Reset(r.PathValue("name"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"password": password})
}

// removeUser deletes an account.
func (h *Host) removeUser(w http.ResponseWriter, r *http.Request) {
	if err := h.Accounts.Remove(r.PathValue("name")); err != nil {
		fail(w, err)
		return
	}
	h.listUsers(w, r)
}

// secure reports whether r arrived over HTTPS, directly or through a
// reverse proxy that says so.
func secure(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

// clientAddr returns the address r comes from: the one a reverse proxy
// on this machine or network reports, or else the one that connected.
func clientAddr(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
		if forwarded, _, _ := strings.Cut(r.Header.Get("X-Forwarded-For"), ","); strings.TrimSpace(forwarded) != "" {
			return strings.TrimSpace(forwarded)
		}
	}
	return host
}

// How failed sign-ins are slowed down.
const (
	// freeAttempts is how many failures cost nothing.
	freeAttempts = 5
	// longestWait is the most a person is made to wait.
	longestWait = time.Minute
	// forgetAfter is how long failures are remembered.
	forgetAfter = 15 * time.Minute
)

// attempts is the failed sign-ins seen under one key.
type attempts struct {
	// failures counts them.
	failures int
	// last is when the latest one was.
	last time.Time
}

// throttle slows repeated failed sign-ins down. After a few failures
// each further try has to wait, twice as long every time up to a
// minute. Nothing is ever locked: waiting is always enough.
type throttle struct {
	// mu guards seen.
	mu sync.Mutex
	// seen holds the failures by key: an address or an account.
	seen map[string]*attempts
}

// wait returns how long a sign-in under any of keys still has to wait.
func (t *throttle) wait(keys ...string) time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	var longest time.Duration
	for _, key := range keys {
		known := t.seen[key]
		if known == nil {
			continue
		}
		if now.Sub(known.last) > forgetAfter {
			delete(t.seen, key)
			continue
		}
		if known.failures < freeAttempts {
			continue
		}
		pause := min(time.Second<<min(known.failures-freeAttempts, 10), longestWait)
		longest = max(longest, pause-now.Sub(known.last))
	}
	return longest
}

// failed counts a failed sign-in under each of keys.
func (t *throttle) failed(keys ...string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.seen == nil {
		t.seen = map[string]*attempts{}
	}
	for _, key := range keys {
		if t.seen[key] == nil {
			t.seen[key] = &attempts{}
		}
		t.seen[key].failures++
		t.seen[key].last = time.Now()
	}
}

// passed forgets the failures under each of keys.
func (t *throttle) passed(keys ...string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, key := range keys {
		delete(t.seen, key)
	}
}

// accountErrors maps what the accounts refuse to HTTP status codes.
var accountErrors = map[error]int{
	accounts.ErrTaken:       http.StatusConflict,
	accounts.ErrName:        http.StatusBadRequest,
	accounts.ErrRole:        http.StatusBadRequest,
	accounts.ErrUnknown:     http.StatusNotFound,
	accounts.ErrLastAdmin:   http.StatusConflict,
	accounts.ErrCredentials: http.StatusUnauthorized,
	accounts.ErrEmpty:       http.StatusBadRequest,
	accounts.ErrSame:        http.StatusBadRequest,
	accounts.ErrCurrent:     http.StatusBadRequest,
	accounts.ErrSetUp:       http.StatusConflict,
}

// accountStatus returns the status code for an error from the accounts.
func accountStatus(err error) (int, bool) {
	for known, status := range accountErrors {
		if errors.Is(err, known) {
			return status, true
		}
	}
	return 0, false
}
