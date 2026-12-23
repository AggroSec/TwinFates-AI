package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/AggroSec/dm-ai-backend/internal/database"
	"github.com/AggroSec/dm-ai-backend/internal/game"
	"github.com/google/uuid"
)

// errNotFound covers both "doesn't exist" and "not yours", so responses
// never reveal whether someone else's ID is real.
var errNotFound = errors.New("not found")

func userIDFromRequest(r *http.Request) (uuid.UUID, error) {
	userID, ok := r.Context().Value("userID").(string)
	if !ok {
		return uuid.Nil, errors.New("no userID in request context")
	}
	return uuid.Parse(userID)
}

// respondAuthzError maps errNotFound to 404 and anything else to 500.
func respondAuthzError(w http.ResponseWriter, err error) {
	if errors.Is(err, errNotFound) {
		respondError(w, http.StatusNotFound, "not found")
		return
	}
	respondError(w, http.StatusInternalServerError, "internal server error")
}

func notFoundOr(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound
	}
	return err
}

func (s *Server) authorizeCampaign(ctx context.Context, userID, campaignID uuid.UUID) (database.Campaign, error) {
	campaign, err := s.db.GetCampaign(ctx, campaignID)
	if err != nil {
		return database.Campaign{}, notFoundOr(err)
	}
	if campaign.OwnerID != userID {
		return database.Campaign{}, errNotFound
	}
	return campaign, nil
}

func (s *Server) authorizeCharacter(ctx context.Context, userID, characterID uuid.UUID) error {
	_, err := s.db.ValidateCharacterOwnership(ctx, database.ValidateCharacterOwnershipParams{
		ID:     characterID,
		UserID: userID,
	})
	return notFoundOr(err)
}

func (s *Server) authorizeCombat(ctx context.Context, userID, combatID uuid.UUID) (game.CombatSession, error) {
	session, err := game.GetActiveCombatSession(ctx, s.db, combatID)
	if err != nil {
		return game.CombatSession{}, notFoundOr(err)
	}
	// sessions created via internal endpoints have no campaign, so no player owns them
	if session.CampaignID == uuid.Nil {
		return game.CombatSession{}, errNotFound
	}
	if _, err := s.authorizeCampaign(ctx, userID, session.CampaignID); err != nil {
		return game.CombatSession{}, err
	}
	return session, nil
}

// authorizeAction checks that the campaign is the caller's, the character is in
// that campaign's party, and any combat session belongs to that campaign.
func (s *Server) authorizeAction(ctx context.Context, userID uuid.UUID, req actionRequest) error {
	campaign, err := s.authorizeCampaign(ctx, userID, req.CampaignID)
	if err != nil {
		return err
	}

	var party []game.PartyMember
	if err := json.Unmarshal(campaign.Party, &party); err != nil {
		return fmt.Errorf("failed to unmarshal campaign party: %w", err)
	}
	if !game.PartyContains(party, req.CharacterID) {
		return errNotFound
	}
	// also require the caller to own the character, so a future shared party
	// can't be used to act as someone else's character
	if err := s.authorizeCharacter(ctx, userID, req.CharacterID); err != nil {
		return err
	}

	if req.CombatID != nil {
		session, err := s.authorizeCombat(ctx, userID, *req.CombatID)
		if err != nil {
			return err
		}
		if session.CampaignID != req.CampaignID {
			return errNotFound
		}
	}
	return nil
}
