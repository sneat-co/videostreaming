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

// UserLocatorPrefix marks a legacy YouTube username locator ("user:name"),
// looked up with channels.list forUsername.
const UserLocatorPrefix = "user:"

// ParseChannelLocator turns "UC…", "@handle" or a youtube.com channel URL
// (/channel/UC…, /@handle, legacy /c/name read as @name, legacy /user/name)
// into the UC… ID, @handle or "user:name" to look up.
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
	case len(parts) >= 2 && parts[0] == "c": // legacy custom URL: usually the handle
		return validHandle("@" + parts[1])
	case len(parts) >= 2 && parts[0] == "user": // legacy username
		if _, err := validHandle("@" + parts[1]); err != nil {
			return "", err
		}
		return UserLocatorPrefix + parts[1], nil
	}
	return "", dto4videostreaming.Invalid("channel: /channel/UC…, /@handle, /c/… or /user/…")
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
		return YouTubeChannel{}, unavailableBy(dto4videostreaming.CauseNotBound, errNoYouTube)
	}
	ch, err := f.o.YouTube.LookupChannel(ctx, idOrHandle)
	if errors.Is(err, ErrYouTubeChannelNotFound) {
		return ch, dto4videostreaming.ErrChannelNotFound
	}
	if err != nil {
		return ch, dto4videostreaming.YouTubeUnavailable(err)
	}
	if !dto4videostreaming.YouTubeChannelID.MatchString(ch.ID) || strings.HasPrefix(idOrHandle, "UC") && ch.ID != idOrHandle {
		return ch, dto4videostreaming.YouTubeUnavailable(errors.New("youtube answered another channel"))
	}
	return ch, nil
}

// refreshSnippet copies the public title and handle (bounded) onto the
// record. Its callers keep the handles index in step (readHandleSync).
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
// and the first to verify wins. On a VERIFIED channel a claim is a co-owner
// proof: verifying it adds the caller as an owner (VerifyChannel). An owner
// gets ErrAlreadyVerified. A repeat claim with a live code answers that code
// without asking YouTube (quota).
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
	db, err := f.database(ctx)
	if err != nil {
		return view, err
	}
	if repeat, ok, err := f.repeatClaim(ctx, db, userID, locator); err != nil || ok {
		return repeat, err
	}
	// Refuse at the per-user cap before spending YouTube quota (rechecked in
	// the transaction). A "user:" locator names its channel only after the
	// lookup, so it may be a repeat of a live claim: the transaction decides
	// (it excludes the resolved channel from the count).
	if !strings.HasPrefix(locator, UserLocatorPrefix) {
		live, err := liveClaimCount(ctx, db, userID, "", f.now())
		if err != nil {
			return view, err
		}
		if live >= c.MaxClaimsPerUser {
			return view, dto4videostreaming.ErrLimitReached
		}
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
			marks := dbo4videostreaming.RetainedClaims(ch.FirstDiscounts) // a tombstone's unreleased claims survive the re-claim
			*ch = dbo4videostreaming.ChannelDbo{
				FirstDiscounts:    marks,
				Platform:          c.PlatformYouTube,
				Verification:      dbo4videostreaming.Verification{Status: c.VerificationPending, Method: c.VerifyByDescriptionCode},
				DefaultBackground: dto4videostreaming.BackgroundChoice{Preset: c.DefaultPresetID},
				CreatedAt:         now, CreatedByUserID: userID,
			}
		case err != nil:
			return err
		case ch.IsOwner(userID):
			return dto4videostreaming.ErrAlreadyVerified
		}
		live, err := liveClaimCount(ctx, tx, userID, ref.ChannelID, now)
		if err != nil {
			return err
		}
		if _, err := liveClaim(ch, userID, now); err != nil && live >= c.MaxClaimsPerUser {
			return dto4videostreaming.ErrLimitReached
		}
		claim, err := f.addClaim(ch, userID, now)
		if err != nil {
			return err
		}
		var handles handleSync
		if !ch.IsVerified() { // a co-owner proof request stamps only the claim
			oldHandle := ch.Handle
			refreshSnippet(ch, yt)
			touch(ch, userID, now)
			// An unverified claim never takes a handle another channel holds.
			if handles, err = readHandleSync(ctx, tx, ref, oldHandle, ch.Handle, false, now); err != nil {
				return err
			}
		}
		ch.SyncIndexes()
		if err := tx.Set(ctx, rec); err != nil {
			return unavailable(err)
		}
		if err := handles.apply(ctx, tx); err != nil {
			return err
		}
		view = claimView(ref, ch, claim)
		return nil
	})
	return view, err
}

