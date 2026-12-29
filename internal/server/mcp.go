package server

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/matramdans/relix/internal/whatsapp"
)

const mcpProtocolVersion = "2024-11-05"

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id,omitempty"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

type mcpContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type mcpCallResult struct {
	Content []mcpContent `json:"content"`
	IsError bool         `json:"isError,omitempty"`
}

type mcpHandler struct {
	mgr *whatsapp.Manager
}

func (h *handler) mcpServe(w http.ResponseWriter, r *http.Request) {
	var req rpcRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32700, Message: "parse error"},
		})
		return
	}

	mcp := &mcpHandler{mgr: h.mgr}
	result, rpcErr := mcp.dispatch(r.Context(), req.Method, req.Params)
	resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	if rpcErr != nil {
		resp.Error = rpcErr
	} else {
		resp.Result = result
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func (m *mcpHandler) dispatch(ctx context.Context, method string, params json.RawMessage) (any, *rpcError) {
	switch method {
	case "initialize":
		return map[string]any{
			"protocolVersion": mcpProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "relix", "version": "2.0.0"},
		}, nil

	case "notifications/initialized":
		return nil, nil

	case "tools/list":
		return map[string]any{"tools": mcpTools()}, nil

	case "tools/call":
		return m.callTool(ctx, params)

	case "resources/list":
		return map[string]any{"resources": []any{}}, nil

	case "prompts/list":
		return map[string]any{"prompts": []any{}}, nil

	default:
		return nil, &rpcError{Code: -32601, Message: "method not found: " + method}
	}
}

func mcpTools() []mcpTool {
	strProp := func(desc string) map[string]any {
		return map[string]any{"type": "string", "description": desc}
	}
	arrProp := func(desc string) map[string]any {
		return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": desc}
	}
	schema := func(required []string, props map[string]any) map[string]any {
		return map[string]any{"type": "object", "required": required, "properties": props}
	}

	return []mcpTool{
		{
			Name:        "list_devices",
			Description: "List all connected WhatsApp devices with their status",
			InputSchema: schema(nil, map[string]any{}),
		},
		{
			Name:        "send_message",
			Description: "Send a WhatsApp text message from a connected device. For groups, use the group JID (e.g. 120363000@g.us) as phone.",
			InputSchema: schema(
				[]string{"device_id", "phone", "message"},
				map[string]any{
					"device_id": strProp("WhatsApp phone number of the sending device (e.g. 628123456789)"),
					"phone":     strProp("Recipient phone number or group JID"),
					"message":   strProp("Message text to send"),
				},
			),
		},
		{
			Name:        "send_media",
			Description: "Send an image, audio, or document via URL",
			InputSchema: schema(
				[]string{"device_id", "phone", "url"},
				map[string]any{
					"device_id": strProp("Sending device ID"),
					"phone":     strProp("Recipient phone or group JID"),
					"url":       strProp("Public URL of the media file"),
					"caption":   strProp("Optional caption"),
				},
			),
		},
		{
			Name:        "check_phones",
			Description: "Check whether phone numbers are registered on WhatsApp",
			InputSchema: schema(
				[]string{"device_id", "phones"},
				map[string]any{
					"device_id": strProp("Device ID to use for checking"),
					"phones":    arrProp("List of phone numbers to check (e.g. [\"628111...\"])"),
				},
			),
		},
		{
			Name:        "get_group_info",
			Description: "Get information about a WhatsApp group",
			InputSchema: schema(
				[]string{"device_id", "jid"},
				map[string]any{
					"device_id": strProp("Device ID"),
					"jid":       strProp("Group JID (e.g. 120363000@g.us)"),
				},
			),
		},
		{
			Name:        "create_group",
			Description: "Create a new WhatsApp group",
			InputSchema: schema(
				[]string{"device_id", "subject", "participants"},
				map[string]any{
					"device_id":    strProp("Device ID"),
					"subject":      strProp("Group name"),
					"participants": arrProp("List of phone numbers to add"),
				},
			),
		},
		{
			Name:        "send_location",
			Description: "Send a location message",
			InputSchema: schema(
				[]string{"device_id", "phone", "latitude", "longitude"},
				map[string]any{
					"device_id": strProp("Device ID"),
					"phone":     strProp("Recipient phone or group JID"),
					"latitude":  map[string]any{"type": "number", "description": "Latitude"},
					"longitude": map[string]any{"type": "number", "description": "Longitude"},
					"name":      strProp("Optional place name"),
					"address":   strProp("Optional address"),
				},
			),
		},
	}
}

