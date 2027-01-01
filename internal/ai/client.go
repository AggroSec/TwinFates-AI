package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"syscall"

	"github.com/AggroSec/dm-ai-backend/internal/config"
	"github.com/AggroSec/dm-ai-backend/internal/database"
	"github.com/AggroSec/dm-ai-backend/internal/game"
	"github.com/google/uuid"
)

const (
	openRouterAPIURL = "https://openrouter.ai/api/v1/chat/completions"
	maxIterations    = 50
	// maxTokenCeiling caps the retry-with-more-tokens loop. Reasoning models
	// spend tokens thinking before they write, and that thinking counts
	// against max_tokens, so a reply can be cut off before any content.
	maxTokenCeiling = 8000
)

type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

type ToolFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type Function struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Parameters  Parameters `json:"parameters"`
}

type ChatRequest struct {
	Models    []string  `json:"models"`
	Messages  []Message `json:"messages"`
	MaxTokens int       `json:"max_tokens"`
	Tools     []Tool    `json:"tools,omitempty"`
}

type Tool struct {
	Type     string   `json:"type"`
	Function Function `json:"function"`
}

type ChatResponse struct {
	ID      string    `json:"id"`
	Object  string    `json:"object"`
	Model   string    `json:"model"`
	Choices []Choice  `json:"choices"`
	Usage   Usage     `json:"usage"`
	Error   *APIError `json:"error,omitempty"`
}

type APIError struct {
	Message string `json:"message"`
	Code    int    `json:"code"`
}

type Choice struct {
	Message      Message `json:"message"`
	FinishReason string  `json:"finish_reason"`
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type Client struct {
	HTTPClient  *http.Client
	APIKey      string
	Model       string
	CombatModel string
	MaxTokens   int
	URL         string
	db          *database.Queries
}

// StreamKind says what a streamed piece is: the DM's text, or a combat log
// line the server wrote. The caller decides whether log lines are shown.
type StreamKind string

const (
	StreamText StreamKind = "text"
	StreamLog  StreamKind = "log"
)

type StreamCallback func(kind StreamKind, text string)

// errCombatStarted is the result for a tool call that came after
// start_combat in the same batch: the story turn is over, so it isn't run.
var errCombatStarted = errors.New("not run: combat has started; act in combat turns")

func NewClient(cfg config.Config, db *database.Queries) *Client {
	return &Client{
		HTTPClient:  &http.Client{},
		APIKey:      cfg.OpenRouterAPIKey,
		Model:       cfg.OpenRouterModel,
		CombatModel: cfg.OpenRouterCombatModel,
		MaxTokens:   cfg.OpenRouterMaxTokens,
		URL:         openRouterAPIURL,
		db:          db,
	}
}

func (c *Client) modelPriority(primary, secondary string) []string {
	return []string{primary, secondary, "openrouter/free"}
}

// StatusError is a non-200 reply from OpenRouter.
type StatusError struct {
	Code int
	Body string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("openrouter returned status %d: %s", e.Code, e.Body)
}

// isTransient reports errors worth one more try: dropped connections,
// timeouts, rate limits and provider-side failures. A canceled context, a bad
// request or an empty reply is not retried.
func isTransient(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var se *StatusError
	if errors.As(err, &se) {
		return se.Code == http.StatusTooManyRequests || se.Code >= 500
	}
	if errors.Is(err, syscall.ECONNRESET) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne)
}

// Chat sends a plain (no tools) request and returns the reply text. If the
// model is cut off by max_tokens it retries with double the limit, up to
// maxTokenCeiling. An empty reply is an error, never a successful "".
func (c *Client) Chat(ctx context.Context, msgs []Message) (string, error) {
	maxTokens := c.MaxTokens
	for {
		chatResponse, err := c.chatOnce(ctx, msgs, maxTokens)
		if err != nil {
			return "", err
		}
		choice := chatResponse.Choices[0]
		if choice.FinishReason == "length" {
			if maxTokens >= maxTokenCeiling {
				return "", fmt.Errorf("response hit max_tokens even at the ceiling (%d)", maxTokens)
			}
			maxTokens = min(maxTokens*2, maxTokenCeiling)
			logInternalAI(fmt.Sprintf("Chat response hit max_tokens, retrying with a higher limit (%d)", maxTokens))
			continue
		}
		content := strings.TrimSpace(choice.Message.Content)
		if content == "" {
			return "", fmt.Errorf("model %s returned no content (finish_reason %q)", chatResponse.Model, choice.FinishReason)
		}
		return content, nil
	}
}

