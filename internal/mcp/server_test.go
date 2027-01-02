package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/riversoong/matrix/internal/model"
	"github.com/riversoong/matrix/internal/store"
)

func newServer(t *testing.T) *Server {
	t.Helper()
	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	return New(repo)
}

func rpc(t *testing.T, s *Server, method string, params any) *Response {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": method, "params": params,
	})
	if err != nil {
		t.Fatal(err)
	}
	resp := s.HandleMessage(raw)
	if resp == nil {
		t.Fatalf("%s produced no response", method)
	}
	return resp
}

func useTool(t *testing.T, s *Server, name string, args map[string]any) (map[string]any, bool) {
	t.Helper()
	resp := rpc(t, s, "tools/call", map[string]any{"name": name, "arguments": args})
	if resp.Error != nil {
		t.Fatalf("tools/call(%s) error: %+v", name, resp.Error)
	}
	b, err := json.Marshal(resp.Result)
	if err != nil {
		t.Fatal(err)
	}
	var res CallResult
	if err := json.Unmarshal(b, &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Content) != 1 || res.Content[0].Type != "text" {
		t.Fatalf("tools/call(%s) returned %+v", name, res)
	}
	data := map[string]any{}
	if res.IsError {
		data["error"] = res.Content[0].Text
		return data, true
	}
	if err := json.Unmarshal([]byte(res.Content[0].Text), &data); err != nil {
		t.Fatalf("tool text is not JSON: %q", res.Content[0].Text)
	}
	return data, false
}

func TestProtocolBasics(t *testing.T) {
	s := newServer(t)

	resp := rpc(t, s, "initialize", map[string]any{"protocolVersion": "2025-06-18"})
	if resp.Error != nil {
		t.Fatalf("initialize error: %+v", resp.Error)
	}
	b, _ := json.Marshal(resp.Result)
	var init struct {
		ProtocolVersion string         `json:"protocolVersion"`
		Capabilities    map[string]any `json:"capabilities"`
		ServerInfo      map[string]any `json:"serverInfo"`
	}
	_ = json.Unmarshal(b, &init)
	if init.ProtocolVersion != "2025-06-18" || init.ServerInfo["name"] != serverName {
		t.Fatalf("unexpected initialize result: %+v", init)
	}
	if _, ok := init.Capabilities["tools"]; !ok {
		t.Fatal("initialize did not advertise tools")
	}

	if resp := rpc(t, s, "ping", map[string]any{}); resp.Error != nil {
		t.Fatalf("ping error: %+v", resp.Error)
	}
	resp = rpc(t, s, "tools/list", map[string]any{})
	b, _ = json.Marshal(resp.Result)
	var list struct {
		Tools []Tool `json:"tools"`
	}
	_ = json.Unmarshal(b, &list)
	if len(list.Tools) < 8 {
		t.Fatalf("tools/list offered only %d tools", len(list.Tools))
	}

	if resp := rpc(t, s, "no/such/method", map[string]any{}); resp.Error == nil || resp.Error.Code != -32601 {
		t.Fatalf("unknown method = %+v, want -32601", resp)
	}
	if resp := s.HandleMessage([]byte("{bad json")); resp.Error == nil || resp.Error.Code != -32700 {
		t.Fatalf("bad json = %+v, want -32700", resp)
	}
	if resp := s.HandleMessage([]byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)); resp != nil {
		t.Fatalf("notification should have no response, got %+v", resp)
	}
}

