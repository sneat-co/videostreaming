package facade4videostreaming

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dal-go/dalgo/dal"
	c "github.com/sneat-co/videostreaming/backend/const4videostreaming"
	d "github.com/sneat-co/videostreaming/backend/dal4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dbo4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

// ParseChannelLocator turns "UC…", "@handle" or a youtube.com channel URL
// (/channel/UC… or /@handle) into the UC… ID or @handle to look up.
func ParseChannelLocator(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if dto4videostreaming.YouTubeChannelID.MatchString(s) {
		return s, nil
	}
	if strings.HasPrefix(s, "@") {
		return validHandle(s)
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", dto4videostreaming.Invalid("channel")
	}
	switch strings.ToLower(u.Hostname()) {
	case "youtube.com", "www.youtube.com", "m.youtube.com":
	default:
		return "", dto4videostreaming.Invalid("channel: a youtube.com address")
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch {
	case len(parts) >= 2 && parts[0] == "channel" && dto4videostreaming.YouTubeChannelID.MatchString(parts[1]):
		return parts[1], nil
	case strings.HasPrefix(parts[0], "@"):
		return validHandle(parts[0])
	}
	return "", dto4videostreaming.Invalid("channel: /channel/UC… or /@handle")
}

func validHandle(h string) (string, error) {
	if len(h) < 2 || len(h) > c.MaxHandleBytes || strings.ContainsAny(h, "/?,#:& ") {
		return "", dto4videostreaming.Invalid("channel: handle")
	}
	return h, nil
}

// lookup asks YouTube for a channel and checks the answer.
func (f *Facade) lookup(ctx context.Context, idOrHandle string) (YouTubeChannel, error) {
	if f.o.YouTube == nil {
		return YouTubeChannel{}, unavailable(errNoYouTube)
	}
	ch, err := f.o.YouTube.LookupChannel(ctx, idOrHandle)
	if errors.Is(err, ErrYouTubeChannelNotFound) {
		return ch, dto4videostreaming.ErrChannelNotFound
	}
	if err != nil {
		return ch, errors.Join(dto4videostreaming.ErrYouTubeUnavailable, err)
	}
	if !dto4videostreaming.YouTubeChannelID.MatchString(ch.ID) || strings.HasPrefix(idOrHandle, "UC") && ch.ID != idOrHandle {
		return ch, dto4videostreaming.ErrYouTubeUnavailable
	}
	return ch, nil
}

// refreshSnippet copies the public title and handle (bounded) onto the record.
func refreshSnippet(ch *dbo4videostreaming.ChannelDbo, yt YouTubeChannel) {
	ch.Title = truncateRunes(strings.TrimSpace(yt.Title), 100)
	if ch.Title == "" {
		ch.Title = yt.ID
	}
	ch.Handle = ""
	if h := strings.TrimSpace(yt.Handle); h != "" && len(h) <= c.MaxHandleBytes {
		if !strings.HasPrefix(h, "@") {
			h = "@" + h
		}
		ch.Handle = h
	}
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// ClaimChannel starts (or repeats) the caller's description-code claim on a
// channel. A pending claim never blocks anyone: each user has their own code
// and the first to verify wins. A verified channel refuses new claims
// (ErrAlreadyVerified): its owners add others.
func (f *Facade) ClaimChannel(ctx context.Context, userID string, req dto4videostreaming.ClaimChannelRequest) (dto4videostreaming.ClaimView, error) {
	var view dto4videostreaming.ClaimView
	if err := validUser(userID); err != nil {
		return view, err
	}
	if err := req.Validate(); err != nil {
		return view, err
	}
	locator, err := ParseChannelLocator(req.Channel)
	if err != nil {
		return view, err
	}
	yt, err := f.lookup(ctx, locator)
	if err != nil {
		return view, err
	}
	ref := youtubeRef(yt.ID)
	err = f.readwrite(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		now := f.now()
		rec, ch, err := getChannel(ctx, tx, ref)
		switch {
		case errors.Is(err, dto4videostreaming.ErrChannelNotFound):
			*ch = dbo4videostreaming.ChannelDbo{
				Platform:          c.PlatformYouTube,
				Verification:      dbo4videostreaming.Verification{Status: c.VerificationPending, Method: c.VerifyByDescriptionCode},
				DefaultBackground: dto4videostreaming.BackgroundChoice{Preset: c.DefaultPresetID},
				CreatedAt:         now, CreatedByUserID: userID,
			}
		case err != nil:
			return err
		case ch.IsVerified():
			return dto4videostreaming.ErrAlreadyVerified
		}
		claim := f.addClaim(ch, userID, now)
		refreshSnippet(ch, yt)
		touch(ch, userID, now)
		ch.SyncIndexes()
		if err := tx.Set(ctx, rec); err != nil {
			return unavailable(err)
		}
		view = dto4videostreaming.ClaimView{Platform: ref.Platform, ChannelID: ref.ChannelID, Title: ch.Title, Handle: ch.Handle, Code: claim.Code, ExpiresAt: claim.ExpiresAt}
		return nil
	})
	return view, err
}

// addClaim drops expired claims, keeps the caller's live code (a repeat
// claim shows the same code) or adds a new one, evicting the oldest claim
// when full, and sets the record's TTL to the newest expiry.
func (f *Facade) addClaim(ch *dbo4videostreaming.ChannelDbo, userID string, now time.Time) dbo4videostreaming.Claim {
	claims := map[string]dbo4videostreaming.Claim{}
	for uid, cl := range ch.Verification.Claims {
		if cl.ExpiresAt.After(now) {
			claims[uid] = cl
		}
	}
	claim, ok := claims[userID]
	if !ok {
		for len(claims) >= c.MaxPendingClaims {
			oldest := ""
			for uid, cl := range claims {
				if oldest == "" || cl.ExpiresAt.Before(claims[oldest].ExpiresAt) {
					oldest = uid
				}
			}
			delete(claims, oldest)
		}
		claim = dbo4videostreaming.Claim{Code: f.newCode(), ExpiresAt: now.Add(c.ClaimTTL)}
		claims[userID] = claim
	}
	ch.Verification.Claims = claims
	var latest time.Time
	for _, cl := range claims {
		if cl.ExpiresAt.After(latest) {
			latest = cl.ExpiresAt
		}
	}
	ch.ExpiresAt = &latest
	return claim
}

// VerifyChannel checks that the caller's code is in the channel's public
// description (YouTube channels.list, 1 quota unit) and, if so, makes the
// caller its first owner. The first verifier wins.
func (f *Facade) VerifyChannel(ctx context.Context, userID string, req dto4videostreaming.ChannelRequest) (dto4videostreaming.ChannelView, error) {
	var view dto4videostreaming.ChannelView
	if err := validUser(userID); err != nil {
		return view, err
	}
	if err := req.Validate(); err != nil {
		return view, err
	}
	ref := youtubeRef(req.ChannelID)
	db, err := f.database(ctx)
	if err != nil {
		return view, err
	}
	_, ch, err := getChannel(ctx, db, ref)
	if err != nil {
		return view, err
	}
	claim, err := liveClaim(ch, userID, f.now())
	if err != nil {
		return view, err
	}
	yt, err := f.lookup(ctx, ref.ChannelID)
	if err != nil {
		return view, err
	}
	if !strings.Contains(yt.Description, claim.Code) {
		return view, dto4videostreaming.ErrCodeNotInChannel
	}
	err = db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		now := f.now()
		rec, ch, err := getChannel(ctx, tx, ref)
		if err != nil {
			return err
		}
		current, err := liveClaim(ch, userID, now)
		if err != nil {
			return err
		}
		if current.Code != claim.Code {
			return dto4videostreaming.ErrClaimExpired
		}
		ch.Verification = dbo4videostreaming.Verification{
			Status: c.VerificationVerified, Method: c.VerifyByDescriptionCode,
			VerifiedAt: &now, VerifiedByUserID: userID,
		}
		ch.ExpiresAt = nil
		ch.OwnerUserIDs = []string{userID}
		refreshSnippet(ch, yt)
		touch(ch, userID, now)
		ch.SyncIndexes()
		if err := tx.Set(ctx, rec); err != nil {
			return unavailable(err)
		}
		return f.insertEvent(ctx, tx, ref, dbo4videostreaming.NewEvent(c.ActionVerified, userID, now))
	})
	if err != nil {
		return view, err
	}
	return f.GetChannel(ctx, userID, req)
}

