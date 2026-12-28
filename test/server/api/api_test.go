package api_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"toyoko/internal/protocol"
	"toyoko/internal/server/api"
	"toyoko/internal/server/auth"
	"toyoko/internal/server/hosts"
	"toyoko/internal/server/store"
)

type fixture struct {
	*httptest.Server
	hosts    *hosts.Registry
	password string
	cookie   *http.Cookie
}

// setup starts a server and logs in.
func setup(t *testing.T) *fixture {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	dir := t.TempDir()
	db, err := store.Open(t.Context(), filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	login, err := auth.New(t.Context(), db, dir, log)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{hosts: hosts.New(db, log), password: "admin"}
	f.Server = httptest.NewServer(api.New(login, f.hosts, "agent:test", log).Handler(http.NotFoundHandler()))
	t.Cleanup(f.Server.Close)
	t.Cleanup(f.hosts.Close)
	res := f.do(t, "POST", "/api/login", `{"username":"admin","password":"`+f.password+`"}`, nil)
	if res.StatusCode != 204 || len(res.Cookies()) != 1 {
		t.Fatalf("login = %d, cookies %v", res.StatusCode, res.Cookies())
	}
	f.cookie = res.Cookies()[0]
	return f
}

func (f *fixture) do(t *testing.T, method, path, body string, header map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, f.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if f.cookie != nil {
		req.AddCookie(f.cookie)
	}
	for k, v := range header {
		if k == "Host" {
			req.Host = v
		}
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	return res
}

func decode[T any](t *testing.T, res *http.Response) (v T) {
	t.Helper()
	if err := json.NewDecoder(res.Body).Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

type token struct{ ID, Token, Image string }

type host struct {
	ID, Name, LastSeen string
	Online             bool
}

func (f *fixture) addHost(t *testing.T, name string) token {
	t.Helper()
	res := f.do(t, "POST", "/api/hosts", `{"name":"`+name+`"}`, nil)
	if res.StatusCode != 201 {
		t.Fatalf("add host = %d", res.StatusCode)
	}
	return decode[token](t, res)
}

// agent connects a host's agent and waits until the server knows. The
// returned channel gets the reason when its connection ends.
func (f *fixture) agent(t *testing.T, h token, handler http.Handler) (stop context.CancelFunc, ended <-chan error) {
	t.Helper()
	u, _ := url.Parse(f.URL)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() { done <- protocol.Connect(ctx, u, h.Token, handler, func() {}) }()
	f.waitOnline(t, h.ID, true)
	return cancel, done
}

func (f *fixture) waitOnline(t *testing.T, id string, want bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		for _, h := range decode[[]host](t, f.do(t, "GET", "/api/hosts", "", nil)) {
			if h.ID == id && h.Online == want {
				return
			}
		}
	}
	t.Fatalf("host %s never became online=%t", id, want)
}

func TestNothingWorksWithoutLogin(t *testing.T) {
	t.Parallel()
	f := setup(t)
	h := f.addHost(t, "vps")
	f.agent(t, h, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("a request without login reached the agent") }))
	session := f.cookie
	for name, cookie := range map[string]*http.Cookie{"no cookie": nil, "made-up cookie": {Name: session.Name, Value: "x"}} {
		f.cookie = cookie
		for _, path := range []string{
			"GET /api/session", "GET /api/hosts", "POST /api/hosts", "DELETE /api/hosts/" + h.ID, "POST /api/hosts/" + h.ID + "/token",
			"PUT /api/username", "PUT /api/password", "GET /api/hosts/" + h.ID + "/apps", "POST /api/hosts/" + h.ID + "/containers/x/stop",
			"GET /api/hosts/" + h.ID + "/containers/x/terminal", "GET /api/nope",
		} {
			method, path, _ := strings.Cut(path, " ")
			if res := f.do(t, method, path, "{}", nil); res.StatusCode != 401 {
				t.Errorf("%s: %s %s = %d, want 401", name, method, path, res.StatusCode)
			}
		}
	}
}

func TestLoginCookie(t *testing.T) {
	t.Parallel()
	f := setup(t)
	if c := f.cookie; !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Secure {
		t.Errorf("cookie = %+v, want HttpOnly, SameSite=Strict, and usable without TLS on localhost", c)
	}
	res := f.do(t, "POST", "/api/login", `{"username":"admin","password":"`+f.password+`"}`, map[string]string{"X-Forwarded-Proto": "https"})
	if !res.Cookies()[0].Secure {
		t.Error("the cookie behind a TLS proxy is not Secure")
	}
	if res := f.do(t, "POST", "/api/login", `{"username":"admin","password":"nope"}`, nil); res.StatusCode != 401 {
		t.Errorf("wrong password = %d", res.StatusCode)
	}
	if res := f.do(t, "POST", "/api/logout", "", nil); res.StatusCode != 204 {
		t.Errorf("logout = %d", res.StatusCode)
	}
	if res := f.do(t, "GET", "/api/session", "", nil); res.StatusCode != 401 {
		t.Errorf("session after logout = %d, want 401", res.StatusCode)
	}
}

