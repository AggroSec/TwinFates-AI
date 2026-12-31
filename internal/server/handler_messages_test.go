package server

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/AggroSec/dm-ai-backend/internal/ai"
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
		dbMsg(2, "assistant", "Let me roll for that", roll),                  // text alongside a tool call: shown
		dbMsg(3, "tool", "Rolled 1d20: [14], Total: 14", roll),               // raw tool result: hidden
		dbMsg(4, "assistant", "You scale the wall.", "[]"),                   // final reply: shown
		dbMsg(5, "tool", "The lion lunges!", narrate),                        // combat narration: shown
		dbMsg(6, "assistant", "All set! "+game.CreationCompleteSignal, "[]"), // signal stripped
		dbMsg(7, "assistant", game.CreationCompleteSignal, "[]"),             // empty after strip: hidden
		dbMsg(8, "system", "secret prompt", "[]"),                            // never shown
		dbMsg(9, "assistant", "", "[]"),                                      // empty: hidden
		dbMsg(10, "assistant", "  \n", roll),                                 // tool call with no text: hidden
		dbMsg(11, "tool", "{\"id\":\"x\"}", roll),                            // raw tool result: hidden
	}

	want := []historyMessage{
		{Role: "user", Content: "I climb the wall", Sequence: 1},
		{Role: "assistant", Content: "Let me roll for that", Sequence: 2},
		{Role: "assistant", Content: "You scale the wall.", Sequence: 4},
		{Role: "assistant", Content: "The lion lunges!", Sequence: 5, Combat: true},
		{Role: "assistant", Content: "All set!", Sequence: 6},
	}

	if got := visibleMessages(in, false); !reflect.DeepEqual(got, want) {
		t.Errorf("visibleMessages()\n got: %+v\nwant: %+v", got, want)
	}
}

func TestVisibleMessagesEmptyIsNotNull(t *testing.T) {
	got, _ := json.Marshal(visibleMessages(nil, true))
	if string(got) != "[]" {
		t.Errorf("empty history should encode as [], got %s", got)
	}
}

func TestVisibleMessagesCombatLog(t *testing.T) {
	narrate := `[{"id":"1","type":"function","function":{"name":"narrate_combat","arguments":"{}"}}]`
	roll := `[{"id":"2","type":"function","function":{"name":"request_roll","arguments":"{}"}}]`
	withLog := func(m database.Message, log string) database.Message { m.LogText = log; return m }

	in := []database.Message{
		dbMsg(1, "user", "I swing", "[]"),
		dbMsg(2, "assistant", "Rolling to hit.", roll),
		withLog(dbMsg(3, "tool", "Rolled 1d20: [17], Total: 17", roll), "🎲 1d20: [17] = 17"),
		dbMsg(4, "tool", "no log on this one", roll),
		dbMsg(5, "tool", "The blade bites.", narrate),
		withLog(dbMsg(6, "assistant", "not a tool row", "[]"), "ignored"),
	}

	shown := []historyMessage{
		{Role: "user", Content: "I swing", Sequence: 1},
		{Role: "assistant", Content: "Rolling to hit.", Sequence: 2},
		{Role: "log", Content: "🎲 1d20: [17] = 17", Sequence: 3},
		{Role: "assistant", Content: "The blade bites.", Sequence: 5, Combat: true},
		{Role: "assistant", Content: "not a tool row", Sequence: 6},
	}
	if got := visibleMessages(in, true); !reflect.DeepEqual(got, shown) {
		t.Errorf("log on\n got: %+v\nwant: %+v", got, shown)
	}

	hidden := append(append([]historyMessage{}, shown[:2]...), shown[3:]...)
	if got := visibleMessages(in, false); !reflect.DeepEqual(got, hidden) {
		t.Errorf("log off\n got: %+v\nwant: %+v", got, hidden)
	}
}

func TestReplyCollector(t *testing.T) {
	c := replyCollector{showLog: true}
	c.add(ai.StreamText, "You try the door.")
	c.add(ai.StreamLog, "🎲 1d20: [9] = 9")
	c.add(ai.StreamText, "   ")
	c.add(ai.StreamLog, "")
	c.add(ai.StreamText, "It opens.")
	want := []replyPart{
		{Kind: ai.StreamText, Text: "You try the door."},
		{Kind: ai.StreamLog, Text: "🎲 1d20: [9] = 9"},
		{Kind: ai.StreamText, Text: "It opens."},
	}
	if !reflect.DeepEqual(c.parts, want) {
		t.Errorf("parts = %+v, want %+v", c.parts, want)
	}
	if got := c.joined(); got != "You try the door.\n\nIt opens." {
		t.Errorf("joined() should be the DM text only, got %q", got)
	}

	off := replyCollector{showLog: false}
	off.add(ai.StreamLog, "🎲 1d20: [9] = 9")
	off.add(ai.StreamText, "Hi.")
	if want := []replyPart{{Kind: ai.StreamText, Text: "Hi."}}; !reflect.DeepEqual(off.parts, want) {
		t.Errorf("log off: parts = %+v, want %+v", off.parts, want)
	}

	var empty replyCollector
	if empty.joined() != "" || empty.parts != nil {
		t.Errorf("empty collector should give no text and no parts")
	}
}
