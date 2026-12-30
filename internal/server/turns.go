package server

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/AggroSec/dm-ai-backend/internal/ai"
	"github.com/google/uuid"
)

// turnTimeout bounds a turn that keeps running after the client has gone.
// A variable so tests can shorten it.
var turnTimeout = 5 * time.Minute

// repairTimeout bounds the history repair after a failed turn, which runs on
// its own context because the turn's may already have expired.
const repairTimeout = 10 * time.Second

const (
	turnTimeoutMessage = "The DM took too long (over 5 minutes) and the turn was stopped. " +
		"Anything already resolved stays applied, so check your sheet before trying again."
	turnFailedMessage = "The DM couldn't finish that turn. Anything already resolved stays applied, so check your sheet before trying again."
)

// turnContext keeps the request's values but not its cancellation, so a turn
// finishes and is saved even if the phone drops the connection mid-turn.
func turnContext(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(r.Context()), turnTimeout)
}

// isTurnTimeout reports whether a turn stopped because it ran out of time.
// It checks the turn's own context rather than the error, which may come
// wrapped from the HTTP client or the database driver.
func isTurnTimeout(ctx context.Context) bool {
	return ctx.Err() == context.DeadlineExceeded
}

var (
	turnsInFlight sync.Map // campaign ID → struct{}: one turn per campaign at a time
	turnErrors    sync.Map // campaign ID → string: why the last turn failed, cleared when the next starts
)

// turn tracks one AI turn on a campaign. Every exit path ends in finishTurn,
// which records a failure unless succeeded was called, then releases the lock.
type turn struct {
	campaignID uuid.UUID
	ok         bool
	errMsg     string // shown to the player; turnFailedMessage when empty
}

// startTurn takes the campaign's turn lock, or reports that a turn is already running.
func startTurn(campaignID uuid.UUID) (*turn, bool) {
	if _, busy := turnsInFlight.LoadOrStore(campaignID, struct{}{}); busy {
		return nil, false
	}
	turnErrors.Delete(campaignID)
	return &turn{campaignID: campaignID}, true
}

func (t *turn) succeeded()        { t.ok = true }
func (t *turn) failed(msg string) { t.errMsg = msg }
func (t *turn) failureMessage() string {
	if t.errMsg != "" {
		return t.errMsg
	}
	return turnFailedMessage
}

// finishTurn runs when the turn's handler returns, however it returns. A failed
// turn has its history repaired (so the next turn isn't rejected by the model)
// and its error recorded before the lock is released, so a client polling the
// turn status never sees "idle" without the reason.
func (s *Server) finishTurn(t *turn) {
	if !t.ok {
		ctx, cancel := context.WithTimeout(context.Background(), repairTimeout)
		defer cancel()
		if n, err := ai.RepairDanglingToolCalls(ctx, s.db, t.campaignID); err != nil {
			log.Printf(" | [DM-AI] failed to repair history of campaign %v after a failed turn: %v", t.campaignID, err)
		} else if n > 0 {
			log.Printf(" | [DM-AI] recorded %d unrun tool call(s) for campaign %v after a failed turn", n, t.campaignID)
		}
	}
	releaseTurn(t)
}

// releaseTurn records a failure, if any, and frees the campaign for its next turn.
func releaseTurn(t *turn) {
	if !t.ok {
		turnErrors.Store(t.campaignID, t.failureMessage())
	}
	turnsInFlight.Delete(t.campaignID)
}

type turnStatus struct {
	InProgress bool   `json:"in_progress"`
	LastError  string `json:"last_error,omitempty"`
}

func currentTurnStatus(campaignID uuid.UUID) turnStatus {
	_, busy := turnsInFlight.Load(campaignID)
	status := turnStatus{InProgress: busy}
	if msg, ok := turnErrors.Load(campaignID); ok && !busy {
		status.LastError = msg.(string)
	}
	return status
}

// GET /campaigns/{id}/turn: whether a turn is still running, and why the last
// one failed. A client that lost its connection mid-turn checks this instead
// of resending. It never calls the AI.
func (s *Server) handlerGetTurnStatus(w http.ResponseWriter, r *http.Request) {
	campaignID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		respondError(w, http.StatusBadRequest, "invalid campaign id")
		return
	}
	userID, err := userIDFromRequest(r)
	if err != nil {
		logAIError("failed to read userID from context", err)
		respondError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if _, err := s.authorizeCampaign(r.Context(), userID, campaignID); err != nil {
		logAIError(fmt.Sprintf("user %v denied turn status of campaign %v", userID, campaignID), err)
		respondAuthzError(w, err)
		return
	}
	respondJSON(w, http.StatusOK, currentTurnStatus(campaignID))
}
