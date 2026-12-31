package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AggroSec/dm-ai-backend/internal/database"
	"github.com/google/uuid"
)

func TestAppendSummary(t *testing.T) {
	tests := []struct {
		name    string
		current string
		chapter string
		want    string
		wantErr bool
	}{
		{name: "empty chapter", current: "Old.", chapter: "", wantErr: true},
		{name: "whitespace chapter", current: "Old.", chapter: " \n\n\t", wantErr: true},
		{name: "first pass has no leading blank line", current: "", chapter: "It began.", want: "It began."},
		{name: "blank existing summary counts as empty", current: "\n\n", chapter: "It began.", want: "It began."},
		{name: "appends after existing", current: "Old.", chapter: "  New.\n\nMore.  ", want: "Old.\n\nNew.\n\nMore."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := appendSummary(tt.current, tt.chapter)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTryStartSummaryIsPerCampaign(t *testing.T) {
	a, b := uuid.New(), uuid.New()

	doneA, ok := tryStartSummary(a)
	if !ok {
		t.Fatal("first start for campaign A was refused")
	}
	if _, ok := tryStartSummary(a); ok {
		t.Fatal("second start for campaign A should be refused while the first runs")
	}
	doneB, ok := tryStartSummary(b)
	if !ok {
		t.Fatal("campaign B was blocked by campaign A's summary")
	}
	doneB()

	doneA()
	doneA2, ok := tryStartSummary(a)
	if !ok {
		t.Fatal("campaign A couldn't start again after its first pass finished")
	}
	doneA2()
}

func TestSummarizeMessagesWrapsTheTranscript(t *testing.T) {
	var sent ChatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&sent)
		json.NewEncoder(w).Encode(ChatResponse{Choices: []Choice{{
			Message:      Message{Role: "assistant", Content: "A chapter."},
			FinishReason: "stop",
		}}})
	}))
	defer srv.Close()
	c := &Client{HTTPClient: srv.Client(), URL: srv.URL, MaxTokens: 1000}

	got, err := c.SummarizeMessages(context.Background(), "", []Message{
		{Role: "user", Content: "I swing my axe."},
		{Role: "assistant", Content: ""},
		{Role: "tool", Content: `{"hp": 3}`},
		{Role: "assistant", Content: "The goblin falls."},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "A chapter." {
		t.Errorf("got %q", got)
	}
	events := sent.Messages[len(sent.Messages)-1].Content
	for _, want := range []string{"<events>\nPlayer: I swing my axe.\nDM: The goblin falls.\n</events>", "Do NOT continue the story"} {
		if !strings.Contains(events, want) {
			t.Errorf("events message missing %q:\n%s", want, events)
		}
	}
	if strings.Contains(events, `"hp"`) {
		t.Error("tool output leaked into the summary input")
	}
	if !strings.HasSuffix(events, "only summarize what already happened.") {
		t.Error("the instruction should come after the transcript")
	}
}

// The summary cut lands just before a player message, so the folded part ends
// on a whole turn: playtest 8's summary stopped mid-fight, between a damage
// roll and the killing blow.
func TestFoldCut(t *testing.T) {
	msgs := func(roles string) []database.Message {
		out := make([]database.Message, len(roles))
		for i, r := range roles {
			out[i].Role = map[rune]string{'u': "user", 'a': "assistant", 't': "tool"}[r]
		}
		return out
	}
	turn := "uatatata" // a player message, then tool calls and results
	tests := []struct {
		name  string
		roles string
		want  int
	}{
		{name: "too few to fold", roles: strings.Repeat("ua", trailingWindow/2), want: 0},
		{name: "plain turns cut at a player message", roles: strings.Repeat("ua", 20), want: 40 - trailingWindow - 1},
		{name: "long turns are never split", roles: strings.Repeat(turn, 6), want: 32},
		{name: "no player message before the window", roles: "a" + strings.Repeat("t", 30), want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := msgs(tt.roles)
			got := foldCut(m)
			if got != tt.want {
				t.Fatalf("foldCut = %d, want %d", got, tt.want)
			}
			if got > 0 && m[got].Role != "user" {
				t.Fatalf("the kept part starts with %q, want a player message", m[got].Role)
			}
		})
	}
}
