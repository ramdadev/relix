package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/matramdans/relix/internal/whatsapp"
)

// mcp sends one JSON-RPC request and returns its result, or the error as text.
func (c *client) mcp(path, method string, params any) (result map[string]any, failed string) {
	c.t.Helper()
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 9007199254740993, "method": method, "params": params})
	var answer struct {
		ID     json.Number
		Result map[string]any
		Error  *rpcError
	}
	if err := json.Unmarshal([]byte(c.do("POST", path, string(body), http.StatusOK)), &answer); err != nil {
		c.t.Fatal(err)
	}
	if answer.ID != "9007199254740993" {
		c.t.Errorf("answered id %s", answer.ID)
	}
	if answer.Error != nil {
		return nil, answer.Error.Message
	}
	return answer.Result, ""
}

// call runs a tool and returns its text, or the error it gave the AI.
func (c *client) call(path, name string, args map[string]any) (text, failed string) {
	c.t.Helper()
	result, failed := c.mcp(path, "tools/call", map[string]any{"name": name, "arguments": args})
	if failed != "" {
		return "", failed
	}
	text, _ = result["content"].([]any)[0].(map[string]any)["text"].(string)
	if result["isError"] == true {
		return "", text
	}
	return text, ""
}

func (c *client) toolNames(path string) (names []string) {
	c.t.Helper()
	result, _ := c.mcp(path, "tools/list", nil)
	for _, t := range result["tools"].([]any) {
		names = append(names, t.(map[string]any)["name"].(string))
	}
	return names
}

func TestMCPLegacy(t *testing.T) {
	c, _ := newClient(t, "global")
	c.header.Set("Authorization", "Bearer wrong")
	c.do("POST", "/mcp", `{}`, http.StatusUnauthorized)
	c.header = http.Header{"Authorization": {"Bearer global"}}

	result, _ := c.mcp("/mcp", "initialize", map[string]any{"protocolVersion": "2025-06-18"})
	if result["protocolVersion"] != "2025-06-18" || result["instructions"] == "" {
		t.Errorf("initialize = %v", result)
	}
	if result, _ = c.mcp("/mcp", "initialize", map[string]any{"protocolVersion": "1999-01-01"}); result["protocolVersion"] != mcpLegacyVersions[0] {
		t.Errorf("unknown version = %v", result)
	}
	if body := c.do("POST", "/mcp", `{"jsonrpc":"2.0","method":"notifications/initialized"}`, http.StatusAccepted); body != "" {
		t.Errorf("a notification got %q", body)
	}
	if _, failed := c.mcp("/mcp", "ping", nil); failed != "" {
		t.Errorf("ping = %s", failed)
	}
	if _, failed := c.mcp("/mcp", "nope", nil); failed == "" {
		t.Error("an unknown method worked")
	}
	c.do("POST", "/mcp", `[`, http.StatusBadRequest)
	c.do("POST", "/mcp", `{"id":1}`, http.StatusBadRequest)

	if _, failed := c.call("/mcp", "send_message", map[string]any{"phone": "628", "message": "hi"}); !strings.Contains(failed, "no WhatsApp number is linked") {
		t.Errorf("without a number = %q", failed)
	}
	for want, args := range map[string]map[string]any{
		"name is required":                {"color": "blue"},
		"name must be a string":           {"name": 5, "color": "blue"},
		"color must be one of":            {"name": "x", "color": "red"},
		`has no argument "colour"`:        {"name": "x", "color": "blue", "colour": "blue"},
		"a label name needs 1 to 30 char": {"name": " ", "color": "blue"}, // from the API itself
	} {
		if _, failed := c.call("/mcp", "create_label", args); !strings.Contains(failed, want) {
			t.Errorf("%v = %q; want %q", args, failed, want)
		}
	}
	text, failed := c.call("/mcp", "create_label", map[string]any{"name": "Paid", "color": "green"})
	var label whatsapp.Label
	if err := json.Unmarshal([]byte(text), &label); err != nil || failed != "" || label.ID == "" {
		t.Fatalf("label = %q, %s", text, failed)
	}
	if text, _ = c.call("/mcp", "update_label", map[string]any{"label_id": label.ID, "name": "Done", "color": "blue"}); !strings.Contains(text, "Done") {
		t.Errorf("changed label = %s", text)
	}
	for _, id := range []string{"../devices", "..", "a/b?c"} { // can't reach another route
		if _, failed := c.call("/mcp", "delete_label", map[string]any{"label_id": id}); failed == "" {
			t.Errorf("deleting label %q worked", id)
		}
	}
	if text, _ = c.call("/mcp", "list_devices", nil); text != "[]" {
		t.Errorf("devices = %s", text)
	}
}

