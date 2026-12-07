// Package facade4videostreaming is the videostreaming application layer:
// channel claim and verification, owners, linked Spaces, write-only stream
// destinations, backgrounds and the go-live resolution, each change with
// its audit row in the same transaction.
package facade4videostreaming

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	c "github.com/sneat-co/videostreaming/backend/const4videostreaming"
	d "github.com/sneat-co/videostreaming/backend/dal4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dbo4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

// DBProvider returns the host's database for a request.
type DBProvider func(ctx context.Context) (dal.DB, error)

// Options are the host's ports. Each is required by the features that use
// it; a missing one answers ErrUnavailable (cause port_not_bound).
// SpaceLinks is mandatory for linking, unlinking and deleting a linked
// channel: the Space-side copy must stay in step.
type Options struct {
	Sealer     SecretSealer
	SpaceRoles SpaceRoles
	SpaceLinks SpaceChannelLinks
	Media      MediaLibrary
	YouTube    YouTube
	// CodePrefix starts a verification code; default "qnastage-".
	CodePrefix string
	// PresetBaseURL serves the built-in backgrounds; default
	// https://askstage.tv/assets/stream-backgrounds/.
	PresetBaseURL string
	// Logger gets fixed-code warnings only; default slog.Default().
	Logger *slog.Logger
	// Now and Random are test seams; defaults time.Now and crypto/rand.
	Now    func() time.Time
	Random func(b []byte)
}

// Facade runs the videostreaming commands.
type Facade struct {
	db DBProvider
	o  Options
}

// New returns a Facade over the host's database and ports.
func New(db DBProvider, o Options) *Facade {
	if o.CodePrefix == "" {
		o.CodePrefix = c.DefaultCodePrefix
	}
	if o.PresetBaseURL == "" {
		o.PresetBaseURL = c.PresetBaseURL
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Random == nil {
		o.Random = func(b []byte) { _, _ = rand.Read(b) }
	}
	return &Facade{db: db, o: o}
}

var (
	errNoSealer    = errors.New("videostreaming: no SecretSealer bound")
	errNoRoles     = errors.New("videostreaming: no SpaceRoles bound")
	errNoMedia     = errors.New("videostreaming: no MediaLibrary bound")
	errNoYouTube   = errors.New("videostreaming: no YouTube bound")
	errNoLinks     = errors.New("videostreaming: no SpaceChannelLinks bound")
	errIDCollision = errors.New("videostreaming: three ID collisions in a row")
)

func unavailable(err error) error {
	return dto4videostreaming.Unavailable(dto4videostreaming.CauseStore, err)
}

func unavailableBy(cause string, err error) error { return dto4videostreaming.Unavailable(cause, err) }

func (f *Facade) now() time.Time { return f.o.Now().UTC() }

const base62 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// codeAlphabet leaves out look-alikes (0/O, 1/I/L) for a code typed by hand.
const codeAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

func (f *Facade) randomString(alphabet string, n int) string {
	b := make([]byte, n)
	f.o.Random(b)
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}

func (f *Facade) newDestinationID() string { return f.randomString(base62, 6) }
func (f *Facade) newBackgroundID() string  { return "bg_" + f.randomString(base62, 6) }
func (f *Facade) newEventID() string       { return "ev_" + f.randomString(base62, 16) }
func (f *Facade) newCode() string          { return f.o.CodePrefix + f.randomString(codeAlphabet, 6) }

func youtubeRef(channelID string) d.ChannelRef {
	return d.ChannelRef{Platform: c.PlatformYouTube, ChannelID: channelID}
}

func (f *Facade) database(ctx context.Context) (dal.DB, error) {
	db, err := f.db(ctx)
	if err != nil {
		return nil, unavailable(err)
	}
	return db, nil
}

// readwrite runs work in one read-write transaction of the host database.
func (f *Facade) readwrite(ctx context.Context, work dal.RWTxWorker) error {
	db, err := f.database(ctx)
	if err != nil {
		return err
	}
	return db.RunReadwriteTransaction(ctx, work)
}

// getChannel reads a channel; ErrChannelNotFound when absent.
func getChannel(ctx context.Context, tx dal.ReadSession, ref d.ChannelRef) (record.Record, *dbo4videostreaming.ChannelDbo, error) {
	rec, dbo := d.NewChannelRecord(ref)
	if err := tx.Get(ctx, rec); err != nil {
		if record.IsNotFound(err) {
			return rec, dbo, dto4videostreaming.ErrChannelNotFound
		}
		return rec, dbo, unavailable(err)
	}
	if dbo.IsTombstone() { // only the discount claims remain: never a channel; dbo carries them for a re-claim
		return rec, dbo, dto4videostreaming.ErrChannelNotFound
	}
	return rec, dbo, nil
}

// ownedChannel reads a channel the user owns.
func ownedChannel(ctx context.Context, tx dal.ReadSession, userID string, ref d.ChannelRef) (record.Record, *dbo4videostreaming.ChannelDbo, error) {
	rec, dbo, err := getChannel(ctx, tx, ref)
	if err != nil {
		return rec, dbo, err
	}
	if !dbo.IsOwner(userID) {
		return rec, dbo, dto4videostreaming.ErrForbidden
	}
	return rec, dbo, nil
}

// insertEvent appends one audit row in tx.
func (f *Facade) insertEvent(ctx context.Context, tx dal.ReadwriteTransaction, ref d.ChannelRef, ev *dbo4videostreaming.EventDbo) error {
	return tx.Insert(ctx, record.NewRecordWithData(d.NewEventKey(ref, f.newEventID()), ev))
}

// touch stamps the channel's update audit fields.
func touch(ch *dbo4videostreaming.ChannelDbo, userID string, now time.Time) {
	ch.UpdatedAt = now
	ch.UpdatedByUserID = userID
}

// isSpaceManager answers whether userID is owner or admin of spaceID.
func (f *Facade) isSpaceManager(ctx context.Context, userID, spaceID string, ownerOnly bool) (bool, error) {
	if f.o.SpaceRoles == nil {
		return false, unavailableBy(dto4videostreaming.CauseNotBound, errNoRoles)
	}
	roles, err := f.o.SpaceRoles.SpaceRoles(ctx, userID, spaceID)
	if err != nil {
		return false, unavailableBy(dto4videostreaming.CauseSpaceRoles, err)
	}
	if slices.Contains(roles, c.SpaceRoleOwner) {
		return true, nil
	}
	return !ownerOnly && slices.Contains(roles, c.SpaceRoleAdmin), nil
}

func validUser(userID string) error {
	if dto4videostreaming.ValidateRecordID("userID", userID, c.MaxUserIDBytes) != nil {
		return dto4videostreaming.ErrUnauthorized
	}
	return nil
}

// queryAll runs a query in a session and returns its records.
func queryAll(ctx context.Context, qe dal.QueryExecutor, q dal.Query) ([]record.Record, error) {
	records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q, qe)
	if err != nil {
		return nil, unavailable(err)
	}
	return records, nil
}

// freshID returns a new ID whose record does not exist yet (3 tries).
func freshID(ctx context.Context, s dal.ReadSession, gen func() string, key func(id string) *record.Key) (string, error) {
	for range 3 {
		id := gen()
		exists, err := s.Exists(ctx, key(id))
		if err != nil {
			return "", unavailable(err)
		}
		if !exists {
			return id, nil
		}
	}
	return "", unavailable(errIDCollision)
}