func TestTaskToolsLifecycle(t *testing.T) {
	s := newServer(t)

	created, isErr := useTool(t, s, "create_task", map[string]any{
		"title": "写周报", "quadrant": 1, "due": "2026-12-30", "tags": []string{"工作", "周报"},
	})
	if isErr {
		t.Fatalf("create_task failed: %v", created)
	}
	id := created["id"].(float64)
	if created["due"] != "2026-12-30" || created["quadrant_name"] != "重要且紧急" {
		t.Fatalf("created task = %v", created)
	}

	got, _ := useTool(t, s, "get_task", map[string]any{"id": id})
	if got["title"] != "写周报" {
		t.Fatalf("get_task = %v", got)
	}

	listed, _ := useTool(t, s, "list_tasks", map[string]any{"quadrant": 1, "tag": "工作"})
	if listed["count"].(float64) != 1 {
		t.Fatalf("list_tasks = %v", listed)
	}

	updated, _ := useTool(t, s, "update_task", map[string]any{
		"id": id, "notes": "补充数据", "due": nil, "tags": []string{"周报"},
	})
	if updated["notes"] != "补充数据" || updated["due"] != nil {
		t.Fatalf("update_task = %v", updated)
	}
	tags, _ := useTool(t, s, "list_tags", map[string]any{})
	if tags["count"].(float64) != 2 {
		t.Fatalf("list_tags = %v", tags)
	}

	done, _ := useTool(t, s, "set_task_done", map[string]any{"id": id, "done": true})
	if done["done"] != true {
		t.Fatalf("set_task_done = %v", done)
	}

	moved, _ := useTool(t, s, "move_task", map[string]any{"id": id, "quadrant": 2})
	if moved["quadrant"].(float64) != 2 {
		t.Fatalf("move_task = %v", moved)
	}

	batch, _ := useTool(t, s, "batch_create_tasks", map[string]any{
		"tasks": []map[string]any{
			{"title": "读书", "quadrant": 2},
			{"title": "整理桌面", "quadrant": 4},
		},
	})
	if batch["created"].(float64) != 2 {
		t.Fatalf("batch_create_tasks = %v", batch)
	}

	overview, _ := useTool(t, s, "matrix_overview", map[string]any{})
	if overview["total"].(float64) != 3 || overview["done"].(float64) != 1 {
		t.Fatalf("matrix_overview = %v", overview)
	}
	if _, ok := overview["ai_context"]; !ok {
		t.Fatal("matrix_overview should expose ai_context")
	}
	if _, ok := overview["workload"]; !ok {
		t.Fatal("matrix_overview should expose workload")
	}

	deleted, _ := useTool(t, s, "delete_task", map[string]any{"id": id})
	if deleted["deleted"].(float64) != id {
		t.Fatalf("delete_task = %v", deleted)
	}
	_, isErr = useTool(t, s, "get_task", map[string]any{"id": id})
	if !isErr {
		t.Fatal("get_task on deleted task should report isError")
	}

	_, isErr = useTool(t, s, "create_task", map[string]any{"title": "", "quadrant": 1})
	if !isErr {
		t.Fatal("empty title should be an error")
	}
	_, isErr = useTool(t, s, "create_task", map[string]any{"title": "x", "quadrant": 9})
	if !isErr {
		t.Fatal("invalid quadrant should be an error")
	}
}

// mcpHandler mirrors the handler chain installed by StartHTTPWithToken.
// Tests drive it in-process so no test issues an outbound request to a
// dynamically bound port.
func mcpHandler(s *Server, token string) http.Handler {
	return mcpHandlerWithOptions(s, HTTPOptions{Token: token})
}

func mcpHandlerWithOptions(s *Server, opts HTTPOptions) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/mcp", tokenGuard{
		next:              s,
		token:             opts.Token,
		requireLocalToken: opts.RequireLocalToken,
	})
	return mux
}

type httpCall struct {
	method  string
	body    string
	headers map[string]string
	localIP string
	host    string
}