func claimView(ref d.ChannelRef, ch *dbo4videostreaming.ChannelDbo, claim dbo4videostreaming.Claim) dto4videostreaming.ClaimView {
	return dto4videostreaming.ClaimView{Platform: ref.Platform, ChannelID: ref.ChannelID, Title: ch.Title, Handle: ch.Handle, Code: claim.Code, ExpiresAt: claim.ExpiresAt}
}

// repeatClaim finds the caller's live claim for a UC… ID or @handle locator
// without a YouTube call.
func (f *Facade) repeatClaim(ctx context.Context, db dal.DB, userID, locator string) (dto4videostreaming.ClaimView, bool, error) {
	now := f.now()
	if dto4videostreaming.YouTubeChannelID.MatchString(locator) {
		ref := youtubeRef(locator)
		_, ch, err := getChannel(ctx, db, ref)
		if errors.Is(err, dto4videostreaming.ErrChannelNotFound) {
			return dto4videostreaming.ClaimView{}, false, nil
		}
		if err != nil {
			return dto4videostreaming.ClaimView{}, false, err
		}
		if claim, err := liveClaim(ch, userID, now); err == nil {
			return claimView(ref, ch, claim), true, nil
		}
		return dto4videostreaming.ClaimView{}, false, nil
	}
	if !strings.HasPrefix(locator, "@") {
		return dto4videostreaming.ClaimView{}, false, nil
	}
	recs, err := queryAll(ctx, db, d.SelectChannelsWhereContains(c.PlatformYouTube, "claimantUserIDs", userID))
	if err != nil {
		return dto4videostreaming.ClaimView{}, false, err
	}
	for _, rec := range recs {
		ch := rec.Data().(*dbo4videostreaming.ChannelDbo)
		if claim, err := liveClaim(ch, userID, now); err == nil && strings.EqualFold(ch.Handle, locator) {
			return claimView(youtubeRef(rec.Key().ID.(string)), ch, claim), true, nil
		}
	}
	return dto4videostreaming.ClaimView{}, false, nil
}

// liveClaims are the unexpired claims of a channel.
func liveClaims(ch *dbo4videostreaming.ChannelDbo, now time.Time) map[string]dbo4videostreaming.Claim {
	claims := map[string]dbo4videostreaming.Claim{}
	for uid, cl := range ch.Verification.Claims {
		if cl.ExpiresAt.After(now) {
			claims[uid] = cl
		}
	}
	return claims
}

// setClaims stores the claims and, on a pending channel, sets the record's
// TTL to the newest expiry (a verified channel never expires).
func setClaims(ch *dbo4videostreaming.ChannelDbo, claims map[string]dbo4videostreaming.Claim) {
	ch.Verification.Claims = claims
	if len(claims) == 0 {
		ch.Verification.Claims = nil
	}
	if ch.IsVerified() || len(dbo4videostreaming.RetainedClaims(ch.FirstDiscounts)) > 0 { // never TTL-expires: the TTL would erase the claims
		ch.ExpiresAt = nil
		return
	}
	var latest time.Time
	for _, cl := range claims {
		if cl.ExpiresAt.After(latest) {
			latest = cl.ExpiresAt
		}
	}
	ch.ExpiresAt = &latest
}

