package server

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestTurnContextOutlivesTheRequest(t *testing.T) {
	old := turnTimeout
	turnTimeout = 50 * time.Millisecond
	t.Cleanup(func() { turnTimeout = old })

	reqCtx, cancelReq := context.WithCancel(context.WithValue(context.Background(), "userID", "u1"))
	r := httptest.NewRequest("POST", "/ai/action", nil).WithContext(reqCtx)
	ctx, cancel := turnContext(r)
	defer cancel()

	cancelReq() // the phone drops the connection
	if err := ctx.Err(); err != nil {
		t.Fatalf("turn context ended with the request: %v", err)
	}
	if ctx.Value("userID") != "u1" {
		t.Error("turn context lost the request's values")
	}
	if isTurnTimeout(ctx) {
		t.Error("reported a timeout before the deadline")
	}

	<-ctx.Done()
	if !isTurnTimeout(ctx) {
		t.Errorf("after the deadline isTurnTimeout = false (err %v)", ctx.Err())
	}
}

func TestTurnLockIsPerCampaign(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	ta, ok := startTurn(a)
	if !ok {
		t.Fatal("first turn on a campaign should start")
	}
	if _, ok := startTurn(a); ok {
		t.Fatal("a second turn on the same campaign should be refused")
	}
	tb, ok := startTurn(b)
	if !ok {
		t.Fatal("another campaign's turn should not be blocked")
	}
	if st := currentTurnStatus(a); !st.InProgress {
		t.Error("status should show the turn in progress")
	}
	tb.succeeded()
	releaseTurn(tb)
	releaseTurn(ta) // failed: never marked succeeded

	if _, ok := startTurn(a); !ok {
		t.Fatal("the lock should be released after a failed turn")
	}
}

func TestFailedTurnIsReportedUntilTheNextTurn(t *testing.T) {
	id := uuid.New()

	tr, _ := startTurn(id)
	tr.failed(turnTimeoutMessage)
	releaseTurn(tr)
	if st := currentTurnStatus(id); st.InProgress || st.LastError != turnTimeoutMessage {
		t.Fatalf("after a timeout status = %+v, want idle with the timeout message", st)
	}

	// a failure with no specific reason still gets a message
	tr, _ = startTurn(id)
	if st := currentTurnStatus(id); !st.InProgress || st.LastError != "" {
		t.Fatalf("a new turn should clear the old error, got %+v", st)
	}
	releaseTurn(tr)
	if st := currentTurnStatus(id); st.LastError != turnFailedMessage {
		t.Fatalf("LastError = %q, want the generic failure", st.LastError)
	}

	tr, _ = startTurn(id)
	tr.succeeded()
	releaseTurn(tr)
	if st := currentTurnStatus(id); st.InProgress || st.LastError != "" {
		t.Fatalf("after a good turn status = %+v, want idle with no error", st)
	}
}
