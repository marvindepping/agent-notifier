package agents

import "testing"

func TestParseToleratesOddTypes(t *testing.T) {
	p, err := Parse([]byte(`{
		"session_id": 12345678, "cwd": "/w", "stop_hook_active": "true",
		"last_assistant_message": "done",
		"background_tasks": {"a": {"type": "monitor", "status": "running", "server": {"name": "github"}},
		                     "b": {"type": "shell", "status": "running", "command": "go test", "server": false}},
		"permission_suggestions": "unexpected",
		"agent_id": null
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if p.SessionID != "12345678" || !p.StopHookActive || p.LastAssistantMessage != "done" || p.AgentID != "" {
		t.Fatalf("fields: %+v", p)
	}
	if len(p.BackgroundTasks) != 2 || p.PermissionSuggestion != nil {
		t.Fatalf("tasks/suggestions: %+v", p)
	}
	servers := map[string]string{}
	for _, task := range p.BackgroundTasks {
		servers[task.Type] = task.Server
	}
	if servers["monitor"] == "" || servers["shell"] != "" {
		t.Fatalf("server markers: %v", servers)
	}
}

func TestParseRejectsNonObjects(t *testing.T) {
	if _, err := Parse([]byte(`[1,2]`)); err == nil {
		t.Fatal("a list is not a payload")
	}
}
