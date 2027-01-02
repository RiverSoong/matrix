package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxMessageSize = 4 << 20 // 4 MiB

// ServeHTTP implements MCP Streamable HTTP for the /mcp endpoint. Each POST
// carries one JSON-RPC request or notification; responses are JSON. No
// server-initiated SSE stream is offered, so GET answers 405 per the spec.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Task data is private; never let intermediaries cache responses or sniff
	// them as another content type.
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// The server is intended for loopback use; reject browser requests from
	// other origins so a malicious page cannot reach it via DNS rebinding.
	if !originAllowed(r) {
		http.Error(w, "origin not allowed", http.StatusForbidden)
		return
	}
	switch r.Method {
	case http.MethodPost:
		body, err := io.ReadAll(io.LimitReader(r.Body, maxMessageSize+1))
		if err != nil {
			http.Error(w, "read error", http.StatusBadRequest)
			return
		}
		if len(body) > maxMessageSize {
			http.Error(w, "message too large", http.StatusRequestEntityTooLarge)
			return
		}
		responses := s.HandleContext(r.Context(), body)
		if len(responses) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		if sid := r.Header.Get("Mcp-Session-Id"); sid != "" {
			w.Header().Set("Mcp-Session-Id", sid)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if len(responses) == 1 {
			_ = json.NewEncoder(w).Encode(responses[0])
			return
		}
		_ = json.NewEncoder(w).Encode(responses)
	case http.MethodGet, http.MethodDelete:
		w.WriteHeader(http.StatusMethodNotAllowed)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func originAllowed(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true // non-browser clients such as Agents do not send Origin
	}
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return false
	}
	// Check the socket's local address, not r.Host. With DNS rebinding the
	// browser sends Host: attacker.example while actually connecting to
	// 127.0.0.1, so trusting r.Host would disable this guard exactly when it
	// is needed.
	if localAddrLoopback(r) {
		return isLoopback(u.Hostname())
	}
	// On non-loopback listeners only same-origin browser requests pass this
	// check; cross-origin requests cannot present a Bearer token without CORS
	// preflight (which this server does not offer).
	return strings.EqualFold(u.Host, r.Host)
}

func localAddrLoopback(r *http.Request) bool {
	addr, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok {
		return true // direct ServeHTTP calls: assume loopback, the strictest path
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return true
	}
	return isLoopback(host)
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// HTTPOptions configures the Streamable HTTP listener. RequireLocalToken
// decides whether loopback clients also need the Bearer token; non-loopback
// clients always do.
type HTTPOptions struct {
	Addr              string
	Token             string
	RequireLocalToken bool
}

// StartHTTP listens on addr (e.g. 127.0.0.1:8765) and serves /mcp until the
// returned stop function is called. It reports the actual bound URL.
func (s *Server) StartHTTP(addr string) (stop func(), url string, err error) {
	return s.StartHTTPWithOptions(HTTPOptions{Addr: addr})
}

// StartHTTPWithToken serves /mcp with Bearer authentication on non-loopback
// connections while leaving loopback open.
func (s *Server) StartHTTPWithToken(addr, token string) (stop func(), url string, err error) {
	return s.StartHTTPWithOptions(HTTPOptions{Addr: addr, Token: token})
}

// StartHTTPWithOptions serves /mcp according to opts. Non-loopback connections
// are refused when Token is empty and otherwise require
// "Authorization: Bearer <token>". Loopback connections require the token only
// when RequireLocalToken is set.
func (s *Server) StartHTTPWithOptions(opts HTTPOptions) (stop func(), url string, err error) {
	ln, err := net.Listen("tcp", opts.Addr)
	if err != nil {
		return nil, "", err
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", tokenGuard{
		next:              s,
		token:             opts.Token,
		requireLocalToken: opts.RequireLocalToken,
	})
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() { _ = srv.Serve(ln) }()
	stop = func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
	return stop, "http://" + ln.Addr().String() + "/mcp", nil
}

// tokenGuard enforces Bearer authentication for LAN access, and optionally for
// loopback access when the user has enabled "require token on this machine".
type tokenGuard struct {
	next              http.Handler
	token             string
	requireLocalToken bool
}

func (g tokenGuard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if localAddrLoopback(r) && !g.requireLocalToken {
		g.next.ServeHTTP(w, r)
		return
	}
	if g.token == "" {
		http.Error(w, ErrTokenRequired.Error(), http.StatusForbidden)
		return
	}
	if !bearerMatches(r.Header.Get("Authorization"), g.token) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="matrix-mcp"`)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	g.next.ServeHTTP(w, r)
}
