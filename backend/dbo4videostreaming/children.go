package dbo4videostreaming

import (
	"errors"
	"fmt"
	"time"

	"github.com/sneat-co/videostreaming/backend/const4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

// KeyEnvelope is a sealed stream key: the SecretBox envelope, field for
// field. Only Ciphertext depends on the key.
type KeyEnvelope struct {
	Format      int    `json:"format" firestore:"format"`
	RootVersion string `json:"rootVersion" firestore:"rootVersion"`
	Nonce       []byte `json:"nonce" firestore:"nonce"`
	Ciphertext  []byte `json:"ciphertext" firestore:"ciphertext"`
}

// DestinationDbo is …/channels/{channelID}/destinations/{destinationID}.
type DestinationDbo struct {
	Platform        string      `json:"platform" firestore:"platform"`
	Orientation     string      `json:"orientation" firestore:"orientation"`
	Label           string      `json:"label,omitempty" firestore:"label,omitempty"`
	IngestURL       string      `json:"ingestURL" firestore:"ingestURL"`
	KeyLast4        string      `json:"keyLast4,omitempty" firestore:"keyLast4,omitempty"`
	KeyEnvelope     KeyEnvelope `json:"keyEnvelope" firestore:"keyEnvelope"`
	KeyVersion      int         `json:"keyVersion" firestore:"keyVersion"`
	Source          string      `json:"source" firestore:"source"`
	CreatedAt       time.Time   `json:"createdAt" firestore:"createdAt"`
	CreatedByUserID string      `json:"createdByUserID" firestore:"createdByUserID"`
	UpdatedAt       time.Time   `json:"updatedAt" firestore:"updatedAt"`
	UpdatedByUserID string      `json:"updatedByUserID" firestore:"updatedByUserID"`
	LastUsedAt      *time.Time  `json:"lastUsedAt,omitempty" firestore:"lastUsedAt,omitempty"`
	LastUsedShowID  string      `json:"lastUsedShowID,omitempty" firestore:"lastUsedShowID,omitempty"`
}

// Validate checks the model limits of a destination.
func (d *DestinationDbo) Validate() error {
	if d.Platform == "" {
		return errors.New("destination: platform required")
	}
	if err := dto4videostreaming.ValidateOrientation(d.Orientation); err != nil {
		return fmt.Errorf("destination: %w", err)
	}
	if err := dto4videostreaming.ValidateText("label", d.Label, const4videostreaming.MaxLabelRunes); err != nil {
		return fmt.Errorf("destination: %w", err)
	}
	if err := dto4videostreaming.ValidateIngestURL(d.IngestURL); err != nil {
		return fmt.Errorf("destination: %w", err)
	}
	if len(d.KeyLast4) != 0 && len(d.KeyLast4) != 4 {
		return errors.New("destination: keyLast4 is 4 characters or empty")
	}
	if d.KeyVersion < 1 || len(d.KeyEnvelope.Ciphertext) == 0 || len(d.KeyEnvelope.Nonce) == 0 || d.KeyEnvelope.RootVersion == "" {
		return errors.New("destination: a sealed key with version >= 1 is required")
	}
	if d.Source != const4videostreaming.SourcePasted {
		return fmt.Errorf("destination: source %q", d.Source)
	}
	return validateAudit(d.CreatedAt, d.CreatedByUserID, d.UpdatedAt, d.UpdatedByUserID)
}

// BackgroundDbo is …/channels/{channelID}/backgrounds/{backgroundID}: a
// reference to a shared media asset, never bytes.
type BackgroundDbo struct {
	Title   string `json:"title" firestore:"title"`
	MediaID string `json:"mediaID" firestore:"mediaID"`
	Width   int    `json:"width" firestore:"width"`
	Height  int    `json:"height" firestore:"height"`
	// Focus is reserved for a future focal-crop variant (approved field, not
	// used by the cover-cropped stream-landscape / stream-portrait variants).
	Focus           *dto4videostreaming.Focus `json:"focus,omitempty" firestore:"focus,omitempty"`
	CreatedAt       time.Time                 `json:"createdAt" firestore:"createdAt"`
	CreatedByUserID string                    `json:"createdByUserID" firestore:"createdByUserID"`
}

// Validate checks the model limits of a background.
func (b *BackgroundDbo) Validate() error {
	if b.Title == "" {
		return errors.New("background: title required")
	}
	if err := dto4videostreaming.ValidateText("title", b.Title, const4videostreaming.MaxTitleRunes); err != nil {
		return fmt.Errorf("background: %w", err)
	}
	if b.MediaID == "" || len(b.MediaID) > const4videostreaming.MaxMediaIDBytes {
		return errors.New("background: mediaID required")
	}
	if err := ValidateImageSize(b.Width, b.Height); err != nil {
		return fmt.Errorf("background: %w", err)
	}
	if b.Focus != nil {
		if err := b.Focus.Validate(); err != nil {
			return fmt.Errorf("background: %w", err)
		}
	}
	if b.CreatedAt.IsZero() || b.CreatedByUserID == "" {
		return errors.New("background: created time and user are required")
	}
	return nil
}

// ValidateImageSize enforces the background pixel limits: at least
// 1920x1080 landscape-shaped or 1080x1920 portrait-shaped (short side >=
// 1080, long side >= 1920) and at most 4096 on the long side.
func ValidateImageSize(width, height int) error {
	short, long := min(width, height), max(width, height)
	if short < const4videostreaming.MinShortSidePixels || long < const4videostreaming.MinLongSidePixels {
		return fmt.Errorf("image %dx%d is smaller than 1920x1080 / 1080x1920", width, height)
	}
	if long > const4videostreaming.MaxLongSidePixels {
		return fmt.Errorf("image %dx%d is larger than 4096 on the long side", width, height)
	}
	return nil
}

// EventDbo is one append-only audit row …/channels/{channelID}/streamEvents/{eventID}.
// It carries IDs and keyLast4 only, never key material.
type EventDbo struct {
	Action        string    `json:"action" firestore:"action"`
	ByUserID      string    `json:"byUserID" firestore:"byUserID"`
	At            time.Time `json:"at" firestore:"at"`
	ExpiresAt     time.Time `json:"expiresAt" firestore:"expiresAt"`
	DestinationID string    `json:"destinationID,omitempty" firestore:"destinationID,omitempty"`
	KeyLast4      string    `json:"keyLast4,omitempty" firestore:"keyLast4,omitempty"`
	KeyVersion    int       `json:"keyVersion,omitempty" firestore:"keyVersion,omitempty"`
	BackgroundID  string    `json:"backgroundID,omitempty" firestore:"backgroundID,omitempty"`
	SpaceID       string    `json:"spaceID,omitempty" firestore:"spaceID,omitempty"`
	ShowID        string    `json:"showID,omitempty" firestore:"showID,omitempty"`
	UserID        string    `json:"userID,omitempty" firestore:"userID,omitempty"` // owner_added / owner_removed
	Reason        string    `json:"reason,omitempty" firestore:"reason,omitempty"` // owner_added / owner_removed
}

var actions = []string{
	const4videostreaming.ActionVerified, const4videostreaming.ActionOwnerAdded, const4videostreaming.ActionOwnerRemoved,
	const4videostreaming.ActionSpaceLinked, const4videostreaming.ActionSpaceUnlinked,
	const4videostreaming.ActionKeySaved, const4videostreaming.ActionKeyReplaced, const4videostreaming.ActionKeyForgotten,
	const4videostreaming.ActionKeyUsed, const4videostreaming.ActionKeyOpenFailed,
	const4videostreaming.ActionBackgroundAdded, const4videostreaming.ActionBackgroundDeleted,
	const4videostreaming.ActionDefaultChanged,
}

// NewEvent returns an audit row at now, expiring after the audit TTL.
func NewEvent(action, byUserID string, now time.Time) *EventDbo {
	return &EventDbo{Action: action, ByUserID: byUserID, At: now, ExpiresAt: now.Add(const4videostreaming.AuditTTL)}
}

// Validate checks the action and the TTL.
func (e *EventDbo) Validate() error {
	known := false
	for _, a := range actions {
		known = known || a == e.Action
	}
	if !known {
		return fmt.Errorf("event: action %q", e.Action)
	}
	if e.ByUserID == "" || e.At.IsZero() || !e.ExpiresAt.Equal(e.At.Add(const4videostreaming.AuditTTL)) {
		return errors.New("event: user, time and a 400-day expiry are required")
	}
	return nil
}