// addClaim drops expired claims and keeps the caller's live code (a repeat
// claim shows the same code) or adds a new one. When the channel's
// MaxPendingClaims slots are full it evicts the oldest claim that was never
// checked and is at least 5 minutes old; a checked claim is never evicted;
// with none evictable it answers ErrLimitReached. Accepted (review r3 R3):
// a checked claim holds its slot for its 15-minute TTL, so filling a
// channel needs 10 accounts each checking every 15 minutes, a targeted and
// costly attack bounded by MaxClaimsPerUser and the API's per-user limiter.
func (f *Facade) addClaim(ch *dbo4videostreaming.ChannelDbo, userID string, now time.Time) (dbo4videostreaming.Claim, error) {
	claims := liveClaims(ch, now)
	claim, ok := claims[userID]
	if !ok {
		if len(claims) >= c.MaxPendingClaims {
			stale := ""
			for uid, cl := range claims { // never checked and at least 5 minutes old
				if cl.LastCheckedAt == nil && !now.Before(cl.ExpiresAt.Add(c.StaleClaimAge-c.ClaimTTL)) &&
					(stale == "" || cl.ExpiresAt.Before(claims[stale].ExpiresAt)) {
					stale = uid
				}
			}
			if stale == "" {
				return claim, dto4videostreaming.ErrLimitReached
			}
			delete(claims, stale)
		}
		claim = dbo4videostreaming.Claim{Code: f.newCode(), ExpiresAt: now.Add(c.ClaimTTL)}
		claims[userID] = claim
	}
	setClaims(ch, claims)
	return claim, nil
}

// VerifyChannel checks that the caller's code is in the channel's public
// description (YouTube channels.list, 1 quota unit; at most one check per
// claim every 10 s, else ErrTooManyRequests). On a pending channel the first
// verifier becomes its first owner. Invariant: a valid proof always gets the
// prover in. On a verified channel it adds the caller as a co-owner
// (owner_added); at the 5-owner cap it first removes the owner whose proof
// is oldest, an owner without a proof counting as oldest of all
// (owner_removed, reason displaced_by_proof).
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
	var claim dbo4videostreaming.Claim
	err = db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		now := f.now()
		rec, ch, err := getChannel(ctx, tx, ref)
		if err != nil {
			return err
		}
		if claim, err = provableClaim(ch, userID, now); err != nil {
			return err
		}
		if claim.LastCheckedAt != nil && now.Sub(*claim.LastCheckedAt) < c.VerifyInterval {
			return dto4videostreaming.ErrTooManyRequests
		}
		claims := liveClaims(ch, now)
		checked := claim
		checked.LastCheckedAt = &now
		claims[userID] = checked
		setClaims(ch, claims)
		ch.SyncIndexes()
		if err := tx.Set(ctx, rec); err != nil {
			return unavailable(err)
		}
		return nil
	})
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
		current, err := provableClaim(ch, userID, now)
		if err != nil {
			return err
		}
		if current.Code != claim.Code {
			return dto4videostreaming.ErrClaimExpired
		}
		claims := liveClaims(ch, now)
		delete(claims, userID)
		events := []*dbo4videostreaming.EventDbo{dbo4videostreaming.NewEvent(c.ActionVerified, userID, now)}
		if ch.IsVerified() {
			added := dbo4videostreaming.NewEvent(c.ActionOwnerAdded, userID, now)
			added.UserID, added.Reason = userID, c.ReasonProof
			events = []*dbo4videostreaming.EventDbo{added}
			if len(ch.OwnerUserIDs) >= c.MaxOwners {
				displaced := oldestProof(ch)
				removeOwner(ch, displaced)
				removed := dbo4videostreaming.NewEvent(c.ActionOwnerRemoved, userID, now)
				removed.UserID, removed.Reason = displaced, c.ReasonDisplacedByProof
				events = append(events, removed)
			}
			ch.OwnerUserIDs = append(slices.Clone(ch.OwnerUserIDs), userID)
		} else {
			ch.Verification.Status = c.VerificationVerified
			ch.Verification.VerifiedAt, ch.Verification.VerifiedByUserID = &now, userID
			ch.OwnerUserIDs = []string{userID}
			ch.OwnerProofs = nil
			ch.CreatedAt, ch.CreatedByUserID = now, userID
		}
		proofs := map[string]time.Time{userID: now}
		for id, at := range ch.OwnerProofs {
			proofs[id] = at
		}
		ch.OwnerProofs = proofs
		setClaims(ch, claims)
		oldHandle := ch.Handle
		refreshSnippet(ch, yt)
		touch(ch, userID, now)
		ch.SyncIndexes()
		// The latest verify wins the handle (overwrite).
		handles, err := readHandleSync(ctx, tx, ref, oldHandle, ch.Handle, true, now)
		if err != nil {
			return err
		}
		if err := tx.Set(ctx, rec); err != nil {
			return unavailable(err)
		}
		if err := handles.apply(ctx, tx); err != nil {
			return err
		}
		for _, ev := range events {
			if err := f.insertEvent(ctx, tx, ref, ev); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return view, err
	}
	return f.GetChannel(ctx, userID, req)
}