// liveClaim is the caller's unexpired claim on a pending channel.
func liveClaim(ch *dbo4videostreaming.ChannelDbo, userID string, now time.Time) (dbo4videostreaming.Claim, error) {
	if ch.IsVerified() {
		return dbo4videostreaming.Claim{}, dto4videostreaming.ErrAlreadyVerified
	}
	claim, ok := ch.Verification.Claims[userID]
	if !ok {
		return claim, dto4videostreaming.ErrClaimNotFound
	}
	if !claim.ExpiresAt.After(now) {
		return claim, dto4videostreaming.ErrClaimExpired
	}
	return claim, nil
}

// GetChannel is the full channel for one of its owners: destinations
// (never key material), backgrounds, presets, defaults and linked Spaces.
func (f *Facade) GetChannel(ctx context.Context, userID string, req dto4videostreaming.ChannelRequest) (dto4videostreaming.ChannelView, error) {
	var view dto4videostreaming.ChannelView
	if err := validUser(userID); err != nil {
		return view, err
	}
	if err := req.Validate(); err != nil {
		return view, err
	}
	ref := youtubeRef(req.ChannelID)
	db, err := f.database(ctx)
	if err != nil {
		return view, err
	}
	_, ch, err := ownedChannel(ctx, db, userID, ref)
	if err != nil {
		return view, err
	}
	dests, bgs, err := f.readChildren(ctx, db, ref)
	if err != nil {
		return view, err
	}
	view = dto4videostreaming.ChannelView{
		Platform: ref.Platform, ChannelID: ref.ChannelID, Title: ch.Title, Handle: ch.Handle,
		Status: ch.Verification.Status, VerifiedAt: ch.Verification.VerifiedAt,
		OwnerUserIDs: ch.OwnerUserIDs, Spaces: []dto4videostreaming.LinkedSpace{},
		Destinations: make([]dto4videostreaming.DestinationView, 0, len(dests)),
		Backgrounds:  f.backgroundOptions(ref, bgs), Presets: presetOptions(),
		Default: ch.DefaultBackground, VerticalByDefault: ch.VerticalByDefault,
		DefaultDestinations: ch.DefaultDestinationIDs,
	}
	for _, spaceID := range ch.SpaceIDs {
		link := ch.Spaces[spaceID]
		view.Spaces = append(view.Spaces, dto4videostreaming.LinkedSpace{SpaceID: spaceID, LinkedAt: link.LinkedAt, LinkedByUserID: link.LinkedByUserID})
	}
	for _, dest := range dests {
		view.Destinations = append(view.Destinations, destinationView(dest.id, dest.dbo))
	}
	return view, nil
}