func TestChangeUsername(t *testing.T) {
	t.Parallel()
	f := setup(t)
	for body, want := range map[string]int{
		`{"current":"admin","username":"  "}`:     400,
		`{"current":"admin","username":"a\nb"}`:   400,
		`{"current":"nope","username":"mallory"}`: 400,
	} {
		if res := f.do(t, "PUT", "/api/username", body, nil); res.StatusCode != want {
			t.Errorf("%s = %d, want %d", body, res.StatusCode, want)
		}
	}
	type session struct{ Username string }
	if got := decode[session](t, f.do(t, "GET", "/api/session", "", nil)); got.Username != "admin" {
		t.Errorf("username after refused changes = %q", got.Username)
	}
	if res := f.do(t, "PUT", "/api/username", `{"current":"admin","username":" mika "}`, nil); res.StatusCode != 204 {
		t.Fatalf("change = %d", res.StatusCode)
	}
	if got := decode[session](t, f.do(t, "GET", "/api/session", "", nil)); got.Username != "mika" {
		t.Errorf("username = %q, want mika", got.Username)
	}
}

func TestSessionTellsOfTheDefaultPassword(t *testing.T) {
	t.Parallel()
	// The UI warns for as long as anyone could log in, and no longer.
	f := setup(t)
	type session struct{ DefaultPassword bool }
	if got := decode[session](t, f.do(t, "GET", "/api/session", "", nil)); !got.DefaultPassword {
		t.Error("a new server does not say that it has the default password")
	}
	res := f.do(t, "PUT", "/api/password", `{"current":"admin","new":"correct horse battery"}`, nil)
	if res.StatusCode != 204 || len(res.Cookies()) != 1 {
		t.Fatalf("change = %d, cookies %v", res.StatusCode, res.Cookies())
	}
	f.cookie = res.Cookies()[0]
	if got := decode[session](t, f.do(t, "GET", "/api/session", "", nil)); got.DefaultPassword {
		t.Error("still the default password after changing it")
	}
}

func TestGuessersBehindAProxyAreToldApart(t *testing.T) {
	t.Parallel()
	// Every request comes from the proxy's address. If that were counted, one
	// guesser would lock everybody out.
	f := setup(t)
	guesser := map[string]string{"X-Forwarded-For": "1.1.1.1, 203.0.113.9"}
	for range 10 {
		f.do(t, "POST", "/api/login", `{"username":"admin","password":"guess"}`, guesser)
	}
	if res := f.do(t, "POST", "/api/login", `{"username":"admin","password":"guess"}`, map[string]string{"X-Forwarded-For": "8.8.8.8, 203.0.113.9"}); res.StatusCode != 429 {
		t.Errorf("guesser with a forged first address = %d, want 429", res.StatusCode)
	}
	if res := f.do(t, "POST", "/api/login", `{"username":"admin","password":"`+f.password+`"}`, map[string]string{"X-Forwarded-For": "198.51.100.7"}); res.StatusCode != 204 {
		t.Errorf("admin = %d, want 204", res.StatusCode)
	}
}

func TestCrossOriginRefused(t *testing.T) {
	t.Parallel()
	// The browser sends the login cookie along with another site's request.
	f := setup(t)
	own := strings.TrimPrefix(f.URL, "http://")
	tests := []struct {
		name, method string
		header       map[string]string
		want         int
	}{
		{"other site", "POST", map[string]string{"Origin": "https://evil.example"}, 403},
		{"other port", "POST", map[string]string{"Origin": "http://127.0.0.1:1"}, 403},
		{"no page", "POST", map[string]string{"Origin": "null"}, 403},
		{"same origin", "POST", map[string]string{"Origin": f.URL}, 503},
		{"own domain behind a TLS proxy", "POST", map[string]string{"Origin": "https://toyoko.example", "Host": "toyoko.example"}, 503},
		{"no Origin (curl)", "POST", nil, 503},
		{"other site WebSocket", "GET", map[string]string{"Origin": "https://evil.example", "Upgrade": "websocket"}, 403},
		{"own WebSocket", "GET", map[string]string{"Origin": "http://" + own, "Upgrade": "websocket"}, 503},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 503 means that it got through: there is no such host.
			if res := f.do(t, tt.method, "/api/hosts/h/containers/a/stop", "", tt.header); res.StatusCode != tt.want {
				t.Errorf("code = %d, want %d", res.StatusCode, tt.want)
			}
		})
	}
}