// oldestProof is the owner whose proof is oldest; an owner without a proof
// counts as oldest of all, and ties go to the earliest-added owner.
func oldestProof(ch *dbo4videostreaming.ChannelDbo) string {
	oldest := ch.OwnerUserIDs[0]
	for _, id := range ch.OwnerUserIDs[1:] {
		if ch.OwnerProofs[id].Before(ch.OwnerProofs[oldest]) {
			oldest = id
		}
	}
	return oldest
}

// provableClaim is the caller's live claim on a channel they do not own yet.
func provableClaim(ch *dbo4videostreaming.ChannelDbo, userID string, now time.Time) (dbo4videostreaming.Claim, error) {
	if ch.IsOwner(userID) {
		return dbo4videostreaming.Claim{}, dto4videostreaming.ErrAlreadyVerified
	}
	return liveClaim(ch, userID, now)
}

// liveClaim is the caller's unexpired claim.
func liveClaim(ch *dbo4videostreaming.ChannelDbo, userID string, now time.Time) (dbo4videostreaming.Claim, error) {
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
		Backgrounds:  f.backgroundOptions(ref, bgs), Presets: f.presetOptions(),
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
		claim, err := provableClaim(ch, userID, now)
		if err != nil {
			continue
		}
		id := rec.Key().ID.(string)
		pending = append(pending, dto4videostreaming.ChannelSummary{
			Platform: c.PlatformYouTube, ChannelID: id, Title: ch.Title, Handle: ch.Handle, Status: claimStatus(ch),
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

// RemoveOwner removes an owner (also the caller); the last owner stays
// (ErrLastOwner): delete the channel instead. There is no AddOwner in the
// MVP: a description-code proof (VerifyChannel) is the only way in, and a
// removed owner can always prove again.
func (f *Facade) RemoveOwner(ctx context.Context, userID string, req dto4videostreaming.OwnerRequest) error {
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
		switch {
		case !slices.Contains(ch.OwnerUserIDs, req.UserID):
			return nil // already so
		case len(ch.OwnerUserIDs) == 1:
			return dto4videostreaming.ErrLastOwner
		}
		removeOwner(ch, req.UserID)
		touch(ch, userID, now)
		if err := tx.Set(ctx, rec); err != nil {
			return unavailable(err)
		}
		ev := dbo4videostreaming.NewEvent(c.ActionOwnerRemoved, userID, now)
		ev.UserID, ev.Reason = req.UserID, c.ReasonRemovedByOwner
		return f.insertEvent(ctx, tx, ref, ev)
	})
}

// removeOwner drops an owner and their proof.
func removeOwner(ch *dbo4videostreaming.ChannelDbo, userID string) {
	ch.OwnerUserIDs = slices.DeleteFunc(slices.Clone(ch.OwnerUserIDs), func(id string) bool { return id == userID })
	if _, ok := ch.OwnerProofs[userID]; ok {
		proofs := map[string]time.Time{}
		for id, at := range ch.OwnerProofs {
			if id != userID {
				proofs[id] = at
			}
		}
		ch.OwnerProofs = proofs
	}
}

// claimStatus is "pending" for a first claim and "coowner_pending" for a
// proof request on a verified channel.
func claimStatus(ch *dbo4videostreaming.ChannelDbo) string {
	if ch.IsVerified() {
		return c.StatusCoOwnerPending
	}
	return c.VerificationPending
}

// liveClaimCount counts the user's live claims on channels other than except.
func liveClaimCount(ctx context.Context, qe dal.QueryExecutor, userID, except string, now time.Time) (int, error) {
	recs, err := queryAll(ctx, qe, d.SelectChannelsWhereContains(c.PlatformYouTube, "claimantUserIDs", userID))
	if err != nil {
		return 0, err
	}
	live := 0
	for _, r := range recs {
		if r.Key().ID.(string) == except {
			continue
		}
		if _, err := liveClaim(r.Data().(*dbo4videostreaming.ChannelDbo), userID, now); err == nil {
			live++
		}
	}
	return live, nil
}