func TestMCPAccess(t *testing.T) {
	c, _ := newClient(t, "global")
	key, err := c.server.mgr.CreateDeviceKey(t.Context(), "628111", "AI")
	if err != nil {
		t.Fatal(err)
	}

	c.header.Set("X-API-Key", "global")
	all := c.toolNames("/mcp")
	reading := c.toolNames("/mcp?readonly=true")
	if len(all) != len(mcpTools) || slices.Contains(reading, "send_message") || !slices.Contains(reading, "read_chat") {
		t.Errorf("%d tools, read-only %v", len(all), reading)
	}
	if _, failed := c.call("/mcp?readonly", "create_label", map[string]any{"name": "x", "color": "blue"}); !strings.Contains(failed, "Unknown tool") {
		t.Errorf("a write in read-only mode = %q", failed)
	}

	if got := c.toolNames("/mcp?only=numbers,later&readonly=1"); !slices.Equal(got, []string{"list_devices", "list_scheduled", "list_repeating", "list_queue"}) {
		t.Errorf("some groups = %v", got)
	}
	c.do("POST", "/mcp?only=nope", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, http.StatusBadRequest)

	c.header.Set("X-API-Key", key)
	own := c.toolNames("/mcp")
	if slices.Contains(own, "create_label") || slices.Contains(own, "update_ai_settings") || !slices.Contains(own, "send_message") {
		t.Errorf("tools of a device key = %v", own)
	}
	if _, failed := c.call("/mcp", "send_message", map[string]any{"device_id": "628222", "phone": "628", "message": "hi"}); failed != "forbidden" {
		t.Errorf("another number = %q", failed)
	}
	if _, failed := c.call("/mcp", "send_message", map[string]any{"phone": "628", "message": "hi"}); !strings.Contains(failed, `"628111" not found`) {
		t.Errorf("own number = %q", failed)
	}

	// Another site without a key.
	c.header = http.Header{}
	c.header.Set("Origin", "https://evil.example")
	c.do("POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, http.StatusForbidden)
}

func TestMCPModern(t *testing.T) {
	c, _ := newClient(t, "global")
	send := func(method, name, bodyVersion string, headers ...string) (int, map[string]any) {
		t.Helper()
		params := map[string]any{"name": name, "_meta": map[string]any{
			"io.modelcontextprotocol/protocolVersion": bodyVersion, "io.modelcontextprotocol/clientCapabilities": map[string]any{},
		}}
		body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
		r := httptest.NewRequest("POST", "/mcp", strings.NewReader(string(body)))
		r.Header.Set("X-API-Key", "global")
		for i, name := range []string{"MCP-Protocol-Version", "Mcp-Method", "Mcp-Name"} {
			if i < len(headers) {
				r.Header.Set(name, headers[i])
			}
		}
		w := httptest.NewRecorder()
		c.server.mux.ServeHTTP(w, r)
		var answer map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil {
			t.Fatal(err)
		}
		return w.Code, answer
	}
	const v = mcpModernVersion
	for _, tt := range []struct {
		method, name, version string
		headers               []string
		status                int
		code                  float64
	}{
		{"server/discover", "", v, []string{v, "server/discover"}, 200, 0},
		{"tools/list", "", v, []string{v, "tools/list"}, 200, 0},
		{"tools/call", "list_devices", v, []string{v, "tools/call", "list_devices"}, 200, 0},
		{"tools/call", "list_devices", v, []string{v, "tools/call", "=?base64?bGlzdF9kZXZpY2Vz?="}, 200, 0},
		{"tools/call", "list_devices", v, []string{v, "tools/call", "list_labels"}, 400, mcpHeaderMismatch},
		{"tools/list", "", v, []string{v}, 400, mcpHeaderMismatch},
		{"tools/list", "", v, nil, 400, mcpHeaderMismatch},
		{"tools/list", "", "2099-01-01", []string{"2099-01-01", "tools/list"}, 400, mcpUnsupportedVersion},
		{"ping", "", v, []string{v, "ping"}, 404, mcpMethodNotFound},
	} {
		status, answer := send(tt.method, tt.name, tt.version, tt.headers...)
		failed, _ := answer["error"].(map[string]any)
		result, _ := answer["result"].(map[string]any)
		code, _ := failed["code"].(float64)
		if status != tt.status || code != tt.code || (code == 0) != (result["resultType"] == "complete") {
			t.Errorf("%s %v = %d %v", tt.method, tt.headers, status, answer)
		}
	}
}

// Every tool has to match a route and only send fields that the API documents.
func TestMCPToolsMatchAPI(t *testing.T) {
	c, _ := newClient(t, "global")
	c.header.Set("X-API-Key", "global")
	var spec struct {
		Paths map[string]map[string]struct {
			Parameters []struct{ Name, In string }
			Body       struct {
				Content map[string]struct{ Example map[string]any }
			} `json:"requestBody"`
		}
	}
	if err := json.Unmarshal([]byte(c.do("GET", "/openapi.json", "", http.StatusOK)), &spec); err != nil {
		t.Fatal(err)
	}
	// These work, but aren't in the example of the route.
	undocumented := []string{"delete_message sender", "update_ai_settings enabled", "update_ai_settings reply_delay", "post_status only", "post_status except"}

	var got *http.Request
	var body map[string]any
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, body = r, map[string]any{}
		data, _ := io.ReadAll(r.Body)
		json.Unmarshal(data, &body)
		w.Write([]byte(`{}`))
	})
	seen := map[string]bool{}
	check := func(tool *mcpTool, args map[string]any) {
		t.Helper()
		if _, err := c.server.h.mcpCall(api, mcpCaller{r: httptest.NewRequest("POST", "/mcp", nil), full: true}, tool, args); err != nil {
			t.Errorf("%s: %v", tool.Name, err)
			return
		}
		_, pattern := c.server.mux.Handler(got)
		method, path, _ := strings.Cut(pattern, " ")
		operation, ok := spec.Paths[path][strings.ToLower(method)]
		if !ok {
			t.Errorf("%s: %s %s has no route in the spec (%q)", tool.Name, got.Method, got.URL, pattern)
			return
		}
		for name := range body {
			if _, ok := operation.Body.Content["application/json"].Example[name]; !ok && !slices.Contains(undocumented, tool.Name+" "+name) {
				t.Errorf("%s sends %q, which %s doesn't document", tool.Name, name, pattern)
			}
		}
		for name := range got.URL.Query() {
			if !slices.ContainsFunc(operation.Parameters, func(p struct{ Name, In string }) bool { return p.Name == name && p.In == "query" }) {
				t.Errorf("%s sends the query %q, which %s doesn't document", tool.Name, name, pattern)
			}
		}
	}
	for _, tool := range mcpTools {
		if seen[tool.Name] || tool.Description == "" || len(tool.Name) > 64 {
			t.Errorf("tool %q is not described or not unique", tool.Name)
		}
		seen[tool.Name] = true
		all := func() map[string]any {
			args := map[string]any{}
			for _, p := range tool.params {
				switch p.kind {
				case "string":
					args[p.name] = "628111@g.us"
					if len(p.enum) > 0 {
						args[p.name] = p.enum[0]
					}
				case "boolean":
					args[p.name] = true
				case "strings":
					args[p.name] = []any{"1"}
				default:
					args[p.name] = float64(5)
				}
			}
			return args
		}
		check(tool, all())
		switch tool.Name {
		case "send_media":
			for _, as := range []string{"document", "voice_note", "sticker"} {
				args := all()
				args["send_as"] = as
				check(tool, args)
			}
		case "post_status":
			check(tool, map[string]any{"device_id": "1", "text": "hi"})
		case "get_group_info": // the argument's name in 1.1.0
			check(tool, map[string]any{"device_id": "1", "jid": "2@g.us"})
			if got.URL.Query().Get("jid") != "2@g.us" {
				t.Errorf("old argument = %s", got.URL)
			}
		case "reset_group_invite_link":
			if got.URL.Query().Get("reset") != "true" {
				t.Errorf("reset = %s", got.URL)
			}
		}
	}
	for _, name := range []string{"list_devices", "send_message", "send_media", "check_phones", "get_group_info", "create_group", "send_location"} {
		if !seen[name] {
			t.Errorf("%s from 1.1.0 is gone", name)
		}
	}
}

