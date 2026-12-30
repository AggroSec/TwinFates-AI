package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/AggroSec/dm-ai-backend/internal/database"
	"github.com/google/uuid"
)

// repairLookback is how many recent messages are checked for an unanswered
// tool-call turn. Only the newest assistant turn can be unanswered, since the
// tool loop finishes each turn before asking the model again.
const repairLookback = 100

// UnrunToolResult is stored as the result of a tool call that never ran
// because its turn was stopped (timeout, server error, shutdown).
const UnrunToolResult = "not run: the turn was stopped before this tool executed. Nothing it would have done happened."

// RepairDanglingToolCalls answers any tool call left without a result by a
// turn that stopped partway. The model APIs reject a history where an
// assistant tool call isn't followed by its result, which would break every
// later turn of the campaign. It returns how many results were added.
func RepairDanglingToolCalls(ctx context.Context, db *database.Queries, campaignID uuid.UUID) (int, error) {
	recent, err := db.GetRecentMessages(ctx, database.GetRecentMessagesParams{
		CampaignID: campaignID,
		Limit:      repairLookback,
	})
	if err != nil {
		return 0, err
	}
	slices.Reverse(recent) // newest-first from the query; oldest-first here

	missing, err := danglingToolCalls(recent)
	if err != nil {
		return 0, err
	}
	for i, call := range missing {
		next, err := db.GetNextSequence(ctx, campaignID)
		if err != nil {
			return i, err
		}
		// tool_calls is left empty so the history endpoint never shows this
		// row as narration (it looks for a narrate_combat call there)
		if _, err := db.InsertMessage(ctx, database.InsertMessageParams{
			CampaignID: campaignID,
			Role:       "tool",
			Content:    UnrunToolResult,
			ToolCalls:  []byte("[]"),
			ToolCallID: call.ID,
			Sequence:   next,
		}); err != nil {
			return i, err
		}
	}
	return len(missing), nil
}

// errCannotRepair means an unanswered tool call has other messages after it,
// so results appended now would land out of order (the model APIs need them
// straight after the call). The turn lock makes this unreachable in play: the
// repair runs before the next turn can write anything.
var errCannotRepair = errors.New("unanswered tool calls are followed by other messages; results can't be appended in order")

// danglingToolCalls returns the tool calls of the newest assistant tool-call
// turn that have no tool result after it. msgs must be oldest first.
func danglingToolCalls(msgs []database.Message) ([]ToolCall, error) {
	last := -1
	var calls []ToolCall
	for i := len(msgs) - 1; i >= 0; i-- {
		m := msgs[i]
		if m.Role != "assistant" || len(m.ToolCalls) == 0 {
			continue
		}
		var parsed []ToolCall
		if err := json.Unmarshal(m.ToolCalls, &parsed); err != nil {
			return nil, fmt.Errorf("message %d has unreadable tool calls: %w", m.Sequence, err)
		}
		if len(parsed) == 0 {
			// a final reply, so every earlier turn was completed
			return nil, nil
		}
		last, calls = i, parsed
		break
	}
	if last == -1 {
		return nil, nil
	}

	answered := map[string]bool{}
	followedByOthers := false
	for _, m := range msgs[last+1:] {
		if m.Role == "tool" {
			answered[m.ToolCallID] = true
		} else {
			followedByOthers = true
		}
	}
	var missing []ToolCall
	for _, call := range calls {
		if !answered[call.ID] {
			missing = append(missing, call)
		}
	}
	if len(missing) > 0 && followedByOthers {
		return nil, errCannotRepair
	}
	return missing, nil
}
