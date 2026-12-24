package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/AggroSec/dm-ai-backend/internal/ai"
	"github.com/AggroSec/dm-ai-backend/internal/database"
	"github.com/AggroSec/dm-ai-backend/internal/game"
	"github.com/google/uuid"
)

// historyMessage is one line of chat as the player saw it.
type historyMessage struct {
	Role     string `json:"role"` // "user" or "assistant"
	Content  string `json:"content"`
	Sequence int32  `json:"sequence"`
	Combat   bool   `json:"combat,omitempty"` // narration streamed during combat
}

// GET /campaigns/{id}/messages: chat history for a web client that reloads.
func (s *Server) handlerGetCampaignMessages(w http.ResponseWriter, r *http.Request) {
	campaignID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		respondError(w, http.StatusBadRequest, "invalid campaign id")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		logMessagesError("failed to read userID from context", err)
		respondError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	if _, err := s.authorizeCampaign(r.Context(), userID, campaignID); err != nil {
		logMessagesError(fmt.Sprintf("user %v denied access to messages of campaign %v", userID, campaignID), err)
		respondAuthzError(w, err)
		return
	}

	dbMessages, err := s.db.GetMessagesByCampaign(r.Context(), campaignID)
	if err != nil {
		logMessagesError("failed to load messages", err)
		respondError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	respondJSON(w, http.StatusOK, visibleMessages(dbMessages))
}

// visibleMessages keeps only what the player actually saw: their own messages,
// the DM's final replies, and narrate_combat output. Tool plumbing (assistant
// tool-call turns, raw tool results) is dropped, as is the creation-complete signal.
func visibleMessages(dbMessages []database.Message) []historyMessage {
	history := []historyMessage{}
	for _, m := range dbMessages {
		var msg historyMessage
		switch m.Role {
		case "user":
			msg = historyMessage{Role: "user", Content: m.Content}
		case "assistant":
			// intermediate turns that called tools were never shown to the player
			if hasToolCalls(m.ToolCalls) {
				continue
			}
			msg = historyMessage{Role: "assistant", Content: m.Content}
		case "tool":
			if toolCallName(m.ToolCalls) != "narrate_combat" {
				continue
			}
			msg = historyMessage{Role: "assistant", Content: m.Content, Combat: true}
		default:
			continue
		}

		msg.Content = strings.TrimSpace(strings.ReplaceAll(msg.Content, game.CreationCompleteSignal, ""))
		if msg.Content == "" {
			continue
		}
		msg.Sequence = m.Sequence
		history = append(history, msg)
	}
	return history
}

func hasToolCalls(raw json.RawMessage) bool {
	var calls []ai.ToolCall
	if err := json.Unmarshal(raw, &calls); err != nil {
		return false
	}
	return len(calls) > 0
}

func toolCallName(raw json.RawMessage) string {
	var calls []ai.ToolCall
	if err := json.Unmarshal(raw, &calls); err != nil || len(calls) == 0 {
		return ""
	}
	return calls[0].Function.Name
}

func logMessagesError(msg string, err error) {
	log.Printf(" | [Messages] %s: %v", msg, err)
}
