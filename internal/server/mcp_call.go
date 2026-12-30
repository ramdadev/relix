package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

const mcpMaxFile = 5 << 20 // what AI clients commonly accept

// mcpTool is one tool and the API request behind it.
type mcpTool struct {
	Name        string         `json:"name"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations"`

	group    string
	readOnly bool
	global   bool   // needs the global key, like its route
	route    string // "POST /api/devices/{id}/send"; {id} is the device_id argument
	params   []mcpParam
	fixed    map[string]any // body fields that aren't arguments
	// change adjusts the route and body to the arguments.
	change func(args map[string]any, route string, body map[string]any) (string, error)
	// shape turns the answer into something shorter.
	shape func(args map[string]any, data any) any
}

// mcpParam is one argument of a tool. It goes into the body unless the route has a {field} for it
// or the request is a GET, where it goes into the query.
type mcpParam struct {
	name, kind, description string
	required                bool
	field                   string // the name in the API, when it differs
	alias                   string // an older name that still works
	enum                    []string
	local                   bool // only for change and shape
}

func (p mcpParam) apiName() string {
	if p.field != "" {
		return p.field
	}
	return p.name
}

func (p mcpParam) schema() map[string]any {
	s := map[string]any{"type": p.kind, "description": p.description}
	if p.kind == "strings" {
		s["type"], s["items"] = "array", map[string]any{"type": "string"}
	}
	if len(p.enum) > 0 {
		s["enum"] = p.enum
	}
	return s
}

// check returns an error the AI can correct itself with.
func (p mcpParam) check(value any) error {
	ok := false
	switch p.kind {
	case "string":
		_, ok = value.(string)
	case "boolean":
		_, ok = value.(bool)
	case "number":
		_, ok = value.(float64)
	case "integer":
		n, isNumber := value.(float64)
		ok = isNumber && n == math.Trunc(n) && math.Abs(n) < 1<<53
	case "strings":
		var list []any
		if list, ok = value.([]any); ok {
			ok = !slices.ContainsFunc(list, func(v any) bool { _, isString := v.(string); return !isString })
		}
	}
	if !ok {
		kind := p.kind
		if kind == "strings" {
			kind = "list of strings"
		}
		return fmt.Errorf("%s must be a %s", p.name, kind)
	}
	if s, isString := value.(string); isString && len(p.enum) > 0 && !slices.Contains(p.enum, s) {
		return fmt.Errorf("%s must be one of: %s", p.name, strings.Join(p.enum, ", "))
	}
	return nil
}

func mcpText(text string) map[string]any { return map[string]any{"type": "text", "text": text} }

// mcpDevice finds the number to use when the arguments don't name one.
func (h *handler) mcpDevice(caller mcpCaller) (string, error) {
	if caller.deviceID != "" {
		return caller.deviceID, nil
	}
	var linked []string
	for _, d := range h.mgr.Devices() {
		if d.LoggedIn {
			linked = append(linked, strings.TrimSpace(d.ID+" "+d.Label))
		}
	}
	switch len(linked) {
	case 0:
		return "", errors.New("no WhatsApp number is linked yet; the user can link one in the Relix dashboard")
	case 1:
		id, _, _ := strings.Cut(linked[0], " ")
		return id, nil
	}
	return "", errors.New("device_id is required, because several numbers are linked: " + strings.Join(linked, ", "))
}

