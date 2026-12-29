package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeReply struct {
	content      string
	finishReason string
}

// fakeOpenRouter answers each request with the next reply in order and
// records the max_tokens of every request it gets.
func fakeOpenRouter(t *testing.T, replies []fakeReply) (*Client, *[]int) {
	t.Helper()
	var seen []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req ChatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("bad request body: %v", err)
		}
		seen = append(seen, req.MaxTokens)
		if len(seen) > len(replies) {
			t.Fatalf("unexpected extra request #%d", len(seen))
		}
		reply := replies[len(seen)-1]
		json.NewEncoder(w).Encode(ChatResponse{
			Model: "test-model",
			Choices: []Choice{{
				Message:      Message{Role: "assistant", Content: reply.content},
				FinishReason: reply.finishReason,
			}},
		})
	}))
	t.Cleanup(srv.Close)
	return &Client{HTTPClient: srv.Client(), URL: srv.URL, MaxTokens: 1000}, &seen
}

func TestChatReturnsTrimmedContent(t *testing.T) {
	c, seen := fakeOpenRouter(t, []fakeReply{{"  The story.\n", "stop"}})
	got, err := c.Chat(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "The story." {
		t.Errorf("got %q", got)
	}
	if len(*seen) != 1 || (*seen)[0] != 1000 {
		t.Errorf("max_tokens sent = %v, want [1000]", *seen)
	}
}

func TestChatRetriesWithMoreTokensWhenCutOff(t *testing.T) {
	c, seen := fakeOpenRouter(t, []fakeReply{
		{"", "length"},
		{"", "length"},
		{"Finally.", "stop"},
	})
	got, err := c.Chat(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "Finally." {
		t.Errorf("got %q", got)
	}
	want := []int{1000, 2000, 4000}
	if len(*seen) != len(want) {
		t.Fatalf("max_tokens sent = %v, want %v", *seen, want)
	}
	for i := range want {
		if (*seen)[i] != want[i] {
			t.Errorf("max_tokens sent = %v, want %v", *seen, want)
			break
		}
	}
}

func TestChatGivesUpAtTheCeiling(t *testing.T) {
	c, seen := fakeOpenRouter(t, []fakeReply{
		{"", "length"}, {"", "length"}, {"", "length"}, {"", "length"},
	})
	_, err := c.Chat(context.Background(), nil)
	if err == nil {
		t.Fatal("expected an error after hitting the ceiling")
	}
	if got := (*seen)[len(*seen)-1]; got != maxTokenCeiling {
		t.Errorf("last max_tokens = %d, want %d", got, maxTokenCeiling)
	}
}

func TestChatEmptyReplyIsAnError(t *testing.T) {
	c, _ := fakeOpenRouter(t, []fakeReply{{" \n ", "stop"}})
	_, err := c.Chat(context.Background(), nil)
	if err == nil || !strings.Contains(err.Error(), "no content") {
		t.Fatalf("expected a no-content error, got %v", err)
	}
}
