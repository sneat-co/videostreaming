package dbo4videostreaming

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Discount claim kinds, rails and statuses.
const (
	DiscountKindVoucher = "voucher"
	DiscountKindCode    = "code"

	DiscountRailDirect = "direct"
	DiscountRailHosted = "hosted"

	DiscountStatusReserved = "reserved"
	DiscountStatusConsumed = "consumed"
	DiscountStatusReleased = "released"
)

var discountProductID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// RetainedClaims keeps the claims a deleted or unverified channel must still
// carry: every status except released (a reserved claim stays until it is
// consumed or released, whatever its expiresAt, because a late payment can
// still settle it). Nil when none.
func RetainedClaims(claims map[string]DiscountClaim) map[string]DiscountClaim {
	var kept map[string]DiscountClaim
	for productID, cl := range claims {
		if cl.Status == DiscountStatusReleased {
			continue
		}
		if kept == nil {
			kept = map[string]DiscountClaim{}
		}
		kept[productID] = cl
	}
	return kept
}

// ValidateDiscountProductID checks a firstDiscounts map key (a product ID),
// which is also a Firestore field-path segment.
func ValidateDiscountProductID(productID string) error {
	if !discountProductID.MatchString(productID) || strings.HasPrefix(productID, "__") && strings.HasSuffix(productID, "__") {
		return fmt.Errorf("discount: product ID %q (1-64 of letters, digits, _ and -)", productID)
	}
	return nil
}

// DiscountChannel names the channel a claim was made for.
type DiscountChannel struct {
	Platform  string `json:"platform" firestore:"platform"`
	ChannelID string `json:"channelID" firestore:"channelID"`
}

// DiscountClaim is the shared first-purchase discount claim object, with the
// same field names wherever it is stored.
type DiscountClaim struct {
	Kind           string          `json:"kind" firestore:"kind"` // "voucher" | "code"
	CodeID         string          `json:"codeID" firestore:"codeID"`
	ReferrerUserID string          `json:"referrerUserID" firestore:"referrerUserID"`
	PayerUserID    string          `json:"payerUserID" firestore:"payerUserID"`
	Channel        DiscountChannel `json:"channel" firestore:"channel"`
	SpaceID        string          `json:"spaceID" firestore:"spaceID"`
	AmountOffMinor int64           `json:"amountOffMinor" firestore:"amountOffMinor"`
	ListMinor      int64           `json:"listMinor" firestore:"listMinor"`
	PaidMinor      int64           `json:"paidMinor" firestore:"paidMinor"`
	Units          int             `json:"units" firestore:"units"`
	Rail           string          `json:"rail" firestore:"rail"` // "direct" | "hosted"
	ChargeRef      string          `json:"chargeRef" firestore:"chargeRef"`
	Status         string          `json:"status" firestore:"status"` // "reserved" | "consumed" | "released"
	ReservedAt     time.Time       `json:"reservedAt" firestore:"reservedAt"`
	ExpiresAt      time.Time       `json:"expiresAt" firestore:"expiresAt"`
	ConsumedAt     *time.Time      `json:"consumedAt,omitempty" firestore:"consumedAt,omitempty"`
	ReleasedAt     *time.Time      `json:"releasedAt,omitempty" firestore:"releasedAt,omitempty"`
}

// IsLive reports a consumed claim, or a reserved one that has not expired at
// now. Anything else counts as free.
func (c DiscountClaim) IsLive(now time.Time) bool {
	switch c.Status {
	case DiscountStatusConsumed:
		return true
	case DiscountStatusReserved:
		return c.ExpiresAt.After(now)
	}
	return false
}

// Validate checks the model limits of a claim.
func (c DiscountClaim) Validate() error {
	switch c.Kind {
	case DiscountKindVoucher, DiscountKindCode:
	default:
		return fmt.Errorf("discount: kind %q", c.Kind)
	}
	if c.CodeID == "" || c.PayerUserID == "" {
		return errors.New("discount: codeID and payerUserID are required")
	}
	if c.Channel.Platform == "" || c.Channel.ChannelID == "" {
		return errors.New("discount: channel platform and channelID are required")
	}
	if c.AmountOffMinor <= 0 || c.ListMinor <= 0 || c.PaidMinor < 0 || c.PaidMinor != c.ListMinor-c.AmountOffMinor {
		return errors.New("discount: amounts need paidMinor == listMinor - amountOffMinor, with a positive discount")
	}
	if c.Units < 1 {
		return errors.New("discount: units must be at least 1")
	}
	switch c.Rail {
	case DiscountRailDirect, DiscountRailHosted:
	default:
		return fmt.Errorf("discount: rail %q", c.Rail)
	}
	if c.ReservedAt.IsZero() || c.ExpiresAt.IsZero() {
		return errors.New("discount: reservedAt and expiresAt are required")
	}
	if !c.ExpiresAt.After(c.ReservedAt) {
		return errors.New("discount: expiresAt must be after reservedAt")
	}
	if c.ReferrerUserID != "" && c.ReferrerUserID == c.PayerUserID {
		return errors.New("discount: the payer cannot be the referrer")
	}
	switch c.Status {
	case DiscountStatusReserved:
		if c.ConsumedAt != nil || c.ReleasedAt != nil {
			return errors.New("discount: a reserved claim has no consumedAt or releasedAt")
		}
	case DiscountStatusConsumed:
		if c.ConsumedAt == nil || c.ConsumedAt.IsZero() || c.ReleasedAt != nil {
			return errors.New("discount: a consumed claim needs consumedAt and no releasedAt")
		}
	case DiscountStatusReleased:
		if c.ReleasedAt == nil || c.ReleasedAt.IsZero() || c.ConsumedAt != nil {
			return errors.New("discount: a released claim needs releasedAt and no consumedAt")
		}
	default:
		return fmt.Errorf("discount: status %q", c.Status)
	}
	return nil
}
