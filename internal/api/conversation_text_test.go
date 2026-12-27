package api

import (
	"testing"

	"github.com/OpenSlash/tandemesh/internal/domain"
)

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

func TestBlankPiecesOfAReplyAreKept(t *testing.T) {
	s, db, _, _ := attentionServer(t)
	ctx := t.Context()
	if err := db.CreateConversation(ctx, &domain.Conversation{ID: "a", WorkspaceID: "w", HostID: "a", Status: "active", Transport: "acp"}); err != nil {
		t.Fatal(err)
	}
	s.live.register(&liveHost{id: "a", conversationID: "a"})
	s.live.bindConversation("a", "a")
	for _, frame := range []string{
		`{"type":"text","payload":{"data":"one"}}`,
		`{"type":"text","payload":{"data":" "}}`,
		`{"type":"text","payload":{"data":"two"}}`,
		`{"type":"text","payload":{"data":"\n\n"}}`,
		`{"type":"text","payload":{"data":""}}`,
		`{"type":"text","payload":{"data":"{\"type\":\"assistant\",\"message\":{\"content\":\" \"}}"}}`,
		`{"type":"text","payload":{"data":"three"}}`,
	} {
		s.persistLiveFrame("a", []byte(frame))
	}
	messages, err := db.ListConversationMessages(ctx, "a", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].Text != "one two\n\nthree" {
		t.Fatalf("%d messages, first %q", len(messages), messages[0].Text)
	}
}

func TestPromptTypedInTheTerminalIsKeptOnce(t *testing.T) {
	s, db, _, _ := attentionServer(t)
	ctx := t.Context()
	if err := db.CreateConversation(ctx, &domain.Conversation{ID: "a", WorkspaceID: "w", HostID: "a", Status: "active", Transport: "native"}); err != nil {
		t.Fatal(err)
	}
	s.live.register(&liveHost{id: "a", conversationID: "a"})
	s.live.bindConversation("a", "a")
	for _, frame := range []string{
		`{"type":"input","payload":{"data":"from phone"}}`,
		`{"type":"turn-start","payload":{"turn_id":"1"}}`,
		`{"type":"text","payload":{"data":"{\"type\":\"user\",\"source_id\":\"x\",\"message\":{\"content\":\"from phone\"}}"}}`,
		`{"type":"turn-end","payload":{}}`,
		`{"type":"turn-start","payload":{"turn_id":"2"}}`,
		`{"type":"text","payload":{"data":"{\"type\":\"user\",\"source_id\":\"y\",\"message\":{\"content\":\"from terminal\"}}"}}`,
		`{"type":"text","payload":{"data":"{\"type\":\"user\",\"message\":{\"content\":\"a note of Claude's\"}}"}}`,
		`{"type":"text","payload":{"data":"the reply"}}`,
	} {
		s.persistLiveFrame("a", []byte(frame))
	}
	messages, err := db.ListConversationMessages(ctx, "a", 10)
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, message := range messages {
		if message.Role == "user" {
			said = append(said, message.Text)
		}
	}
	if len(said) != 2 || said[0] != "from phone" || said[1] != "from terminal" {
		t.Fatalf("prompts = %q", said)
	}
}