func (m *mcpHandler) callTool(ctx context.Context, params json.RawMessage) (*mcpCallResult, *rpcError) {
	var p struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, &rpcError{Code: -32602, Message: "invalid params"}
	}

	args := p.Arguments
	str := func(key string) string {
		v, _ := args[key].(string)
		return v
	}
	strs := func(key string) []string {
		raw, ok := args[key].([]any)
		if !ok {
			return nil
		}
		out := make([]string, 0, len(raw))
		for _, v := range raw {
			if s, ok := v.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	num := func(key string) float64 {
		v, _ := args[key].(float64)
		return v
	}

	ok := func(text string) *mcpCallResult {
		return &mcpCallResult{Content: []mcpContent{{Type: "text", Text: text}}}
	}
	fail := func(text string) *mcpCallResult {
		return &mcpCallResult{Content: []mcpContent{{Type: "text", Text: text}}, IsError: true}
	}
	marshalOK := func(v any) *mcpCallResult {
		b, _ := json.MarshalIndent(v, "", "  ")
		return ok(string(b))
	}

	switch p.Name {
	case "list_devices":
		return marshalOK(m.mgr.Devices()), nil

	case "send_message":
		deviceID, phone, msg := str("device_id"), str("phone"), str("message")
		if deviceID == "" || phone == "" || msg == "" {
			return fail("device_id, phone, and message are required"), nil
		}
		if _, err := m.mgr.SendText(ctx, deviceID, phone, msg, "", ""); err != nil {
			return fail("send error: " + err.Error()), nil
		}
		return ok("Message sent"), nil

	case "send_media":
		deviceID, phone, url := str("device_id"), str("phone"), str("url")
		if deviceID == "" || phone == "" || url == "" {
			return fail("device_id, phone, and url are required"), nil
		}
		if _, err := m.mgr.SendMedia(ctx, deviceID, phone, url, str("caption")); err != nil {
			return fail("send error: " + err.Error()), nil
		}
		return ok("Media sent"), nil

	case "check_phones":
		deviceID, phones := str("device_id"), strs("phones")
		if deviceID == "" || len(phones) == 0 {
			return fail("device_id and phones are required"), nil
		}
		result, err := m.mgr.CheckPhones(ctx, deviceID, phones)
		if err != nil {
			return fail("check error: " + err.Error()), nil
		}
		return marshalOK(result), nil

	case "get_group_info":
		deviceID, jid := str("device_id"), str("jid")
		if deviceID == "" || jid == "" {
			return fail("device_id and jid are required"), nil
		}
		info, err := m.mgr.GetGroupInfo(ctx, deviceID, jid)
		if err != nil {
			return fail("get group info error: " + err.Error()), nil
		}
		return marshalOK(info), nil

	case "create_group":
		deviceID, subject := str("device_id"), str("subject")
		participants := strs("participants")
		if deviceID == "" || subject == "" {
			return fail("device_id and subject are required"), nil
		}
		info, err := m.mgr.CreateGroup(ctx, deviceID, subject, participants)
		if err != nil {
			return fail("create group error: " + err.Error()), nil
		}
		return marshalOK(info), nil

	case "send_location":
		deviceID, phone := str("device_id"), str("phone")
		lat, lng := num("latitude"), num("longitude")
		if deviceID == "" || phone == "" {
			return fail("device_id, phone, latitude, and longitude are required"), nil
		}
		if _, err := m.mgr.SendLocation(ctx, deviceID, phone, lat, lng, str("name"), str("address")); err != nil {
			return fail("send error: " + err.Error()), nil
		}
		return ok("Location sent"), nil

	default:
		return nil, &rpcError{Code: -32601, Message: "unknown tool: " + p.Name}
	}
}
