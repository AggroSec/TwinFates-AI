package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/AggroSec/dm-ai-backend/internal/ai"
	"github.com/AggroSec/dm-ai-backend/internal/config"
	"github.com/AggroSec/dm-ai-backend/internal/database"
	"github.com/AggroSec/dm-ai-backend/internal/game"
	"github.com/google/uuid"
)

type MsgRequest struct {
	Message string `json:"message"`
}

type actionRequest struct {
	CampaignID        uuid.UUID  `json:"campaign_id"`
	CharacterID       uuid.UUID  `json:"character_id"`
	CombatID          *uuid.UUID `json:"combat_id,omitempty"`
	Message           string     `json:"message"`
	CharacterCreation bool       `json:"character_creation,omitempty"`
}

// fightInProgress is the 409 reply to a story message sent during a fight.
type fightInProgress struct {
	Error    string    `json:"error"`
	CombatID uuid.UUID `json:"combat_id"`
}

const fightInProgressMessage = "a fight is in progress"

type actionResponse struct {
	Message     string      `json:"message"`
	Messages    []replyPart `json:"messages,omitempty"` // story turns: each part in order (DM text and log lines); Message joins the text
	CombatID    *uuid.UUID  `json:"combat_id,omitempty"`
	CombatEnded bool        `json:"combat_ended,omitempty"`
}

// replyPart is one piece of a story reply: the DM's text, or a combat log line.
type replyPart struct {
	Kind ai.StreamKind `json:"kind"`
	Text string        `json:"text"`
}

// replyCollector gathers the parts of a story turn in order. Log lines are
// kept only when the combat log is shown.
type replyCollector struct {
	showLog bool
	parts   []replyPart
}

func (c *replyCollector) add(kind ai.StreamKind, text string) {
	if strings.TrimSpace(text) == "" || (kind == ai.StreamLog && !c.showLog) {
		return
	}
	c.parts = append(c.parts, replyPart{Kind: kind, Text: text})
}

// joined is the DM's whole reply as one text, for clients that show a single
// message (the CLI). Log lines are left out.
// hasSignal reports whether the DM's text says character creation is done.
func (c *replyCollector) hasSignal() bool {
	return strings.Contains(c.joined(), game.CreationCompleteSignal)
}

// stripSignal removes the creation-complete signal from the DM's text, so a
// client doesn't leave character creation when the server refused to.
func (c *replyCollector) stripSignal() {
	for i, p := range c.parts {
		if p.Kind == ai.StreamText {
			c.parts[i].Text = strings.TrimSpace(strings.ReplaceAll(p.Text, game.CreationCompleteSignal, ""))
		}
	}
}

func (c *replyCollector) joined() string {
	texts := []string{}
	for _, p := range c.parts {
		if p.Kind == ai.StreamText {
			texts = append(texts, p.Text)
		}
	}
	return strings.Join(texts, "\n\n")
}

// playMode is how this server runs combat. Only freeform exists for now;
// strict mode will decide it per campaign or per fight.
func (s *Server) playMode() config.PlayMode {
	return config.PlayFreeform
}

