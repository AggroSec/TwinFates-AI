package ai

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"github.com/AggroSec/dm-ai-backend/internal/database"
	"github.com/AggroSec/dm-ai-backend/internal/game"
	"github.com/google/uuid"
)

// endTurnPhrase matches a player saying they're done with their turn: "end my
// turn", "end turn", "I'm done", "pass my turn", a message starting with
// "done" or "pass", or "that's all". The web End turn button sends "I end my
// turn.", which matches. Both straight and curly apostrophes count.
var endTurnPhrase = regexp.MustCompile(`(?i)\bend(?:ing)?\s+(?:my\s+|the\s+|this\s+)?turn\b` +
	`|\bi(?:['’]m|\s+am)\s+done\b` +
	`|^\W*(?:done|pass)\b` +
	`|\bpass\s+(?:my\s+|the\s+)?turn\b` +
	`|\bthat(?:['’]s|\s+is)\s+all\b`)

// PlayerEndsTurn reports whether the player's message asks to end their turn.
func PlayerEndsTurn(message string) bool {
	return endTurnPhrase.MatchString(message)
}

// AllowPlayerEndTurn lets the DM end or skip one player's turn during this
// request, because the player asked. Without it, ending a player's turn is
// refused: only the player decides when they're done (0-AP WP skills exist).
func (d *Dispatcher) AllowPlayerEndTurn(allowed bool) {
	d.playerMayEndTurn = allowed
}

// checkPlayerTurnEnd refuses to end or skip a player's turn the player hasn't
// asked to end. Enemy turns are the DM's to end. It reports whether a
// player's turn is being ended, so the permission can be used up.
func (d *Dispatcher) checkPlayerTurnEnd(session game.CombatSession, combatantID uuid.UUID) (bool, error) {
	return playerTurnEnd(session, combatantID, d.playerMayEndTurn)
}

func playerTurnEnd(session game.CombatSession, combatantID uuid.UUID, allowed bool) (bool, error) {
	for _, c := range session.Combatants {
		if c.ID != combatantID || c.Type != "player" {
			continue
		}
		if !allowed {
			return true, fmt.Errorf("only the player ends their own turn, and %s hasn't said they're done. Don't end it: tell them what they can still do and wait for them", c.Name)
		}
		return true, nil
	}
	return false, nil
}

// EndOpenEnemyTurn ends the current turn if it belongs to an enemy. The DM's
// reply ended on it, so the DM handed control back without calling end_turn.
// The ending is saved as an end_turn call and its result, as if the DM had
// made the call: the history stays valid and the DM sees the turn ended. Its
// log line goes to streamFn. It returns who acts next, or nil when the fight
// is over or it is a player's turn (nothing was ended).
func EndOpenEnemyTurn(ctx context.Context, d *Dispatcher, combatID uuid.UUID, streamFn StreamCallback) (*game.Combatant, error) {
	session, err := game.GetActiveCombatSession(ctx, d.db, combatID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil // the fight is over
	}
	if err != nil {
		return nil, err
	}
	current := currentCombatant(session)
	if current == nil || current.Type != "npc" {
		return nil, nil
	}

	args, err := json.Marshal(map[string]string{"combat_id": combatID.String(), "combatant_id": current.ID.String()})
	if err != nil {
		return nil, err
	}
	call := ToolCall{ID: "server-end-turn-" + uuid.NewString(), Type: "function", Function: ToolFunction{Name: "end_turn", Arguments: string(args)}}
	result, err := d.ExecuteToolCall(ctx, call)
	logText := d.TakeLog()
	if err != nil {
		return nil, fmt.Errorf("ending %s's turn: %w", current.Name, err)
	}
	if err := d.saveToolExchange(ctx, call, result, logText); err != nil {
		return nil, err
	}
	logInternalAI(fmt.Sprintf("server ended %s's turn: the DM's reply ended on it", current.Name))
	if logText != "" && streamFn != nil {
		streamFn(StreamLog, logText)
	}

	session, err = game.GetActiveCombatSession(ctx, d.db, combatID)
	if err != nil {
		return nil, err
	}
	return currentCombatant(session), nil
}

// saveToolExchange saves a tool call the server made for the DM and its
// result, in the same shape ChatWithTools saves the DM's own calls.
func (d *Dispatcher) saveToolExchange(ctx context.Context, call ToolCall, result, logText string) error {
	calls, err := json.Marshal([]ToolCall{call})
	if err != nil {
		return err
	}
	for _, m := range []database.InsertMessageParams{
		{Role: "assistant", ToolCalls: calls},
		{Role: "tool", Content: result, ToolCalls: calls, ToolCallID: call.ID, LogText: logText},
	} {
		seq, err := d.db.GetNextSequence(ctx, d.campaignID)
		if err != nil {
			return err
		}
		m.CampaignID = d.campaignID
		m.Sequence = seq
		if _, err := d.db.InsertMessage(ctx, m); err != nil {
			return err
		}
	}
	return nil
}

func currentCombatant(session game.CombatSession) *game.Combatant {
	for i := range session.Combatants {
		if session.Combatants[i].ID == session.CurrentTurn {
			return &session.Combatants[i]
		}
	}
	return nil
}