func TestForward(t *testing.T) {
	t.Parallel()
	f := setup(t)
	a, b := f.addHost(t, "a"), f.addHost(t, "b")
	if a.Image != "agent:test" || len(a.Token) < 26 {
		t.Errorf("new host = %+v", a)
	}
	agent := func(name string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, secret := range []string{"Cookie", "Authorization"} {
				if r.Header.Get(secret) != "" {
					t.Errorf("the agent got the browser's %s", secret)
				}
			}
			w.Header().Set("Content-Type", "application/json")
			// What a broken-into machine might try on the admin's browser.
			w.Header().Set("Set-Cookie", "toyoko_session=mine")
			w.Header().Set("Content-Security-Policy", "default-src *")
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(name + " " + r.Method + " " + r.URL.String())
		})
	}
	stopA, _ := f.agent(t, a, agent("a"))
	f.agent(t, b, agent("b"))

	res := f.do(t, "DELETE", "/api/hosts/"+a.ID+"/images/sha256:12?force=true", "", nil)
	if got := decode[string](t, res); res.StatusCode != 202 || got != "a DELETE /api/images/sha256:12?force=true" {
		t.Errorf("a = %d %q", res.StatusCode, got)
	}
	if len(res.Cookies()) != 0 || strings.Contains(res.Header.Get("Content-Security-Policy"), "*") {
		t.Errorf("the agent's headers reached the browser: %v", res.Header)
	}

	// Unplugging one must not affect the other.
	stopA()
	f.waitOnline(t, a.ID, false)
	if res := f.do(t, "GET", "/api/hosts/"+a.ID+"/apps", "", nil); res.StatusCode != 503 {
		t.Errorf("offline host = %d, want 503", res.StatusCode)
	}
	if got := decode[string](t, f.do(t, "GET", "/api/hosts/"+b.ID+"/apps", "", nil)); got != "b GET /api/apps" {
		t.Errorf("b = %q", got)
	}
}

func TestTerminalEndsWithTheLogin(t *testing.T) {
	t.Parallel()
	f := setup(t)
	h := f.addHost(t, "vps")
	closed := make(chan struct{})
	f.agent(t, h, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		for {
			kind, data, err := conn.Read(context.Background())
			if err != nil {
				close(closed)
				return
			}
			_ = conn.Write(context.Background(), kind, data)
		}
	}))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, f.URL+"/api/hosts/"+h.ID+"/containers/a/terminal", &websocket.DialOptions{
		HTTPHeader: http.Header{"Cookie": {f.cookie.String()}, "Origin": {f.URL}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Write(ctx, websocket.MessageBinary, []byte("ls")); err != nil {
		t.Fatal(err)
	}
	if _, data, err := conn.Read(ctx); err != nil || string(data) != "ls" {
		t.Fatalf("echo = %q, %v", data, err)
	}
	f.do(t, "POST", "/api/logout", "", nil)
	select {
	case <-closed:
	case <-ctx.Done():
		t.Error("the terminal is still open after logging out")
	}
}

func TestRevokedTokens(t *testing.T) {
	t.Parallel()
	// A token is root on that machine's side of the connection, so replacing
	// it must cut off whoever has it at once.
	f := setup(t)
	h := f.addHost(t, "vps")
	_, ended := f.agent(t, h, http.NotFoundHandler())
	res := f.do(t, "POST", "/api/hosts/"+h.ID+"/token", "", nil)
	renewed := decode[token](t, res)
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the agent with the old token is still connected")
	}
	u, _ := url.Parse(f.URL)
	if err := protocol.Connect(t.Context(), u, h.Token, http.NotFoundHandler(), func() {}); err != protocol.ErrToken {
		t.Errorf("old token = %v, want ErrToken", err)
	}
	_, ended = f.agent(t, renewed, http.NotFoundHandler())
	if res := f.do(t, "DELETE", "/api/hosts/"+h.ID, "", nil); res.StatusCode != 204 {
		t.Errorf("remove = %d", res.StatusCode)
	}
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the agent of a removed host is still connected")
	}
	if left := decode[[]host](t, f.do(t, "GET", "/api/hosts", "", nil)); len(left) != 0 {
		t.Errorf("hosts = %v", left)
	}
}

func TestLocalHost(t *testing.T) {
	t.Parallel()
	// The agent next to the server gets its token through a file, once.
	f := setup(t)
	file := filepath.Join(t.TempDir(), "token")
	for range 2 {
		if err := f.hosts.AddLocal(t.Context(), file); err != nil {
			t.Fatal(err)
		}
	}
	list := decode[[]host](t, f.do(t, "GET", "/api/hosts", "", nil))
	if len(list) != 1 || list[0].Name != "local" || list[0].LastSeen != "" {
		t.Fatalf("hosts = %+v, want one that was never seen", list)
	}
	data, _ := os.ReadFile(file)
	f.agent(t, token{ID: list[0].ID, Token: strings.TrimSpace(string(data))}, http.NotFoundHandler())
}
