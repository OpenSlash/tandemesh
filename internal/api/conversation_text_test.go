package api

import "testing"

func TestDecodeConversationText(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"plain text", "hello", "hello"},
		{"json reply without a type", `{"a":1}`, `{"a":1}`},
		{"assistant message", `{"type":"assistant","message":{"content":[{"type":"text","text":"OK"}]}}`, "OK"},
		{"text delta", `{"type":"content_block_delta","delta":{"text":"O"}}`, "O"},
		{"user echo", `{"type":"user","message":{"content":"hi"}}`, ""},
		{"system with content", `{"type":"system","content":"compacted"}`, "compacted"},
		{"system init", `{"type":"system","subtype":"init","cwd":"/tmp","tools":["Bash"]}`, ""},
		{"hook started", `{"type":"system","subtype":"hook_started","hook_name":"SessionStart:startup"}`, ""},
		{"rate limit", `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed"}}`, ""},
		{"result", `{"type":"result","subtype":"success","result":"OK"}`, ""},
		{"reasoning delta", `{"type":"reasoning","delta":{"text":"thinking"}}`, "thinking"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := decodeConversationText(tt.raw); got != tt.want {
				t.Fatalf("decodeConversationText(%s) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}