func (s *Server) handlerAITest(w http.ResponseWriter, r *http.Request) {
	var req MsgRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	msg := ai.Message{
		Role:    "user",
		Content: req.Message,
	}
	systemPrompt := ai.Message{
		Role:    "system",
		Content: "Respond with only 3-4 sentences, as if you are a DM narrating the beginning setting of a campaign. The user input will be a theme.",
	}
	resp, err := s.aiClient.Chat(r.Context(), []ai.Message{systemPrompt, msg})
	if err != nil {
		logAIError("AI chat error", err)
		respondError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	logAIInfo("test chat successful")
	respondJSON(w, http.StatusOK, map[string]string{"response": resp})
}

func (s *Server) handlerAITestTools(w http.ResponseWriter, r *http.Request) {
	var req MsgRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	msg := ai.Message{
		Role:    "user",
		Content: req.Message,
	}
	systemPrompt := ai.Message{
		Role:    "system",
		Content: "You are a test assistant. When the user asks you to roll a dice, call the request_roll tool",
	}
	resp, _, _, err := s.aiClient.ChatWithTools(r.Context(), s.aiClient.Model, s.aiClient.CombatModel, []ai.Message{systemPrompt, msg}, ai.GetToolDefinitions(ai.ModeNarrative), nil, nil, nil)
	if err != nil {
		logAIError("AI chat error", err)
		respondError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	logAIInfo("test chat successful")
	respondJSON(w, http.StatusOK, map[string]string{"response": resp})
}

func (s *Server) handlerAIAction(w http.ResponseWriter, r *http.Request) {
	var req actionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	userID, err := userIDFromRequest(r)
	if err != nil {
		logAIError("failed to read userID from context", err)
		respondError(w, http.StatusInternalServerError, "internal server error")
		return
	}
	// checked before the SSE branch so rejections are plain JSON, not a stream
	if err := s.authorizeAction(r.Context(), userID, req); err != nil {
		logAIError(fmt.Sprintf("action rejected for user %v (campaign %v, character %v)", userID, req.CampaignID, req.CharacterID), err)
		respondAuthzError(w, err)
		return
	}

	// a story message while the campaign has a fight (an old tab, the CLI, a
	// client that lost track of it) would let the DM start a second fight:
	// send the client back to the fight instead, without saving the message
	if req.CombatID == nil && !req.CharacterCreation {
		fight, err := game.ActiveFight(r.Context(), s.db, req.CampaignID)
		if err != nil {
			logAIError("failed to check for an active fight", err)
			respondError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		if fight != nil {
			respondJSON(w, http.StatusConflict, fightInProgress{Error: fightInProgressMessage, CombatID: fight.ID})
			return
		}
	}

	// one turn per campaign: a resend or a second tab must not start a second
	// turn while the first is still running (it keeps going after a disconnect)
	t, ok := startTurn(req.CampaignID)
	if !ok {
		respondError(w, http.StatusConflict, "the DM is still finishing your last turn")
		return
	}
	defer s.finishTurn(t)

	ctx, cancel := turnContext(r)
	defer cancel()

	// combat uses SSE streaming, everything else uses regular JSON
	if req.CombatID != nil {
		s.handlerAIActionStream(ctx, w, req, t)
		return
	}
	s.handlerAIActionJSON(ctx, w, req, t)
}

func (s *Server) handlerAIActionJSON(ctx context.Context, w http.ResponseWriter, req actionRequest, t *turn) {
	playerMsg := ai.Message{
		Role:    "user",
		Content: req.Message,
	}

	msgSequence, err := s.db.GetNextSequence(ctx, req.CampaignID)
	if err != nil {
		logAIError("could not get next message sequence", err)
		respondError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	_, err = s.db.InsertMessage(ctx, database.InsertMessageParams{
		CampaignID: req.CampaignID,
		Role:       playerMsg.Role,
		Content:    playerMsg.Content,
		Sequence:   msgSequence,
		ToolCalls:  []byte("[]"),
	})
	if err != nil {
		logAIError("failed to add player message to db", err)
		respondError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	var mode ai.GameMode
	if req.CharacterCreation {
		mode = ai.ModeCharacterCreation
	} else {
		mode = ai.ModeNarrative
	}
	var aiContext []ai.Message
	if req.CharacterCreation {
		character, err := s.db.GetCharacterByID(ctx, req.CharacterID)
		if err != nil {
			logAIError("failed to retrieve character for character creation", err)
			respondError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		aiBuild, err := ai.BuildCharacterCreationContext(s.cfg, ctx, s.db, character, req.CampaignID)
		if err != nil {
			logAIError("failed to build character creation context", err)
			respondError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		for _, msg := range aiBuild {
			aiContext = append(aiContext, msg)
		}
	} else {
		aiBuild, err := ai.BuildNarrativeContext(ctx, s.db, s.cfg, req.CampaignID, req.CharacterID)
		if err != nil {
			logAIError("failed to build narrative context", err)
			respondError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		for _, msg := range aiBuild {
			aiContext = append(aiContext, msg)
		}
	}

	var refreshFn func(context.Context) ([]ai.Message, error)
	if req.CharacterCreation {
		charID := req.CharacterID
		refreshFn = func(ctx context.Context) ([]ai.Message, error) {
			return ai.BuildCharacterCreationSystemMessages(s.cfg, charID, ctx, s.db)
		}
	}

	// collect every part the DM writes, including text sent alongside tool calls
	replies := replyCollector{showLog: s.cfg.CombatLogShown(s.playMode())}

	dispatcher := ai.NewDispatcher(s.db, s.cfg, req.CampaignID)
	_, newCombatID, combatEnded, err := s.aiClient.ChatWithTools(ctx, s.aiClient.Model, s.aiClient.CombatModel, aiContext, ai.GetToolDefinitions(mode), dispatcher, replies.add, refreshFn)
	if err != nil {
		logAIError("Chat call failed", err)
		if isTurnTimeout(ctx) {
			t.failed(turnTimeoutMessage)
			respondError(w, http.StatusGatewayTimeout, turnTimeoutMessage)
			return
		}
		respondError(w, http.StatusInternalServerError, "internal server error")
		return
	}

	if req.CharacterCreation {
		if err := s.finishCharacterCreation(ctx, req, dispatcher, &replies, refreshFn); err != nil {
			logAIError("failed to finish character creation", err)
		}
	}
	resp := replies.joined()

	aiResponse := actionResponse{
		Message:     resp,
		Messages:    replies.parts,
		CombatID:    newCombatID,
		CombatEnded: combatEnded,
	}

	// the turn is saved; whether the reply still reaches the client doesn't matter
	t.succeeded()
	logAIInfo(fmt.Sprintf("request successfully processed for character: %v", req.CharacterID))
	respondJSON(w, http.StatusOK, aiResponse)
	if !req.CharacterCreation {
		go func() {
			if err := ai.MaybeSummarizeCampaign(context.Background(), s.db, s.aiClient, req.CampaignID); err != nil {
				log.Printf(" | [Summarization] failed for campaign %v: %v", req.CampaignID, err)
			}
		}()
	}
}

func (s *Server) handlerAIActionStream(ctx context.Context, w http.ResponseWriter, req actionRequest, t *turn) {
	// Set SSE headers before writing anything
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		respondError(w, http.StatusInternalServerError, "streaming not supported")
		return
	}

	playerMsg := ai.Message{
		Role:    "user",
		Content: req.Message,
	}

	msgSequence, err := s.db.GetNextSequence(ctx, req.CampaignID)
	if err != nil {
		logAIError("could not get next message sequence", err)
		fmt.Fprintf(w, "event: error\ndata: internal server error\n\n")
		flusher.Flush()
		return
	}

	_, err = s.db.InsertMessage(ctx, database.InsertMessageParams{
		CampaignID: req.CampaignID,
		Role:       playerMsg.Role,
		Content:    playerMsg.Content,
		Sequence:   msgSequence,
		ToolCalls:  []byte("[]"),
	})
	if err != nil {
		logAIError("failed to add player message to db", err)
		fmt.Fprintf(w, "event: error\ndata: internal server error\n\n")
		flusher.Flush()
		return
	}

	aiBuild, err := ai.BuildCombatContext(ctx, s.db, s.cfg, req.CampaignID, req.CharacterID, *req.CombatID)
	if err != nil {
		logAIError("failed to build combat context", err)
		fmt.Fprintf(w, "event: error\ndata: internal server error\n\n")
		flusher.Flush()
		return
	}

	var aiContext []ai.Message
	for _, msg := range aiBuild {
		aiContext = append(aiContext, msg)
	}

	// streamFn flushes each piece to the client immediately; log lines go as
	// "event: log", and only when the combat log is shown
	showLog := s.cfg.CombatLogShown(s.playMode())
	streamFn := func(kind ai.StreamKind, text string) {
		event := ""
		if kind == ai.StreamLog {
			if !showLog {
				return
			}
			event = "event: log\n"
		}
		escaped := strings.ReplaceAll(text, "\n", "\\n")
		fmt.Fprintf(w, "%sdata: %s\n\n", event, escaped)
		flusher.Flush()
	}

	resp, newCombatID, combatEnded, err := s.playCombatTurn(ctx, req, aiContext, streamFn)
	if err != nil {
		logAIError("Chat call failed", err)
		msg := err.Error()
		if isTurnTimeout(ctx) {
			msg = turnTimeoutMessage
			t.failed(msg)
		}
		fmt.Fprintf(w, "event: error\ndata: %s\n\n", msg)
		flusher.Flush()
		return
	}

	// the turn is saved; only the reply to the client is left
	t.succeeded()

	// send metadata as final SSE event so CLI can update combat state
	responseCombatID := req.CombatID
	if newCombatID != nil {
		responseCombatID = newCombatID
	}
	if combatEnded {
		responseCombatID = nil
	}

	meta := actionResponse{
		Message:     resp,
		CombatID:    responseCombatID,
		CombatEnded: combatEnded,
	}
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		logAIError("failed to marshal meta response", err)
		fmt.Fprintf(w, "event: error\ndata: failed to marshal response\n\n")
		flusher.Flush()
		return
	}

	fmt.Fprintf(w, "event: meta\ndata: %s\n\n", string(metaJSON))
	flusher.Flush()

	logAIInfo(fmt.Sprintf("request successfully processed for character: %v", req.CharacterID))
}

// playCombatTurn runs the DM's combat reply to the player's message, then
// finishes any enemy turns the reply left open (see finishEnemyTurns).
func (s *Server) playCombatTurn(ctx context.Context, req actionRequest, aiContext []ai.Message, streamFn ai.StreamCallback) (string, *uuid.UUID, bool, error) {
	dispatcher := ai.NewDispatcher(s.db, s.cfg, req.CampaignID)
	// only the player ends their own turn: the DM may end it only when asked
	dispatcher.AllowPlayerEndTurn(ai.PlayerEndsTurn(req.Message))
	resp, newCombatID, combatEnded, err := s.aiClient.ChatWithTools(ctx, s.aiClient.CombatModel, s.aiClient.Model, aiContext, ai.GetToolDefinitions(ai.ModeCombat), dispatcher, streamFn, nil)
	if err == nil && !combatEnded {
		resp, combatEnded, err = s.finishEnemyTurns(ctx, req, dispatcher, streamFn, resp)
	}
	return resp, newCombatID, combatEnded, err
}

// finishEnemyTurns runs after the DM's combat reply. A reply that ends on an
// enemy's turn hands control back without the DM calling end_turn, so the
// server ends that turn. If the next turn is another enemy's, the DM plays it
// right away. It stops on a player's turn, when the fight ends, or after one
// lap of the turn order. It returns the last reply and whether combat ended.
func (s *Server) finishEnemyTurns(ctx context.Context, req actionRequest, dispatcher *ai.Dispatcher, streamFn ai.StreamCallback, resp string) (string, bool, error) {
	combatID := *req.CombatID
	session, err := game.GetActiveCombatSession(ctx, s.db, combatID)
	if err != nil {
		return resp, false, nil // ended or unreadable: nothing to finish
	}
	for range len(session.TurnOrder) {
		next, err := ai.EndOpenEnemyTurn(ctx, dispatcher, combatID, streamFn)
		if err != nil {
			return resp, false, err
		}
		if next == nil || next.Type != "npc" {
			return resp, false, nil
		}
		aiContext, err := ai.BuildCombatContext(ctx, s.db, s.cfg, req.CampaignID, req.CharacterID, combatID)
		if err != nil {
			return resp, false, err
		}
		aiContext = append(aiContext, ai.Message{Role: "system", Content: ai.EnemyTurnPrompt(next.Name)})
		reply, _, combatEnded, err := s.aiClient.ChatWithTools(ctx, s.aiClient.CombatModel, s.aiClient.Model, aiContext, ai.GetToolDefinitions(ai.ModeCombat), dispatcher, streamFn, nil)
		if err != nil {
			return resp, false, err
		}
		resp = reply
		if combatEnded {
			return resp, true, nil
		}
	}
	return resp, false, nil
}

// finishCharacterCreation runs when the DM signals character creation is
// done. The server checks the character: if it is complete, HP and WP are
// filled and the campaign leaves creation. If not, the signal is removed and
// the DM gets one more go, told what is missing; a second miss leaves the
// campaign in creation for the player to carry on.
func (s *Server) finishCharacterCreation(ctx context.Context, req actionRequest, dispatcher *ai.Dispatcher, replies *replyCollector, refreshFn func(context.Context) ([]ai.Message, error)) error {
	for attempt := 0; replies.hasSignal(); attempt++ {
		missing, err := game.FinishCreation(ctx, s.db, req.CharacterID)
		if err != nil {
			return err
		}
		if len(missing) == 0 {
			_, err := s.db.SetCharacterCreationComplete(ctx, database.SetCharacterCreationCompleteParams{
				ID:                        req.CampaignID,
				CharacterCreationComplete: true,
			})
			return err
		}
		replies.stripSignal()
		logAIInfo(fmt.Sprintf("character creation not finished for %v: missing %s", req.CharacterID, strings.Join(missing, "; ")))
		replies.add(ai.StreamLog, "✗ character creation isn't finished: still needs "+strings.Join(missing, "; "))
		if attempt > 0 {
			return nil
		}
		character, err := s.db.GetCharacterByID(ctx, req.CharacterID)
		if err != nil {
			return err
		}
		aiContext, err := ai.BuildCharacterCreationContext(s.cfg, ctx, s.db, character, req.CampaignID)
		if err != nil {
			return err
		}
		aiContext = append(aiContext, ai.Message{Role: "system", Content: ai.CreationUnfinishedPrompt(missing)})
		if _, _, _, err := s.aiClient.ChatWithTools(ctx, s.aiClient.Model, s.aiClient.CombatModel, aiContext, ai.GetToolDefinitions(ai.ModeCharacterCreation), dispatcher, replies.add, refreshFn); err != nil {
			return err
		}
	}
	return nil
}

func logAIError(msg string, err error) {
	log.Printf(" | [DM-AI] %s: %v", msg, err)
}

func logAIInfo(msg string) {
	log.Printf(" | [DM-AI] %s", msg)
}