// ListMyChannels lists the channels the caller owns and the caller's own
// live claims (with their codes), owned first, each by title.
func (f *Facade) ListMyChannels(ctx context.Context, userID string) ([]dto4videostreaming.ChannelSummary, error) {
	if err := validUser(userID); err != nil {
		return nil, err
	}
	db, err := f.database(ctx)
	if err != nil {
		return nil, err
	}
	owned, err := queryAll(ctx, db, d.SelectChannelsWhereContains(c.PlatformYouTube, "ownerUserIDs", userID))
	if err != nil {
		return nil, err
	}
	claimed, err := queryAll(ctx, db, d.SelectChannelsWhereContains(c.PlatformYouTube, "claimantUserIDs", userID))
	if err != nil {
		return nil, err
	}
	now := f.now()
	out := []dto4videostreaming.ChannelSummary{}
	for _, rec := range owned {
		ch := rec.Data().(*dbo4videostreaming.ChannelDbo)
		if ch.IsOwner(userID) {
			out = append(out, dto4videostreaming.ChannelSummary{Platform: c.PlatformYouTube, ChannelID: rec.Key().ID.(string), Title: ch.Title, Handle: ch.Handle, Status: ch.Verification.Status})
		}
	}
	sortSummaries(out)
	pending := []dto4videostreaming.ChannelSummary{}
	for _, rec := range claimed {
		ch := rec.Data().(*dbo4videostreaming.ChannelDbo)
		claim, err := liveClaim(ch, userID, now)
		if err != nil {
			continue
		}
		id := rec.Key().ID.(string)
		pending = append(pending, dto4videostreaming.ChannelSummary{
			Platform: c.PlatformYouTube, ChannelID: id, Title: ch.Title, Handle: ch.Handle, Status: c.VerificationPending,
			Claim: &dto4videostreaming.ClaimView{Platform: c.PlatformYouTube, ChannelID: id, Title: ch.Title, Handle: ch.Handle, Code: claim.Code, ExpiresAt: claim.ExpiresAt},
		})
	}
	sortSummaries(pending)
	return append(out, pending...), nil
}

