// Package api holds the server's HTTP handlers: the login, the hosts, and
// everything about one host, which is passed on to its agent.
package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"toyoko/internal/protocol"
	"toyoko/internal/server/auth"
	"toyoko/internal/server/hosts"
	"toyoko/internal/server/store"
)

const (
	cookieName = "toyoko_session"
	// maxBody is for the server's own requests; agents have their own limit.
	maxBody = 16 << 10
	// maxName is for hosts and the username.
	maxName = 64
)

// Server serves the HTTP API.
type Server struct {
	auth       *auth.Manager
	hosts      *hosts.Registry
	agentImage string
	log        *slog.Logger
}

func New(auth *auth.Manager, hosts *hosts.Registry, agentImage string, log *slog.Logger) *Server {
	return &Server{auth: auth, hosts: hosts, agentImage: agentImage, log: log}
}

// Handler returns the API routes, and ui for everything outside /api/.
func (s *Server) Handler(ui http.Handler) http.Handler {
	private := http.NewServeMux()
	private.HandleFunc("GET /api/session", s.session)
	private.HandleFunc("POST /api/logout", s.logout)
	private.HandleFunc("PUT /api/username", s.changeUsername)
	private.HandleFunc("PUT /api/password", s.changePassword)
	private.HandleFunc("GET /api/hosts", s.listHosts)
	private.HandleFunc("POST /api/hosts", s.addHost)
	private.HandleFunc("DELETE /api/hosts/{host}", s.removeHost)
	private.HandleFunc("POST /api/hosts/{host}/token", s.renewToken)
	private.HandleFunc("/api/hosts/{host}/{path...}", s.forward)

	mux := http.NewServeMux()
	// The only routes that need no login. Agents bring their own token.
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("GET "+protocol.ConnectPath, s.hosts.Connect)
	mux.Handle("/api/", s.requireLogin(private))
	mux.Handle("/", ui)
	return secureHeaders(sameOrigin(mux))
}

func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			// Answers may come from an agent; none of them is ever a page.
			w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		}
		next.ServeHTTP(w, r)
	})
}

// sameOrigin refuses requests that change something, and WebSocket upgrades,
// when they come from another site's page: the browser would send the login
// cookie along. Requests with no Origin header (curl, same-origin GETs) pass.
func sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		safe := r.Method == http.MethodGet || r.Method == http.MethodHead
		upgrade := r.Header.Get("Upgrade") != ""
		if origin := r.Header.Get("Origin"); origin != "" && (!safe || upgrade) {
			if u, err := url.Parse(origin); err != nil || u.Host != r.Host {
				writeError(w, http.StatusForbidden, "cross-origin request refused; a reverse proxy in front of Toyoko must keep the Host header")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(cookieName)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "not logged in")
			return
		}
		ctx, done, ok, err := s.auth.Session(r.Context(), cookie.Value)
		if err != nil {
			s.serverError(w, "check session", err)
			return
		}
		if !ok {
			writeError(w, http.StatusUnauthorized, "not logged in")
			return
		}
		defer done()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !readBody(w, r, &body) {
		return
	}
	address := clientAddress(r)
	token, err := s.auth.Login(r.Context(), address, strings.TrimSpace(body.Username), body.Password)
	if err != nil {
		s.passwordError(w, address, http.StatusUnauthorized, "wrong username or password", err)
		return
	}
	s.log.Info("login", slog.String("address", address))
	setCookie(w, r, token, auth.SessionLength)
	w.WriteHeader(http.StatusNoContent)
}

type session struct {
	Username string `json:"username"`
	// DefaultPassword makes the UI warn: anyone could log in.
	DefaultPassword bool `json:"defaultPassword"`
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	username, err := s.auth.Username(r.Context())
	if err != nil {
		s.serverError(w, "get session", err)
		return
	}
	isDefault, err := s.auth.DefaultPassword(r.Context())
	if err != nil {
		s.serverError(w, "get session", err)
		return
	}
	writeJSON(w, http.StatusOK, session{Username: username, DefaultPassword: isDefault})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(cookieName)
	if err == nil {
		err = s.auth.Logout(r.Context(), cookie.Value)
	}
	if err != nil {
		s.serverError(w, "logout", err)
		return
	}
	setCookie(w, r, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) changeUsername(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Current  string `json:"current"`
		Username string `json:"username"`
	}
	if !readBody(w, r, &body) {
		return
	}
	name, ok := validName(w, body.Username)
	if !ok {
		return
	}
	address := clientAddress(r)
	if err := s.auth.ChangeUsername(r.Context(), address, body.Current, name); err != nil {
		s.passwordError(w, address, http.StatusBadRequest, "wrong password", err)
		return
	}
	s.log.Info("username changed", slog.String("address", address))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !readBody(w, r, &body) {
		return
	}
	address := clientAddress(r)
	token, err := s.auth.ChangePassword(r.Context(), address, body.Current, body.New)
	if err != nil {
		// Not 401: the browser is still logged in.
		s.passwordError(w, address, http.StatusBadRequest, "wrong password", err)
		return
	}
	s.log.Info("password changed", slog.String("address", address))
	setCookie(w, r, token, auth.SessionLength)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) passwordError(w http.ResponseWriter, address string, status int, wrong string, err error) {
	switch {
	case errors.Is(err, auth.ErrWrongPassword):
		s.log.Warn(wrong, slog.String("address", address))
		writeError(w, status, wrong)
	case errors.Is(err, auth.ErrTooMany):
		writeError(w, http.StatusTooManyRequests, "too many attempts, try again in 15 minutes")
	case errors.Is(err, auth.ErrTooShort):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		s.serverError(w, "check password", err)
	}
}

