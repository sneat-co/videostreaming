// Package dbo4videostreaming holds the stored shapes of the approved layout
// ext/videostreaming/platforms/{platform}/channels/{channelID}/… and their
// Validate methods, which carry the model limits (caps, enums, lengths).
package dbo4videostreaming

import (
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/sneat-co/videostreaming/backend/const4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

// Claim is one user's pending description-code claim.
type Claim struct {
	Code      string    `json:"code" firestore:"code"`
	ExpiresAt time.Time `json:"expiresAt" firestore:"expiresAt"`
	// LastCheckedAt is the last YouTube check of this claim (rate limit).
	LastCheckedAt *time.Time `json:"lastCheckedAt,omitempty" firestore:"lastCheckedAt,omitempty"`
}

// Verification is how the channel's ownership was (or is being) proven.
type Verification struct {
	Status           string           `json:"status" firestore:"status"`
	Method           string           `json:"method" firestore:"method"`
	VerifiedAt       *time.Time       `json:"verifiedAt,omitempty" firestore:"verifiedAt,omitempty"`
	VerifiedByUserID string           `json:"verifiedByUserID,omitempty" firestore:"verifiedByUserID,omitempty"`
	Claims           map[string]Claim `json:"claims,omitempty" firestore:"claims,omitempty"` // userID -> live claim (a first or a co-owner proof)
}

// SpaceLink records who linked a Space and when.
type SpaceLink struct {
	LinkedAt       time.Time `json:"linkedAt" firestore:"linkedAt"`
	LinkedByUserID string    `json:"linkedByUserID" firestore:"linkedByUserID"`
}

// ChannelDbo is ext/videostreaming/platforms/{platform}/channels/{channelID}.
//
// Two arrays exist only for array-contains queries: SpaceIDs mirrors the
// keys of Spaces (ListSpaceChannels, Space cleanup) and ClaimantUserIDs the
// keys of Verification.Claims ("my channels"). ExpiresAt is set only while
// the channel is pending, for the Firestore TTL that removes abandoned
// claims; it is cleared on verification.
type ChannelDbo struct {
	Platform              string                                 `json:"platform" firestore:"platform"`
	Title                 string                                 `json:"title" firestore:"title"`
	Handle                string                                 `json:"handle,omitempty" firestore:"handle,omitempty"`
	Verification          Verification                           `json:"verification" firestore:"verification"`
	OwnerUserIDs          []string                               `json:"ownerUserIDs" firestore:"ownerUserIDs"`
	OwnerProofs           map[string]time.Time                   `json:"ownerProofs,omitempty" firestore:"ownerProofs,omitempty"` // owner -> when they proved by description code
	ClaimantUserIDs       []string                               `json:"claimantUserIDs,omitempty" firestore:"claimantUserIDs,omitempty"`
	Spaces                map[string]SpaceLink                   `json:"spaces,omitempty" firestore:"spaces,omitempty"`
	SpaceIDs              []string                               `json:"spaceIDs,omitempty" firestore:"spaceIDs,omitempty"`
	DefaultBackground     dto4videostreaming.BackgroundChoice    `json:"defaultBackground" firestore:"defaultBackground"`
	VerticalByDefault     bool                                   `json:"verticalByDefault" firestore:"verticalByDefault"`
	DefaultDestinationIDs dto4videostreaming.DefaultDestinations `json:"defaultDestinationIDs" firestore:"defaultDestinationIDs"`
	FirstDiscounts        map[string]DiscountClaim               `json:"firstDiscounts,omitempty" firestore:"firstDiscounts,omitempty"` // productID -> the channel's one first-purchase discount claim
	ExpiresAt             *time.Time                             `json:"expiresAt,omitempty" firestore:"expiresAt,omitempty"`
	CreatedAt             time.Time                              `json:"createdAt" firestore:"createdAt"`
	CreatedByUserID       string                                 `json:"createdByUserID" firestore:"createdByUserID"`
	UpdatedAt             time.Time                              `json:"updatedAt" firestore:"updatedAt"`
	UpdatedByUserID       string                                 `json:"updatedByUserID" firestore:"updatedByUserID"`
}

// ChannelTombstone is what a deleted channel that holds first-discount claims
// leaves behind: the document keeps only platform and firstDiscounts, so the
// "one discount per channel, ever" mark survives deletion and a re-claim.
type ChannelTombstone struct {
	Platform       string                   `json:"platform" firestore:"platform"`
	FirstDiscounts map[string]DiscountClaim `json:"firstDiscounts" firestore:"firstDiscounts"`
}

// IsTombstone reports a ChannelTombstone read as a ChannelDbo: no title, no
// verification and no owners (derived from the missing required fields; there
// is no marker field) while claims remain.
func (c *ChannelDbo) IsTombstone() bool {
	return c.Title == "" && c.Verification.Status == "" && len(c.OwnerUserIDs) == 0 && len(c.FirstDiscounts) > 0
}

// IsVerified reports a verified channel.
func (c *ChannelDbo) IsVerified() bool {
	return c.Verification.Status == const4videostreaming.VerificationVerified
}

// IsOwner reports whether userID manages the channel.
func (c *ChannelDbo) IsOwner(userID string) bool {
	return c.IsVerified() && slices.Contains(c.OwnerUserIDs, userID)
}

// SyncIndexes rewrites SpaceIDs and ClaimantUserIDs from their maps, sorted.
func (c *ChannelDbo) SyncIndexes() {
	c.SpaceIDs = sortedKeys(c.Spaces)
	c.ClaimantUserIDs = sortedKeys(c.Verification.Claims)
}

func sortedKeys[V any](m map[string]V) []string {
	if len(m) == 0 {
		return nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// Validate checks the model limits of a channel record.
func (c *ChannelDbo) Validate() error {
	if c.IsTombstone() {
		return c.validateDiscounts()
	}
	if c.Platform != const4videostreaming.PlatformYouTube {
		return fmt.Errorf("channel: platform %q", c.Platform)
	}
	if c.Title == "" || utf8.RuneCountInString(c.Title) > const4videostreaming.MaxChannelTitle {
		return errors.New("channel: title required, at most 100 characters")
	}
	if len(c.Handle) > const4videostreaming.MaxHandleBytes {
		return errors.New("channel: handle too long")
	}
	if c.Verification.Method != const4videostreaming.VerifyByDescriptionCode {
		return fmt.Errorf("channel: verification method %q", c.Verification.Method)
	}
	switch c.Verification.Status {
	case const4videostreaming.VerificationVerified:
		if len(c.OwnerUserIDs) == 0 || c.Verification.VerifiedAt == nil || c.Verification.VerifiedByUserID == "" {
			return errors.New("channel: a verified channel needs an owner and a verification time")
		}
		if c.ExpiresAt != nil {
			return errors.New("channel: a verified channel never expires")
		}
	case const4videostreaming.VerificationPending:
		if len(c.OwnerUserIDs) > 0 || len(c.Spaces) > 0 {
			return errors.New("channel: a pending channel has no owners and no Spaces")
		}
		if c.ExpiresAt == nil && len(RetainedClaims(c.FirstDiscounts)) == 0 { // a channel holding unreleased claims never TTL-expires
			return errors.New("channel: a pending channel needs expiresAt")
		}
	default:
		return fmt.Errorf("channel: verification status %q", c.Verification.Status)
	}
	if len(c.OwnerUserIDs) > const4videostreaming.MaxOwners {
		return fmt.Errorf("channel: at most %d owners", const4videostreaming.MaxOwners)
	}
	if len(c.Verification.Claims) > const4videostreaming.MaxPendingClaims {
		return fmt.Errorf("channel: at most %d pending claims", const4videostreaming.MaxPendingClaims)
	}
	for userID := range c.OwnerProofs {
		if !slices.Contains(c.OwnerUserIDs, userID) {
			return errors.New("channel: an owner proof for a non-owner")
		}
	}
	for userID, claim := range c.Verification.Claims {
		if userID == "" || claim.Code == "" || claim.ExpiresAt.IsZero() {
			return errors.New("channel: a claim needs a user, a code and an expiry")
		}
	}
	if len(c.Spaces) > const4videostreaming.MaxLinkedSpaces {
		return fmt.Errorf("channel: at most %d linked Spaces", const4videostreaming.MaxLinkedSpaces)
	}
	if !slices.Equal(c.SpaceIDs, sortedKeys(c.Spaces)) || !slices.Equal(c.ClaimantUserIDs, sortedKeys(c.Verification.Claims)) {
		return errors.New("channel: spaceIDs/claimantUserIDs out of sync with their maps")
	}
	if err := ValidateBackgroundRef(c.DefaultBackground); err != nil {
		return fmt.Errorf("channel: defaultBackground: %w", err)
	}
	if len(c.DefaultDestinationIDs.Landscape) > const4videostreaming.MaxLandscapeTargets {
		return errors.New("channel: too many default landscape destinations")
	}
	if c.VerticalByDefault && c.DefaultDestinationIDs.Portrait == "" {
		return errors.New("channel: verticalByDefault needs a portrait destination")
	}
	if err := c.validateDiscounts(); err != nil {
		return err
	}
	return validateAudit(c.CreatedAt, c.CreatedByUserID, c.UpdatedAt, c.UpdatedByUserID)
}

func (c *ChannelDbo) validateDiscounts() error {
	if c.Platform != const4videostreaming.PlatformYouTube {
		return fmt.Errorf("channel: platform %q", c.Platform)
	}
	for productID, claim := range c.FirstDiscounts {
		if err := ValidateDiscountProductID(productID); err != nil {
			return fmt.Errorf("channel: %w", err)
		}
		if err := claim.Validate(); err != nil {
			return fmt.Errorf("channel: firstDiscounts[%s]: %w", productID, err)
		}
		if claim.Channel.Platform != c.Platform {
			return fmt.Errorf("channel: firstDiscounts[%s]: claim names another platform", productID)
		}
	}
	return nil
}

// ValidateBackgroundRef requires exactly one of preset (a known one) and
// backgroundID.
func ValidateBackgroundRef(ref dto4videostreaming.BackgroundChoice) error {
	switch {
	case ref.Preset != "" && ref.BackgroundID != "", ref.IsEmpty():
		return errors.New("exactly one of preset and backgroundID")
	case ref.Preset != "":
		if _, ok := const4videostreaming.PresetByID(ref.Preset); !ok {
			return fmt.Errorf("unknown preset %q", ref.Preset)
		}
	}
	return nil
}

func validateAudit(createdAt time.Time, createdBy string, updatedAt time.Time, updatedBy string) error {
	if createdAt.IsZero() || createdBy == "" || updatedAt.IsZero() || updatedBy == "" {
		return errors.New("created/updated time and user are required")
	}
	return nil
}
