package ai

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/AggroSec/dm-ai-backend/internal/database"
)

func toolCallsJSON(t *testing.T, ids ...string) json.RawMessage {
	t.Helper()
	calls := []ToolCall{}
	for _, id := range ids {
		calls = append(calls, ToolCall{ID: id, Type: "function", Function: ToolFunction{Name: "apply_damage"}})
	}
	raw, err := json.Marshal(calls)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestDanglingToolCalls(t *testing.T) {
	user := database.Message{Role: "user", Content: "I attack", ToolCalls: json.RawMessage("[]")}
	reply := database.Message{Role: "assistant", Content: "The goblin falls.", ToolCalls: json.RawMessage("[]")}
	toolTurn := func(ids ...string) database.Message {
		return database.Message{Role: "assistant", ToolCalls: toolCallsJSON(t, ids...)}
	}
	result := func(id string) database.Message {
		return database.Message{Role: "tool", ToolCallID: id, Content: "ok", ToolCalls: toolCallsJSON(t, id)}
	}

	tests := []struct {
		name string
		msgs []database.Message
		want []string
	}{
		{"empty history", nil, nil},
		{"finished turn", []database.Message{user, toolTurn("a"), result("a"), reply}, nil},
		{"every call answered, reply not written yet", []database.Message{user, toolTurn("a", "b"), result("a"), result("b")}, nil},
		{"stopped before any tool ran", []database.Message{user, toolTurn("a", "b")}, []string{"a", "b"}},
		{"stopped partway through the tools", []database.Message{user, toolTurn("a", "b", "c"), result("a")}, []string{"b", "c"}},
		{"only the newest tool turn counts", []database.Message{toolTurn("old"), result("old"), toolTurn("new")}, []string{"new"}},
		{"player spoke after a final reply", []database.Message{toolTurn("a"), result("a"), reply, user}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := danglingToolCalls(tt.msgs)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			var ids []string
			for _, c := range got {
				ids = append(ids, c.ID)
			}
			if len(ids) != len(tt.want) {
				t.Fatalf("got %v, want %v", ids, tt.want)
			}
			for i := range ids {
				if ids[i] != tt.want[i] {
					t.Fatalf("got %v, want %v", ids, tt.want)
				}
			}
		})
	}
}

// Appending results after the player's next message would leave them out of
// order, which the model rejects just like a missing result.
func TestDanglingToolCallsWontRepairOutOfOrder(t *testing.T) {
	user := database.Message{Role: "user", Content: "again", ToolCalls: json.RawMessage("[]")}
	msgs := []database.Message{{Role: "assistant", ToolCalls: toolCallsJSON(t, "a")}, user}
	if _, err := danglingToolCalls(msgs); !errors.Is(err, errCannotRepair) {
		t.Fatalf("err = %v, want errCannotRepair", err)
	}
}

func TestDanglingToolCallsRejectsUnreadableToolCalls(t *testing.T) {
	msgs := []database.Message{{Role: "assistant", ToolCalls: json.RawMessage("{not json")}}
	if _, err := danglingToolCalls(msgs); err == nil {
		t.Fatal("expected an error for unreadable tool calls")
	}
}
