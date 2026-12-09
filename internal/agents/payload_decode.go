package agents

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// UnmarshalJSON reads a hook payload field by field and tolerates unexpected types: an
// agent update that changes one field's shape must not cost the whole banner.
func (p *Payload) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	p.SessionID = text(raw["session_id"])
	p.Imported = (text(raw["cursor_version"]) != "" && text(raw["conversation_id"]) != "") ||
		(text(raw["hookEventName"]) != "" && text(raw["sessionId"]) != "")
	p.TranscriptPath = text(raw["transcript_path"])
	p.Cwd = text(raw["cwd"])
	p.HookEventName = text(raw["hook_event_name"])
	p.StopHookActive = flag(raw["stop_hook_active"])
	p.LastAssistantMessage = text(raw["last_assistant_message"])
	p.BackgroundTasks = tasks(raw["background_tasks"])
	p.ToolName = text(raw["tool_name"])
	p.ToolInput = raw["tool_input"]
	p.AgentID = text(raw["agent_id"])
	if json.Unmarshal(raw["permission_suggestions"], &p.PermissionSuggestion) != nil {
		p.PermissionSuggestion = nil
	}
	return nil
}

// text reads a string, or a number as its digits; anything else is "".
func text(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var n json.Number
	if json.Unmarshal(raw, &n) == nil {
		return n.String()
	}
	return ""
}

// flag reads true, "true" or a non-zero number as true.
func flag(raw json.RawMessage) bool {
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		return b
	}
	switch s := strings.ToLower(strings.TrimSpace(text(raw))); s {
	case "true", "yes":
		return true
	default:
		n, err := strconv.ParseFloat(s, 64)
		return err == nil && n != 0 && !math.IsNaN(n)
	}
}

// present reads a value as a marker: a non-empty string, true, a non-zero number, or a
// non-empty object or list.
func present(raw json.RawMessage) string {
	var n json.Number
	if json.Unmarshal(raw, &n) == nil {
		if f, err := n.Float64(); err == nil && f == 0 {
			return ""
		}
	}
	if s := text(raw); s != "" {
		return s
	}
	if flag(raw) {
		return "true"
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed != "" && trimmed != "{}" && trimmed != "[]" && trimmed != "null" && trimmed != "false" {
		return "set"
	}
	return ""
}

// tasks reads background_tasks as a list, or as an object of tasks keyed by id.
func tasks(raw json.RawMessage) []BackgroundTask {
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		var byID map[string]json.RawMessage
		if json.Unmarshal(raw, &byID) != nil {
			return nil
		}
		for _, v := range byID {
			items = append(items, v)
		}
	}
	var out []BackgroundTask
	for _, item := range items {
		var f map[string]json.RawMessage
		if json.Unmarshal(item, &f) != nil {
			continue
		}
		out = append(out, BackgroundTask{
			Type: text(f["type"]), Status: text(f["status"]), Command: text(f["command"]),
			Description: text(f["description"]), Server: present(f["server"]),
		})
	}
	return out
}