func sortSummaries(s []dto4videostreaming.ChannelSummary) {
	slices.SortFunc(s, func(a, b dto4videostreaming.ChannelSummary) int {
		return strings.Compare(strings.ToLower(a.Title)+a.ChannelID, strings.ToLower(b.Title)+b.ChannelID)
	})
}

// AddOwner adds a co-owner (at most 5). The caller must be an owner.
func (f *Facade) AddOwner(ctx context.Context, userID string, req dto4videostreaming.OwnerRequest) error {
	return f.changeOwners(ctx, userID, req, true)
}

// RemoveOwner removes an owner (also the caller); the last owner stays
// (ErrLastOwner): delete the channel instead.
func (f *Facade) RemoveOwner(ctx context.Context, userID string, req dto4videostreaming.OwnerRequest) error {
	return f.changeOwners(ctx, userID, req, false)
}

func (f *Facade) changeOwners(ctx context.Context, userID string, req dto4videostreaming.OwnerRequest, add bool) error {
	if err := validUser(userID); err != nil {
		return err
	}
	if err := req.Validate(); err != nil {
		return err
	}
	ref := youtubeRef(req.ChannelID)
	return f.readwrite(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		now := f.now()
		rec, ch, err := ownedChannel(ctx, tx, userID, ref)
		if err != nil {
			return err
		}
		has := slices.Contains(ch.OwnerUserIDs, req.UserID)
		action := c.ActionOwnerAdded
		switch {
		case add && has, !add && !has:
			return nil // already so
		case add && len(ch.OwnerUserIDs) >= c.MaxOwners:
			return dto4videostreaming.ErrLimitReached
		case add:
			ch.OwnerUserIDs = append(slices.Clone(ch.OwnerUserIDs), req.UserID)
		case len(ch.OwnerUserIDs) == 1:
			return dto4videostreaming.ErrLastOwner
		default:
			action = c.ActionOwnerRemoved
			ch.OwnerUserIDs = slices.DeleteFunc(slices.Clone(ch.OwnerUserIDs), func(id string) bool { return id == req.UserID })
		}
		touch(ch, userID, now)
		if err := tx.Set(ctx, rec); err != nil {
			return unavailable(err)
		}
		ev := dbo4videostreaming.NewEvent(action, userID, now)
		ev.UserID = req.UserID
		return f.insertEvent(ctx, tx, ref, ev)
	})
}
