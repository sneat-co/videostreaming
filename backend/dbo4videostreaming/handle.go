package dbo4videostreaming

import (
	"errors"
	"strings"
	"time"

	"github.com/sneat-co/videostreaming/backend/const4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

// HandleDbo is ext/videostreaming/platforms/{platform}/handles/{handleLower}:
// the lookup index from a channel's public handle to its channel ID. It is
// written with the channel's snippet (a claim of an unverified channel,
// VerifyChannel) and is a hint only: a reader re-checks the channel.
type HandleDbo struct {
	ChannelID string    `json:"channelID" firestore:"channelID"`
	Handle    string    `json:"handle" firestore:"handle"` // "@TheCreator", YouTube casing
	UpdatedAt time.Time `json:"updatedAt" firestore:"updatedAt"`
}

// Validate checks the model limits of a handle record.
func (h *HandleDbo) Validate() error {
	if !dto4videostreaming.YouTubeChannelID.MatchString(h.ChannelID) {
		return errors.New("handle: channelID")
	}
	if len(h.Handle) < 2 || len(h.Handle) > const4videostreaming.MaxHandleBytes || !strings.HasPrefix(h.Handle, "@") ||
		strings.ContainsAny(h.Handle, "/ ") {
		// "/" would split the document key (handles/{handleLower}).
		return errors.New("handle: an @-prefixed handle of at most 100 bytes, without / or spaces")
	}
	if h.UpdatedAt.IsZero() {
		return errors.New("handle: updatedAt required")
	}
	return nil
}
