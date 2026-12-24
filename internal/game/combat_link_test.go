package game

import (
	"testing"

	"github.com/google/uuid"
)

func TestCampaignLink(t *testing.T) {
	if got := campaignLink(nil); got.Valid {
		t.Fatalf("nil campaign should store NULL, got %+v", got)
	}
	id := uuid.New()
	got := campaignLink(&id)
	if !got.Valid || got.UUID != id {
		t.Fatalf("campaign %v should be stored, got %+v", id, got)
	}
}