func callMCP(t *testing.T, h http.Handler, call httpCall) *httptest.ResponseRecorder {
	t.Helper()
	ip := call.localIP
	if ip == "" {
		ip = "127.0.0.1"
	}
	host := call.host
	if host == "" {
		host = "127.0.0.1:8765"
	}
	target := "http://" + host + "/mcp"
	if call.method == "" {
		call.method = http.MethodPost
	}
	req := httptest.NewRequest(call.method, target, strings.NewReader(call.body))
	req = req.WithContext(context.WithValue(req.Context(), http.LocalAddrContextKey,
		&net.TCPAddr{IP: net.ParseIP(ip), Port: 8765}))
	for k, v := range call.headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestStartHTTPReportsBoundURL(t *testing.T) {
	s := newServer(t)
	stop, url, err := s.StartHTTP("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if !strings.HasPrefix(url, "http://127.0.0.1:") || !strings.HasSuffix(url, "/mcp") {
		t.Fatalf("unexpected URL %q", url)
	}
	if _, port, err := net.SplitHostPort(strings.TrimSuffix(strings.TrimPrefix(url, "http://"), "/mcp")); err != nil || port == "0" {
		t.Fatalf("unexpected bound address in %q: %v", url, err)
	}
	token, err := GenerateToken()
	if err != nil {
		t.Fatal(err)
	}
	stopWithToken, urlWithToken, err := s.StartHTTPWithToken("127.0.0.1:0", token)
	if err != nil {
		t.Fatal(err)
	}
	defer stopWithToken()
	if !strings.HasPrefix(urlWithToken, "http://127.0.0.1:") || !strings.HasSuffix(urlWithToken, "/mcp") {
		t.Fatalf("unexpected token URL %q", urlWithToken)
	}
}

func TestHTTPTransport(t *testing.T) {
	h := mcpHandler(newServer(t), "")
	jsonHeaders := map[string]string{
		"Content-Type": "application/json",
		"Accept":       "application/json, text/event-stream",
	}

	rec := callMCP(t, h, httpCall{body: `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`, headers: jsonHeaders})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"protocolVersion":"2025-03-26"`) {
		t.Fatalf("initialize: status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = callMCP(t, h, httpCall{body: `{"jsonrpc":"2.0","method":"notifications/initialized"}`, headers: jsonHeaders})
	if rec.Code != http.StatusAccepted || rec.Body.Len() != 0 {
		t.Fatalf("notification: status=%d body=%q", rec.Code, rec.Body.String())
	}
	rec = callMCP(t, h, httpCall{body: `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"create_task","arguments":{"title":"HTTP 任务","quadrant":2}}}`, headers: jsonHeaders})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "HTTP 任务") {
		t.Fatalf("create_task: status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = callMCP(t, h, httpCall{method: http.MethodGet})
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /mcp = %d, want 405", rec.Code)
	}
}

func TestHTTPRejectsForeignOrigin(t *testing.T) {
	h := mcpHandler(newServer(t), "")
	body := `{"jsonrpc":"2.0","id":1,"method":"ping"}`

	for _, tc := range []struct {
		origin string
		want   int
	}{
		{"http://evil.example", http.StatusForbidden},
		{"http://127.0.0.1:8765", http.StatusOK},
		{"", http.StatusOK},
	} {
		headers := map[string]string{}
		if tc.origin != "" {
			headers["Origin"] = tc.origin
		}
		rec := callMCP(t, h, httpCall{body: body, headers: headers})
		if rec.Code != tc.want {
			t.Fatalf("origin=%q: status=%d, want %d", tc.origin, rec.Code, tc.want)
		}
	}
}

func TestHTTPRejectsReboundHostOrigin(t *testing.T) {
	h := mcpHandler(newServer(t), "")

	// A rebound domain resolves to 127.0.0.1, so the browser connects to
	// loopback while sending Host/Origin of the attacker's domain.
	rec := callMCP(t, h, httpCall{
		body:    `{"jsonrpc":"2.0","id":1,"method":"ping"}`,
		host:    "evil.example",
		headers: map[string]string{"Origin": "http://evil.example"},
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("rebound origin: status=%d, want 403", rec.Code)
	}
}

func TestHTTPBodyLimitAndHeaders(t *testing.T) {
	h := mcpHandler(newServer(t), "")

	rec := callMCP(t, h, httpCall{body: strings.Repeat(" ", maxMessageSize+1), headers: map[string]string{"Content-Type": "application/json"}})
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body: status=%d, want 413", rec.Code)
	}

	rec = callMCP(t, h, httpCall{body: `{"jsonrpc":"2.0","id":1,"method":"ping"}`, headers: map[string]string{"Content-Type": "application/json"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("ping: status=%d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}
}

func TestHTTPLoopbackNeedsNoTokenByDefault(t *testing.T) {
	token, err := GenerateToken()
	if err != nil {
		t.Fatal(err)
	}
	h := mcpHandler(newServer(t), token)
	body := `{"jsonrpc":"2.0","id":1,"method":"ping"}`

	// A persisted token (e.g. from a previous LAN-access session) must never
	// block loopback clients while "require token for local access" is off.
	for _, auth := range []string{"", "Bearer wrong", "Bearer " + token} {
		headers := map[string]string{}
		if auth != "" {
			headers["Authorization"] = auth
		}
		rec := callMCP(t, h, httpCall{body: body, headers: headers})
		if rec.Code != http.StatusOK {
			t.Fatalf("loopback auth=%q: status=%d, want 200", auth, rec.Code)
		}
	}
}

func TestHTTPLocalTokenToggle(t *testing.T) {
	token, err := GenerateToken()
	if err != nil {
		t.Fatal(err)
	}
	body := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	lanIP := "192.168.1.10"

	for _, tc := range []struct {
		name       string
		opts       HTTPOptions
		localIP    string
		host       string
		auth       string
		wantStatus int
	}{
		{"local off no auth", HTTPOptions{Token: token}, "", "", "", http.StatusOK},
		{"local off wrong auth", HTTPOptions{Token: token}, "", "", "Bearer wrong", http.StatusOK},
		{"local on no auth", HTTPOptions{Token: token, RequireLocalToken: true}, "", "", "", http.StatusUnauthorized},
		{"local on wrong auth", HTTPOptions{Token: token, RequireLocalToken: true}, "", "", "Bearer wrong", http.StatusUnauthorized},
		{"local on valid auth", HTTPOptions{Token: token, RequireLocalToken: true}, "", "", "Bearer " + token, http.StatusOK},
		{"local on missing token", HTTPOptions{RequireLocalToken: true}, "", "", "", http.StatusForbidden},
		{"LAN local off no auth", HTTPOptions{Token: token}, lanIP, lanIP + ":8765", "", http.StatusUnauthorized},
		{"LAN local on valid auth", HTTPOptions{Token: token, RequireLocalToken: true}, lanIP, lanIP + ":8765", "Bearer " + token, http.StatusOK},
		{"LAN missing token", HTTPOptions{}, lanIP, lanIP + ":8765", "", http.StatusForbidden},
	} {
		headers := map[string]string{}
		if tc.auth != "" {
			headers["Authorization"] = tc.auth
		}
		rec := callMCP(t, mcpHandlerWithOptions(newServer(t), tc.opts), httpCall{
			body:    body,
			localIP: tc.localIP,
			host:    tc.host,
			headers: headers,
		})
		if rec.Code != tc.wantStatus {
			t.Fatalf("%s: status=%d, want %d (body=%s)", tc.name, rec.Code, tc.wantStatus, rec.Body.String())
		}
	}
}

func TestHTTPLANRequiresValidToken(t *testing.T) {
	token, err := GenerateToken()
	if err != nil {
		t.Fatal(err)
	}
	h := mcpHandler(newServer(t), token)
	body := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	lanIP := "192.168.1.10"

	for _, tc := range []struct {
		auth string
		want int
	}{
		{"", http.StatusUnauthorized},
		{"Bearer wrong", http.StatusUnauthorized},
		{"Basic " + token, http.StatusUnauthorized},
		{"Bearer " + token, http.StatusOK},
	} {
		headers := map[string]string{}
		if tc.auth != "" {
			headers["Authorization"] = tc.auth
		}
		rec := callMCP(t, h, httpCall{body: body, localIP: lanIP, host: lanIP + ":8765", headers: headers})
		if rec.Code != tc.want {
			t.Fatalf("LAN auth=%q: status=%d, want %d", tc.auth, rec.Code, tc.want)
		}
	}
}

func TestTokenPersistenceAndRotation(t *testing.T) {
	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = repo.Close() }()

	first, err := LoadOrCreateToken(repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) < 32 {
		t.Fatalf("token too short: %q", first)
	}
	reloaded, err := LoadOrCreateToken(repo)
	if err != nil || reloaded != first {
		t.Fatalf("token did not persist: %q vs %q, %v", reloaded, first, err)
	}
	rotated, err := RotateToken(repo)
	if err != nil || rotated == first {
		t.Fatalf("rotation failed: %q vs %q, %v", rotated, first, err)
	}
	if saved, err := LoadOrCreateToken(repo); err != nil || saved != rotated {
		t.Fatalf("rotated token did not persist: %q vs %q, %v", saved, rotated, err)
	}
}

func TestHTTPRejectsNonLoopbackWithoutToken(t *testing.T) {
	s := newServer(t)
	body := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	lanAddr := &net.TCPAddr{IP: net.ParseIP("192.168.1.10"), Port: 8765}
	req := httptest.NewRequest(http.MethodPost, "http://192.168.1.10:8765/mcp", strings.NewReader(body))
	req = req.WithContext(context.WithValue(req.Context(), http.LocalAddrContextKey, lanAddr))
	rec := httptest.NewRecorder()
	(tokenGuard{next: s}).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-loopback without token: status=%d, want 403", rec.Code)
	}

	token, err := GenerateToken()
	if err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodPost, "http://192.168.1.10:8765/mcp", strings.NewReader(body))
	req = req.WithContext(context.WithValue(req.Context(), http.LocalAddrContextKey, lanAddr))
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	(tokenGuard{next: s, token: token}).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("non-loopback with token: status=%d, want 200", rec.Code)
	}
}

func TestStdioTransport(t *testing.T) {
	s := newServer(t)
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"create_task","arguments":{"title":"Stdio 任务","quadrant":3}}}`,
	}, "\n") + "\n"
	var out bytes.Buffer
	if err := s.ServeStdio(strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 responses, got %d: %q", len(lines), out.String())
	}
	if !strings.Contains(lines[0], `"protocolVersion":"2025-06-18"`) {
		t.Fatalf("first response = %s", lines[0])
	}
	if !strings.Contains(lines[1], "Stdio 任务") {
		t.Fatalf("second response = %s", lines[1])
	}
}