// mcpCall runs a tool and returns its content. The API route checks access once more.
func (h *handler) mcpCall(api http.Handler, caller mcpCaller, t *mcpTool, args map[string]any) (any, error) {
	if args == nil {
		args = map[string]any{}
	}
	known := map[string]bool{}
	for _, p := range t.params {
		if value, ok := args[p.alias]; ok && p.alias != "" {
			if _, both := args[p.name]; !both {
				args[p.name] = value
			}
			delete(args, p.alias)
		}
		known[p.name] = true
		if args[p.name] == nil { // some models send null for what they leave out
			delete(args, p.name)
			if p.required {
				return nil, fmt.Errorf("%s is required", p.name)
			}
			continue
		}
		if err := p.check(args[p.name]); err != nil {
			return nil, err
		}
	}
	for name := range args {
		if !known[name] {
			return nil, fmt.Errorf("%s has no argument %q", t.Name, name)
		}
	}
	if known["device_id"] && (args["device_id"] == nil || args["device_id"] == "") {
		id, err := h.mcpDevice(caller)
		if err != nil {
			return nil, err
		}
		args["device_id"] = id
	}

	method, route, _ := strings.Cut(t.route, " ")
	if t.Name == "list_devices" && !caller.full { // a device key only sees its own number
		route = "/api/devices/" + url.PathEscape(caller.deviceID) + "/status"
	}
	query, body := url.Values{}, map[string]any{}
	for name, value := range t.fixed {
		body[name] = value
	}
	for _, p := range t.params {
		value, ok := args[p.name]
		switch slot := "{" + p.apiName() + "}"; {
		case !ok || p.local:
		case strings.Contains(route, slot):
			if value == "" {
				return nil, fmt.Errorf("%s is required", p.name)
			}
			route = strings.Replace(route, slot, url.PathEscape(fmt.Sprint(value)), 1)
		case method == http.MethodGet:
			query.Set(p.apiName(), fmt.Sprint(value))
		default:
			body[p.apiName()] = value
		}
	}
	if t.change != nil {
		var err error
		if route, err = t.change(args, route, body); err != nil {
			return nil, err
		}
	}
	if len(query) > 0 {
		route += "?" + query.Encode()
	}

	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	r, err := http.NewRequestWithContext(caller.r.Context(), method, route, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"X-API-Key", "Authorization", "Cookie", "Origin", "Sec-Fetch-Site"} {
		if values := caller.r.Header.Values(name); len(values) > 0 {
			r.Header[http.CanonicalHeaderKey(name)] = values
		}
	}
	r.Header.Set("Content-Type", "application/json")
	r.Host, r.RemoteAddr = caller.r.Host, caller.r.RemoteAddr

	answer := &mcpAnswer{header: http.Header{}, status: http.StatusOK}
	api.ServeHTTP(answer, r)
	return answer.content(t, args)
}

// mcpAnswer collects what an API route answers.
type mcpAnswer struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (a *mcpAnswer) Header() http.Header         { return a.header }
func (a *mcpAnswer) WriteHeader(status int)      { a.status = status }
func (a *mcpAnswer) Write(p []byte) (int, error) { return a.body.Write(p) }

func (a *mcpAnswer) content(t *mcpTool, args map[string]any) (any, error) {
	if a.status >= 300 {
		var failed struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(a.body.Bytes(), &failed) != nil || failed.Error == "" {
			failed.Error = http.StatusText(a.status)
		}
		return nil, errors.New(failed.Error)
	}
	mime := a.header.Get("Content-Type")
	if t.Name == "get_media" {
		return mcpFile(fmt.Sprint(args["message_id"]), mime, a.body.Bytes()), nil
	}
	if t.shape != nil {
		decoder := json.NewDecoder(&a.body)
		decoder.UseNumber()
		var data any
		if err := decoder.Decode(&data); err != nil {
			return nil, err
		}
		var out bytes.Buffer
		encoder := json.NewEncoder(&out)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(t.shape(args, data)); err != nil {
			return nil, err
		}
		return mcpText(strings.TrimSpace(out.String())), nil
	}
	return mcpText(strings.TrimSpace(a.body.String())), nil
}

func mcpFile(id, mime string, data []byte) any {
	if len(data) > mcpMaxFile {
		return mcpText(fmt.Sprintf("This file (%s, %.1f MB) is too large to show here. It can be opened in the Relix dashboard.", mime, float64(len(data))/(1<<20)))
	}
	encoded := base64.StdEncoding.EncodeToString(data)
	kind, _, _ := strings.Cut(mime, "/")
	switch kind {
	case "image", "audio":
		return map[string]any{"type": kind, "data": encoded, "mimeType": mime}
	case "text":
		return mcpText(string(data))
	}
	return map[string]any{"type": "resource", "resource": map[string]any{
		"uri": "relix://media/" + url.PathEscape(id), "mimeType": mime, "blob": encoded,
	}}
}

func queryOf(name string, value any) string {
	return url.Values{name: {fmt.Sprint(value)}}.Encode()
}