func (c *Client) chatOnce(ctx context.Context, msgs []Message, maxTokens int) (ChatResponse, error) {
	chatRequest := ChatRequest{
		Models:    c.modelPriority(c.Model, c.CombatModel),
		Messages:  msgs,
		MaxTokens: maxTokens,
	}

	jsonData, err := json.Marshal(chatRequest)
	if err != nil {
		return ChatResponse{}, err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", c.URL, bytes.NewBuffer(jsonData))
	if err != nil {
		return ChatResponse{}, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("HTTP-Referer", "http://localhost:8080")
	req.Header.Set("X-Title", "DM-AI Backend")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return ChatResponse{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return ChatResponse{}, &StatusError{Code: resp.StatusCode, Body: string(body)}
	}

	var chatResponse ChatResponse
	if err := json.NewDecoder(resp.Body).Decode(&chatResponse); err != nil {
		return ChatResponse{}, err
	}

	if chatResponse.Error != nil {
		return ChatResponse{}, fmt.Errorf("openrouter upstream error (%d): %s", chatResponse.Error.Code, chatResponse.Error.Message)
	}
	if len(chatResponse.Choices) == 0 {
		return ChatResponse{}, fmt.Errorf("openrouter returned empty choices with no error field — unknown cause")
	}
	return chatResponse, nil
}

// changesCharacterSheet are the tools after which the character-creation
// context (the character sheet) is rebuilt, so the DM sees the new numbers.
var changesCharacterSheet = map[string]bool{
	"update_character": true, "allocate_stat_points": true, "invest_talent_points": true,
}

func (c *Client) ChatWithTools(ctx context.Context, primaryModel, secondaryModel string, msgs []Message, tools []Tool, dispatcher *Dispatcher, streamFn StreamCallback, refreshFn func(context.Context) ([]Message, error)) (string, *uuid.UUID, bool, error) {
	messages := msgs
	var combatID *uuid.UUID
	combatEnded := false
	maxTokens := c.MaxTokens
	// set once start_combat succeeds: the story turn ends, and the fight goes on
	// in combat turns (with turn checks), not with story tools
	combatStarted := false

	for i := 0; i < maxIterations; i++ {
		chatRequest := ChatRequest{
			Models:    c.modelPriority(primaryModel, secondaryModel),
			Messages:  messages,
			MaxTokens: maxTokens,
			Tools:     tools,
		}

		jsonData, err := json.Marshal(chatRequest)
		if err != nil {
			return "", nil, combatEnded, err
		}
		if dispatcher.cfg.DebugLogging {
			log.Printf(" | [DEBUG] full request: %s", string(jsonData))
		}

		req, err := http.NewRequestWithContext(ctx, "POST", c.URL, bytes.NewBuffer(jsonData))
		if err != nil {
			return "", nil, combatEnded, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
		req.Header.Set("HTTP-Referer", "http://localhost:8080")
		req.Header.Set("X-Title", "DM-AI Backend")

		resp, err := c.HTTPClient.Do(req)
		if err != nil {
			return "", nil, combatEnded, err
		}

		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			return "", nil, combatEnded, fmt.Errorf("openrouter returned status %d: %s", resp.StatusCode, string(body))
		}

		var rawResponse json.RawMessage
		if err := json.NewDecoder(resp.Body).Decode(&rawResponse); err != nil {
			return "", nil, combatEnded, err
		}
		if dispatcher.cfg.DebugLogging {
			log.Printf(" | [DEBUG] full response: %s", string(rawResponse))
		}

		var chatResponse ChatResponse
		if err := json.Unmarshal(rawResponse, &chatResponse); err != nil {
			return "", nil, combatEnded, err
		}

		if chatResponse.Error != nil {
			return "", nil, combatEnded, fmt.Errorf("openrouter upstream error (%d): %s", chatResponse.Error.Code, chatResponse.Error.Message)
		}
		if len(chatResponse.Choices) == 0 {
			return "", nil, combatEnded, fmt.Errorf("openrouter returned empty choices with no error field — unknown cause")
		}

		log.Printf(" | [DEBUG] finish_reason: %s", chatResponse.Choices[0].FinishReason)
		log.Printf(" | [DEBUG] tool_calls: %v", chatResponse.Choices[0].Message.ToolCalls)
		log.Printf(" | [DEBUG] model used: %s", chatResponse.Model)

		// after start_combat only an opening line is wanted; tool calls are ignored
		if combatStarted && chatResponse.Choices[0].FinishReason == "tool_calls" {
			chatResponse.Choices[0].FinishReason = "stop"
		}
		if chatResponse.Choices[0].FinishReason == "stop" {
			msg := chatResponse.Choices[0].Message.Content
			nextSequence, err := dispatcher.db.GetNextSequence(ctx, dispatcher.campaignID)
			if err != nil {
				return "", nil, combatEnded, fmt.Errorf("failed to get message sequence: %v", err)
			}
			if _, err := dispatcher.db.InsertMessage(ctx, database.InsertMessageParams{
				CampaignID: dispatcher.campaignID,
				Role:       "assistant",
				Content:    msg,
				ToolCalls:  []byte("[]"),
				Sequence:   nextSequence,
			}); err != nil {
				logInternalAI(fmt.Sprintf("failed to save the DM's reply: %v", err))
			}
			if streamFn != nil {
				streamFn(StreamText, msg)
			}
			return msg, combatID, combatEnded, nil
		} else if chatResponse.Choices[0].FinishReason == "tool_calls" {
			assistantMsg := chatResponse.Choices[0].Message
			jsonToolCalls, err := json.Marshal(assistantMsg.ToolCalls)
			if err != nil {
				return "", nil, combatEnded, err
			}
			nextSequence, err := dispatcher.db.GetNextSequence(ctx, dispatcher.campaignID)
			if err != nil {
				return "", nil, combatEnded, err
			}
			if _, err := dispatcher.db.InsertMessage(ctx, database.InsertMessageParams{
				CampaignID: dispatcher.campaignID,
				Role:       "assistant",
				Content:    assistantMsg.Content,
				ToolCalls:  jsonToolCalls,
				Sequence:   nextSequence,
			}); err != nil {
				logInternalAI(fmt.Sprintf("failed to save the DM's tool-call turn: %v", err))
			}
			// text written alongside tool calls is part of what the DM says to the player
			if streamFn != nil && strings.TrimSpace(assistantMsg.Content) != "" {
				streamFn(StreamText, assistantMsg.Content)
			}
			messages = append(messages, chatResponse.Choices[0].Message)
			for _, toolCall := range chatResponse.Choices[0].Message.ToolCalls {
				toolLog := fmt.Sprintf("AI called tool %v with %v parameters", toolCall.Function.Name, toolCall.Function.Arguments)
				logInternalAI(toolLog)
				var result string
				var err error
				if combatStarted {
					err = errCombatStarted
				} else {
					result, err = dispatcher.ExecuteToolCall(ctx, toolCall)
				}
				// lines a handler wrote before failing still happened (e.g. damage applied, consume failed)
				logLines := []string{}
				if taken := dispatcher.TakeLog(); taken != "" {
					logLines = append(logLines, taken)
				}
				if err != nil {
					logLines = append(logLines, refusedLogLine(toolCall.Function.Name, err))
					result = fmt.Sprintf("tool execution failed Name: %v, Error: %v", toolCall.Function.Name, err.Error())
				}
				logText := strings.Join(logLines, "\n")
				resultMsg := Message{
					Role:       "tool",
					ToolCallID: toolCall.ID,
					Content:    result,
				}
				jsonToolCall, err := json.Marshal([]ToolCall{toolCall})
				if err != nil {
					result = fmt.Sprintf("failed to marshal tool call to json: %v", err)
				}
				nextSequence, err := dispatcher.db.GetNextSequence(ctx, dispatcher.campaignID)
				if err != nil {
					result = fmt.Sprintf("failed to get message sequence: %v", err)
				}
				_, err = dispatcher.db.InsertMessage(ctx, database.InsertMessageParams{
					CampaignID: dispatcher.campaignID,
					Role:       "tool",
					Content:    resultMsg.Content,
					ToolCalls:  jsonToolCall,
					ToolCallID: resultMsg.ToolCallID,
					Sequence:   nextSequence,
					LogText:    logText,
				})
				if err != nil {
					logInternalAI(fmt.Sprintf("failed to save the result of tool %v: %v", toolCall.Function.Name, err))
					result = fmt.Sprintf("failed to add tool call message to db: %v", err)
				}
				if toolCall.Function.Name == "start_combat" {
					var combatSession game.CombatSession
					if err := json.Unmarshal([]byte(result), &combatSession); err == nil {
						combatID = &combatSession.ID
						combatStarted = true
					} else {
						result = fmt.Sprintf("failed to unmarshal combat session: %v", err)
					}
				}
				if logText != "" && streamFn != nil {
					streamFn(StreamLog, logText)
				}
				if toolCall.Function.Name == "narrate_combat" && streamFn != nil {
					streamFn(StreamText, result)
				}
				messages = append(messages, resultMsg)
				logInternalAI("tool call finished")
				if toolCall.Function.Name == "end_combat" {
					combatEnded = true
				}
				if changesCharacterSheet[toolCall.Function.Name] && refreshFn != nil {
					refreshed, err := refreshFn(ctx)
					if err != nil {
						logInternalAI(fmt.Sprintf("failed to refresh context after %s: %v", toolCall.Function.Name, err))
					} else if len(refreshed) <= len(messages) {
						messages = append(refreshed, messages[len(refreshed):]...)
						logInternalAI("character-creation context refreshed after " + toolCall.Function.Name)
					}
				}
			}
			if combatStarted {
				// the text sent with start_combat is the opening; with none, ask
				// once more, tools off, for a short opening line
				if strings.TrimSpace(assistantMsg.Content) != "" {
					return assistantMsg.Content, combatID, combatEnded, nil
				}
				tools = nil
				messages = append(messages, Message{Role: "system", Content: CombatOpeningPrompt})
			}
			continue
		} else if chatResponse.Choices[0].FinishReason == "length" {
			if maxTokens >= maxTokenCeiling {
				return "", nil, combatEnded, fmt.Errorf("response repeatedly hit max_tokens even after retrying with a higher limit (%d)", maxTokens)
			}
			maxTokens = min(maxTokens*2, maxTokenCeiling)
			logInternalAI(fmt.Sprintf("response hit max_tokens, retrying with a higher limit (%d)", maxTokens))
			continue
		}
	}
	return "", nil, combatEnded, fmt.Errorf("too many AI iterations.")
}

func logInternalAI(msg string) {
	log.Printf(" | [InternalAILog] %v", msg)
}
