package ai

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/AggroSec/dm-ai-backend/internal/database"
	"github.com/google/uuid"
)

const (
	messageThresholdForSummarization = 60
	trailingWindow                   = 15
	summaryRetryDelay                = 10 * time.Second
)

// summarizing holds the campaigns with a summary pass in progress, so a fast
// player can't start a second ~60s pass over the same messages. It's keyed by
// campaign, so different campaigns never wait on each other. The
// summarized_through check in UpdateNarrativeSummary stays as a backstop
// (for example, if several server processes ever share one database).
var summarizing sync.Map // uuid.UUID -> struct{}

// tryStartSummary claims the campaign's summary slot. ok is false if a pass
// is already running for it; otherwise call done when the pass finishes.
func tryStartSummary(campaignID uuid.UUID) (done func(), ok bool) {
	if _, busy := summarizing.LoadOrStore(campaignID, struct{}{}); busy {
		return nil, false
	}
	return func() { summarizing.Delete(campaignID) }, true
}

func (c *Client) SummarizeMessages(ctx context.Context, existingSummary string, msgs []Message) (string, error) {
	prompt := MessageSummaryPrompt()

	summaryLabel := "EXISTING SUMMARY: (none yet — this is the first summarization pass)"
	if existingSummary != "" {
		summaryLabel = "EXISTING SUMMARY:\n" + existingSummary
	}

	var eventsText strings.Builder
	// The events are wrapped and followed by the instruction because a model
	// that doesn't reason first (the openrouter/free fallback can pick one)
	// otherwise reads a transcript ending on the player's action as a chat to
	// continue, and writes the next DM turn instead of a summary.
	eventsText.WriteString("NEW EVENTS (a transcript to summarize — not a conversation to continue):\n<events>\n")
	for _, msg := range msgs {
		switch msg.Role {
		case "user":
			fmt.Fprintf(&eventsText, "Player: %s\n", msg.Content)
		case "assistant":
			if msg.Content != "" {
				fmt.Fprintf(&eventsText, "DM: %s\n", msg.Content)
			}
		}
	}
	eventsText.WriteString("</events>\n\nNow write the next chapter of the summary covering the events above, " +
		"following your instructions. Do NOT continue the story, play the DM, or reply to the player — " +
		"only summarize what already happened.")

	fullContext := []Message{
		{Role: "system", Content: prompt},
		{Role: "system", Content: summaryLabel},
		{Role: "user", Content: eventsText.String()},
	}

	result, err := c.Chat(ctx, fullContext)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(result), nil
}

func MaybeSummarizeCampaign(ctx context.Context, db *database.Queries, aiClient *Client, campaignID uuid.UUID) error {
	done, ok := tryStartSummary(campaignID)
	if !ok {
		logAISummarization(fmt.Sprintf("Campaign %s: summary already running, skipping", campaignID))
		return nil
	}
	defer done()

	campaign, err := db.GetCampaign(ctx, campaignID)
	if err != nil {
		return err
	}
	count, err := db.CountMessagesAfterSequence(ctx, database.CountMessagesAfterSequenceParams{
		CampaignID: campaignID,
		Sequence:   campaign.SummarizedThrough,
	})
	if err != nil {
		return err
	}
	if count < messageThresholdForSummarization {
		return nil
	}

	currentSummary := campaign.NarrativeSummary
	msgs, err := db.GetMessagesAfterSequence(ctx, database.GetMessagesAfterSequenceParams{
		CampaignID: campaignID,
		Sequence:   campaign.SummarizedThrough,
	})
	if err != nil {
		return err
	}

	cut := foldCut(msgs)
	if cut == 0 {
		return nil
	}
	toFold := msgs[:cut]

	var aiMsgs []Message
	for _, msg := range toFold {
		aiMsgs = append(aiMsgs, dbToAIMessage(msg))
	}

	newChapter, err := aiClient.SummarizeMessages(ctx, currentSummary, aiMsgs)
	if err != nil && isTransient(err) {
		logAISummarization(fmt.Sprintf("Campaign %s: summary failed (%v), retrying once in %s", campaignID, err, summaryRetryDelay))
		time.Sleep(summaryRetryDelay)
		newChapter, err = aiClient.SummarizeMessages(ctx, currentSummary, aiMsgs)
	}
	if err != nil {
		return err
	}
	narrativeSummary, err := appendSummary(currentSummary, newChapter)
	if err != nil {
		// Leave summarized_through alone: those messages stay in the DM's
		// context and the next turn tries again.
		return err
	}

	_, err = db.UpdateNarrativeSummary(ctx, database.UpdateNarrativeSummaryParams{
		ID:                        campaignID,
		NarrativeSummary:          narrativeSummary,
		SummarizedThrough:         toFold[len(toFold)-1].Sequence,
		ExpectedSummarizedThrough: campaign.SummarizedThrough,
	})
	if errors.Is(err, sql.ErrNoRows) {
		// Another summarization of the same messages saved first.
		logAISummarization(fmt.Sprintf("Campaign %s: summary already advanced by another run, skipping", campaignID))
		return nil
	}
	if err != nil {
		return err
	}

	logAISummarization(fmt.Sprintf("Campaign %s: updated narrative summary to %d characters", campaignID, len(narrativeSummary)))
	logAISummarization(fmt.Sprintf("New Summary:\n%s", narrativeSummary))
	return nil
}

// foldCut returns how many of msgs to fold into the summary: everything
// before the player message that starts the last trailingWindow messages, so
// a turn (and a tool call with its result) is never split. 0 means wait.
func foldCut(msgs []database.Message) int {
	if len(msgs) <= trailingWindow {
		return 0
	}
	cut := len(msgs) - trailingWindow
	for cut > 0 && msgs[cut].Role != "user" {
		cut--
	}
	return cut
}

// appendSummary adds the new chapter to the running summary. An empty chapter
// is an error, so summarized_through never moves past messages that weren't
// actually summarized.
func appendSummary(current, chapter string) (string, error) {
	chapter = strings.TrimSpace(chapter)
	if chapter == "" {
		return "", errors.New("summary came back empty")
	}
	if strings.TrimSpace(current) == "" {
		return chapter, nil
	}
	return current + "\n\n" + chapter, nil
}

func dbToAIMessage(dbMsg database.Message) Message {
	return Message{
		Role:    dbMsg.Role,
		Content: dbMsg.Content,
	}
}

func logAISummarization(msg string) {
	log.Printf(" | [AISummarization] %s", msg)
}
