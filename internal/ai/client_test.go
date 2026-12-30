package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/AggroSec/dm-ai-backend/internal/config"
	"github.com/google/uuid"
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

func TestIsTransient(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"rate limited", &StatusError{Code: 429}, true},
		{"bad gateway", &StatusError{Code: 502}, true},
		{"bad request", &StatusError{Code: 400}, false},
		{"unauthorized", &StatusError{Code: 401}, false},
		{"connection reset", &net.OpError{Op: "read", Net: "tcp", Err: os.NewSyscallError("read", syscall.ECONNRESET)}, true},
		{"cut-off body", fmt.Errorf("decode: %w", io.ErrUnexpectedEOF), true},
		{"dial failure", &url.Error{Op: "Post", URL: "x", Err: &net.OpError{Op: "dial", Err: errors.New("refused")}}, true},
		{"canceled", &url.Error{Op: "Post", URL: "x", Err: context.Canceled}, false},
		{"deadline", context.DeadlineExceeded, false},
		{"empty reply", errors.New("model x returned no content"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isTransient(tt.err); got != tt.want {
				t.Errorf("isTransient(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

func TestChatReturnsStatusError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "slow down", http.StatusTooManyRequests)
	}))
	defer srv.Close()
	c := &Client{HTTPClient: srv.Client(), URL: srv.URL, MaxTokens: 1000}
	_, err := c.Chat(context.Background(), nil)
	var se *StatusError
	if !errors.As(err, &se) || se.Code != http.StatusTooManyRequests {
		t.Fatalf("expected a 429 StatusError, got %v", err)
	}
	if !isTransient(err) {
		t.Error("a 429 from Chat should count as transient")
	}
}

// A turn that runs past its deadline must stop, not hang, so the server can
// release the campaign's turn lock and tell the player.
func TestChatWithToolsStopsAtDeadline(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select { // a model that never answers in time
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() { close(release); srv.Close() })
	c := &Client{HTTPClient: srv.Client(), URL: srv.URL, MaxTokens: 1000}

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, _, _, err := c.ChatWithTools(ctx, "m", "m", nil, nil, NewDispatcher(nil, &config.Config{}, uuid.New()), nil, nil)
	if err == nil {
		t.Fatal("expected an error once the deadline passed")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v, want one wrapping context.DeadlineExceeded", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("took %v to stop after a 100ms deadline", took)
	}
}