// setCookie keeps the session where scripts can't read it and other sites
// can't use it. Behind a proxy with TLS it is never sent unencrypted.
func setCookie(w http.ResponseWriter, r *http.Request, token string, age time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: "/", MaxAge: int(age / time.Second),
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
		Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	})
}

// clientAddress is who failed logins are counted against. Behind a reverse
// proxy that is the last address the proxy added; a client that connects
// directly could write anything there, but not from a private address.
func clientAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
		forwarded := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if last := net.ParseIP(strings.TrimSpace(forwarded[len(forwarded)-1])); last != nil {
			ip = last
		}
	}
	if ip == nil {
		return host
	}
	if ip.To4() == nil {
		// One customer gets a whole /64, so count that as one address.
		return ip.Mask(net.CIDRMask(64, 128)).String()
	}
	return ip.String()
}

type host struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Online bool   `json:"online"`
	// LastSeen is empty when its agent never connected.
	LastSeen string `json:"lastSeen"`
}

func (s *Server) listHosts(w http.ResponseWriter, r *http.Request) {
	list, err := s.hosts.List(r.Context())
	if err != nil {
		s.serverError(w, "list hosts", err)
		return
	}
	out := make([]host, 0, len(list))
	for _, h := range list {
		item := host{ID: h.ID, Name: h.Name, Online: h.Online}
		if !h.LastSeen.IsZero() {
			item.LastSeen = h.LastSeen.UTC().Format(time.RFC3339)
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, out)
}

// newToken is what the UI needs to show the install command. The token is
// not stored, so this is the only time anyone sees it.
type newToken struct {
	ID    string `json:"id"`
	Token string `json:"token"`
	Image string `json:"image"`
}

func (s *Server) addHost(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if !readBody(w, r, &body) {
		return
	}
	name, ok := validName(w, body.Name)
	if !ok {
		return
	}
	id, token, err := s.hosts.Add(r.Context(), name)
	if err != nil {
		s.serverError(w, "add host", err)
		return
	}
	s.log.Info("host added", slog.String("host", id), slog.String("name", name))
	s.writeToken(w, http.StatusCreated, id, token)
}

func (s *Server) renewToken(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("host")
	token, err := s.hosts.Renew(r.Context(), id)
	if err != nil {
		s.hostError(w, "renew token", err)
		return
	}
	s.log.Info("host token renewed", slog.String("host", id))
	s.writeToken(w, http.StatusOK, id, token)
}

func (s *Server) writeToken(w http.ResponseWriter, status int, id, token string) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, status, newToken{ID: id, Token: token, Image: s.agentImage})
}

func (s *Server) removeHost(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("host")
	if err := s.hosts.Remove(r.Context(), id); err != nil {
		s.hostError(w, "remove host", err)
		return
	}
	s.log.Info("host removed", slog.String("host", id))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) hostError(w http.ResponseWriter, action string, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "host not found")
		return
	}
	s.serverError(w, action, err)
}

func (s *Server) forward(w http.ResponseWriter, r *http.Request) {
	s.hosts.Forward(w, r, r.PathValue("host"), r.PathValue("path"), func(w http.ResponseWriter, err error) {
		if errors.Is(err, hosts.ErrOffline) {
			writeError(w, http.StatusServiceUnavailable, "host is offline")
			return
		}
		writeError(w, http.StatusBadGateway, "the connection to the host broke")
	})
}

// serverError logs the real cause and sends the browser a safe message.
func (s *Server) serverError(w http.ResponseWriter, action string, err error) {
	s.log.Error(action, slog.Any("err", err))
	writeError(w, http.StatusInternalServerError, "request failed, see the server log")
}

func readBody(w http.ResponseWriter, r *http.Request, into any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(into); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

func validName(w http.ResponseWriter, name string) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > maxName || strings.ContainsFunc(name, func(c rune) bool { return !unicode.IsPrint(c) }) {
		writeError(w, http.StatusBadRequest, "the name must have 1 to 64 characters")
		return "", false
	}
	return name, true
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		// Headers are already sent, so the client only sees a cut-off body.
		slog.Warn("write json response", slog.Any("err", err))
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