func TestHTTPNonLoopbackOrigin(t *testing.T) {
	token, err := GenerateToken()
	if err != nil {
		t.Fatal(err)
	}
	h := mcpHandler(newServer(t), token)
	body := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	lanIP := "192.168.1.10"
	lanHost := lanIP + ":8765"

	for _, tc := range []struct {
		name   string
		origin string
		want   int
	}{
		{"same origin", "http://" + lanHost, http.StatusOK},
		{"foreign origin", "http://evil.example", http.StatusForbidden},
		{"loopback origin", "http://127.0.0.1:8765", http.StatusForbidden},
		{"malformed origin", "javascript:alert(1)", http.StatusForbidden},
	} {
		rec := callMCP(t, h, httpCall{
			body:    body,
			localIP: lanIP,
			host:    lanHost,
			headers: map[string]string{"Origin": tc.origin, "Authorization": "Bearer " + token},
		})
		if rec.Code != tc.want {
			t.Fatalf("%s (origin=%q): status=%d, want %d", tc.name, tc.origin, rec.Code, tc.want)
		}
	}
}

func TestRequestCancellation(t *testing.T) {
	s := newServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	for _, body := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"create_task","arguments":{"title":"X","quadrant":1}}}`,
	} {
		resp := s.HandleMessageContext(ctx, []byte(body))
		if resp == nil || resp.Error == nil || resp.Error.Code != errCancelled {
			t.Fatalf("cancelled request %s = %+v, want %d", body, resp, errCancelled)
		}
	}
	batch := s.HandleContext(ctx, []byte(`[{"jsonrpc":"2.0","id":1,"method":"ping"}]`))
	if len(batch) != 1 || batch[0].Error == nil || batch[0].Error.Code != errCancelled {
		t.Fatalf("cancelled batch = %+v", batch)
	}

	// A cancelled HTTP request propagates r.Context() into the handler.
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8765/mcp",
		strings.NewReader(`{"jsonrpc":"2.0","id":3,"method":"ping"}`))
	reqCtx, reqCancel := context.WithCancel(req.Context())
	reqCancel()
	rec := httptest.NewRecorder()
	mcpHandler(s, "").ServeHTTP(rec, req.WithContext(reqCtx))
	if !strings.Contains(rec.Body.String(), `"code":-32800`) {
		t.Fatalf("cancelled HTTP body = %s", rec.Body.String())
	}

	// Cancellation before a write must not create a task.
	all, err := s.repo.All()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 0 {
		t.Fatalf("cancelled request created %d tasks", len(all))
	}
}

func TestQuadrantGuidanceConsistency(t *testing.T) {
	s := newServer(t)
	list := rpc(t, s, "tools/list", map[string]any{})
	b, _ := json.Marshal(list.Result)
	var catalog struct {
		Tools []Tool `json:"tools"`
	}
	if err := json.Unmarshal(b, &catalog); err != nil {
		t.Fatal(err)
	}
	var schemaDesc string
	for _, tool := range catalog.Tools {
		if tool.Name == "create_task" {
			schemaDesc = tool.InputSchema["properties"].(map[string]any)["quadrant"].(map[string]any)["description"].(string)
		}
	}
	if schemaDesc != quadrantSchemaDescription() {
		t.Fatalf("schema description = %q, want %q", schemaDesc, quadrantSchemaDescription())
	}

	overview, isErr := useTool(t, s, "matrix_overview", map[string]any{})
	if isErr {
		t.Fatalf("matrix_overview failed: %v", overview)
	}
	quadrants := overview["quadrants"].(map[string]any)
	for _, q := range model.Quadrants {
		entry := quadrants[fmt.Sprint(int(q))].(map[string]any)
		want := quadrantStrategy(q)
		if entry["name"] != want.Name || entry["strategy"] != want.Strategy {
			t.Fatalf("Q%d overview = %v, want %+v", q, entry, want)
		}
		if !strings.Contains(schemaDesc, fmt.Sprintf("%d=%s(%s)", int(q), want.Name, strings.SplitN(want.Strategy, "：", 2)[0])) {
			t.Fatalf("schema description missing Q%d: %q", q, schemaDesc)
		}
		if !strings.Contains(overview["plan_guide"].(string), fmt.Sprintf("%s%s(Q%d)", want.Name, strings.SplitN(want.Strategy, "：", 2)[0], int(q))) {
			t.Fatalf("plan_guide missing Q%d: %s", q, overview["plan_guide"])
		}
	}
}

func TestToolRegistryConsistency(t *testing.T) {
	s := newServer(t)
	tools := s.Tools()
	if len(tools) != len(toolSpecs) || len(tools) == 0 {
		t.Fatalf("Tools() returned %d, registry has %d", len(tools), len(toolSpecs))
	}
	seen := map[string]bool{}
	for _, tool := range tools {
		if seen[tool.Name] {
			t.Fatalf("duplicate tool %q", tool.Name)
		}
		seen[tool.Name] = true
		spec, ok := toolIndex[tool.Name]
		if !ok || spec.handle == nil || spec.description != tool.Description {
			t.Fatalf("tool %q missing a matching registry handler", tool.Name)
		}
	}
	if len(toolIndex) != len(toolSpecs) {
		t.Fatalf("toolIndex has %d entries, want %d", len(toolIndex), len(toolSpecs))
	}
	_, isErr := useTool(t, s, "no/such/tool", map[string]any{})
	if !isErr {
		t.Fatal("unknown tool should report isError")
	}
}
