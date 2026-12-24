package server

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/AggroSec/dm-ai-backend/internal/database"
	"github.com/AggroSec/dm-ai-backend/internal/game"
)

func dbMsg(seq int32, role, content, toolCalls string) database.Message {
	return database.Message{Sequence: seq, Role: role, Content: content, ToolCalls: json.RawMessage(toolCalls)}
}

func TestVisibleMessages(t *testing.T) {
	narrate := `[{"id":"1","type":"function","function":{"name":"narrate_combat","arguments":"{}"}}]`
	roll := `[{"id":"2","type":"function","function":{"name":"request_roll","arguments":"{}"}}]`

	in := []database.Message{
		dbMsg(1, "user", "I climb the wall", "[]"),
		dbMsg(2, "assistant", "Let me roll for that", roll),                  // tool-call turn: hidden
		dbMsg(3, "tool", "Rolled 1d20: [14], Total: 14", roll),               // raw tool result: hidden
		dbMsg(4, "assistant", "You scale the wall.", "[]"),                   // final reply: shown
		dbMsg(5, "tool", "The lion lunges!", narrate),                        // combat narration: shown
		dbMsg(6, "assistant", "All set! "+game.CreationCompleteSignal, "[]"), // signal stripped
		dbMsg(7, "assistant", game.CreationCompleteSignal, "[]"),             // empty after strip: hidden
		dbMsg(8, "system", "secret prompt", "[]"),                            // never shown
		dbMsg(9, "assistant", "", "[]"),                                      // empty: hidden
	}

	want := []historyMessage{
		{Role: "user", Content: "I climb the wall", Sequence: 1},
		{Role: "assistant", Content: "You scale the wall.", Sequence: 4},
		{Role: "assistant", Content: "The lion lunges!", Sequence: 5, Combat: true},
		{Role: "assistant", Content: "All set!", Sequence: 6},
	}

	if got := visibleMessages(in); !reflect.DeepEqual(got, want) {
		t.Errorf("visibleMessages()\n got: %+v\nwant: %+v", got, want)
	}
}

func TestVisibleMessagesEmptyIsNotNull(t *testing.T) {
	got, _ := json.Marshal(visibleMessages(nil))
	if string(got) != "[]" {
		t.Errorf("empty history should encode as [], got %s", got)
	}
}