func TestMCPShapes(t *testing.T) {
	answer := func(name, contentType, body string, args map[string]any) string {
		t.Helper()
		tool := mcpTools[slices.IndexFunc(mcpTools, func(t *mcpTool) bool { return t.Name == name })]
		a := &mcpAnswer{header: http.Header{"Content-Type": {contentType}}, status: 200}
		a.body.WriteString(body)
		content, err := a.content(tool, args)
		if err != nil {
			t.Fatal(err)
		}
		out, _ := json.Marshal(content)
		return string(out)
	}
	chats := `{"chats":[{"chat":"1@s.whatsapp.net","name":"Budi","pinned":true,"archived":false,"unread":2,"labels":[{"name":"Paid"}],"last_message":{"text":"Harga?"}},{"chat":"2@s.whatsapp.net","name":"Sari","pinned":false,"archived":true,"unread":0,"labels":[],"last_message":{"text":"<ok>"}}]}`
	for _, tt := range []struct {
		args map[string]any
		want []string
		not  string
	}{
		{nil, []string{"Budi", "Sari", `total\":2`}, "none"},
		{map[string]any{"limit": 1.0}, []string{"Budi", `total\":2`}, "Sari"},
		{map[string]any{"unread_only": true}, []string{"Budi"}, "Sari"},
		{map[string]any{"label": "paid"}, []string{"Budi"}, "Sari"},
		{map[string]any{"pinned": true}, []string{"Budi"}, "Sari"},
		{map[string]any{"archived": false}, []string{"Budi"}, "Sari"},
		{map[string]any{"search": "HARGA"}, []string{"Budi"}, "Sari"},
	} {
		got := answer("list_chats", "application/json", chats, tt.args)
		for _, want := range tt.want {
			if !strings.Contains(got, want) || strings.Contains(got, tt.not) {
				t.Errorf("list_chats %v = %s", tt.args, got)
			}
		}
	}
	contacts := `{"contacts":[{"phone":"62811","name":"Budi","labels":[{"name":"Paid"}]},{"phone":"62822","name":"Sari","labels":[]}]}`
	for _, args := range []map[string]any{{"search": "bud"}, {"search": "811"}, {"label": "paid"}, {"limit": 1.0}} {
		if got := answer("list_contacts", "application/json", contacts, args); !strings.Contains(got, "Budi") || strings.Contains(got, "Sari") {
			t.Errorf("list_contacts %v = %s", args, got)
		}
	}
	if got := answer("list_groups", "application/json", `{"groups":[{"JID":"1@g.us","Name":"Shop","Participants":[{},{}]},{"JID":"2@g.us","Name":"Family"}]}`, map[string]any{"search": "shop"}); !strings.Contains(got, `members\":2`) || strings.Contains(got, "Family") {
		t.Errorf("list_groups = %s", got)
	}
	id := map[string]any{"message_id": "M1"}
	for mime, want := range map[string]string{"image/jpeg": `"type":"image"`, "audio/ogg; codecs=opus": `"type":"audio"`, "application/pdf": `"blob"`, "text/plain": `"text":"data"`} {
		if got := answer("get_media", mime, "data", id); !strings.Contains(got, want) {
			t.Errorf("%s = %s", mime, got)
		}
	}
	if got := answer("get_media", "video/mp4", strings.Repeat("x", mcpMaxFile+1), id); !strings.Contains(got, "too large") {
		t.Errorf("large file = %.200s", got)
	}
}
