package facade4videostreaming

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/dalgo/recordset"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	d "github.com/sneat-co/videostreaming/backend/dal4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dbo4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

const (
	chID    = "UCa1B2c3D4e5F6g7H8i9J0kL"
	chID2   = "UCzzzzzzzzzzzzzzzzzzzzzz"
	alice   = "u_alice"
	bob     = "u_bob"
	space1  = "sp_one"
	space2  = "sp_two"
	canary  = "CANARY-k3y-7f9b-x7Qa"
	ingest  = "rtmp://a.rtmp.youtube.com/live2"
	mediaOK = "m_abcdefghijklmnopqrstu"
)

var errBoom = errors.New("boom")

// sealer is a real AES-GCM box with the binding as associated data, so a
// moved envelope fails to open exactly as with platformcrypto.SecretBox.
type sealer struct {
	failSeal, failOpen bool
	opened             int
}

func (s *sealer) aead() cipher.AEAD {
	block, _ := aes.NewCipher([]byte("0123456789abcdef0123456789abcdef"))
	g, _ := cipher.NewGCM(block)
	return g
}

func aad(b SecretBinding) []byte { j, _ := json.Marshal(b); return j }

func (s *sealer) Seal(b SecretBinding, plaintext []byte) (SecretEnvelope, error) {
	if s.failSeal {
		return SecretEnvelope{}, errBoom
	}
	nonce := make([]byte, 12)
	_, _ = rand.Read(nonce)
	return SecretEnvelope{Format: 1, RootVersion: "1", Nonce: nonce, Ciphertext: s.aead().Seal(nil, nonce, plaintext, aad(b))}, nil
}

func (s *sealer) Open(b SecretBinding, e SecretEnvelope) ([]byte, error) {
	s.opened++
	if s.failOpen {
		return nil, errBoom
	}
	return s.aead().Open(nil, e.Nonce, e.Ciphertext, aad(b))
}

type roles struct {
	m   map[string][]string // userID|spaceID -> roles
	err error
}

func (r *roles) SpaceRoles(_ context.Context, userID, spaceID string) ([]string, error) {
	return r.m[userID+"|"+spaceID], r.err
}

type links struct {
	linked, unlinked []string
	err              error
}

func (l *links) LinkChannel(ctx context.Context, tx dal.ReadwriteTransaction, spaceID string, ch ChannelLink) error {
	l.linked = append(l.linked, spaceID+"|"+ch.ChannelID)
	return l.err
}

func (l *links) UnlinkChannel(ctx context.Context, tx dal.ReadwriteTransaction, spaceIDs []string, ch ChannelLink) error {
	l.unlinked = append(l.unlinked, strings.Join(spaceIDs, ",")+"|"+ch.ChannelID)
	return l.err
}

type media struct {
	assets             map[string]MediaAsset
	assetErr, linkErr  error
	unlinkErr          error
	linkedTo, unlinked []string
}

func (m *media) Asset(_ context.Context, id string) (MediaAsset, error) {
	if m.assetErr != nil {
		return MediaAsset{}, m.assetErr
	}
	a, ok := m.assets[id]
	if !ok {
		return a, ErrMediaNotFound
	}
	return a, nil
}

func (m *media) Link(_ context.Context, userID, requestID, mediaID string, t MediaTarget, role string) error {
	m.linkedTo = append(m.linkedTo, t.Scope+"|"+t.Type+"|"+t.ID+"|"+role+"|"+requestID)
	return m.linkErr
}

func (m *media) Unlink(_ context.Context, userID, mediaID string, t MediaTarget, role string) error {
	m.unlinked = append(m.unlinked, mediaID+"|"+t.ID)
	return m.unlinkErr
}

func (m *media) VariantURL(mediaID, variant string) string {
	return "https://media.sneat.co/m/" + mediaID + "/" + variant
}

type youtube struct {
	ch  map[string]YouTubeChannel // by ID and by handle
	err error
}

func (y *youtube) LookupChannel(_ context.Context, idOrHandle string) (YouTubeChannel, error) {
	if y.err != nil {
		return YouTubeChannel{}, y.err
	}
	c, ok := y.ch[idOrHandle]
	if !ok {
		return c, ErrYouTubeChannelNotFound
	}
	return c, nil
}

// faultDB fails the n-th call (1-based) of the named operation; 0 = never.
type faultDB struct {
	dal.DB
	mu     sync.Mutex
	op     string
	n      int
	calls  int
	failed bool
}

func (f *faultDB) hit(op string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.op == "" || op != f.op {
		return nil
	}
	f.calls++
	if f.calls == f.n {
		f.failed = true
		return errBoom
	}
	return nil
}

func (f *faultDB) Get(ctx context.Context, r record.Record) error {
	if err := f.hit("get"); err != nil {
		return err
	}
	return f.DB.Get(ctx, r)
}

func (f *faultDB) Exists(ctx context.Context, k *record.Key) (bool, error) {
	if err := f.hit("exists"); err != nil {
		return false, err
	}
	return f.DB.Exists(ctx, k)
}

func (f *faultDB) ExecuteQueryToRecordsReader(ctx context.Context, q dal.Query) (dal.RecordsReader, error) {
	if err := f.hit("query"); err != nil {
		return nil, err
	}
	return f.DB.ExecuteQueryToRecordsReader(ctx, q)
}

func (f *faultDB) RunReadwriteTransaction(ctx context.Context, work dal.RWTxWorker, opts ...dal.TransactionOption) error {
	if err := f.hit("tx"); err != nil {
		return err
	}
	return f.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return work(ctx, &faultTx{ReadwriteTransaction: tx, f: f})
	}, opts...)
}

type faultTx struct {
	dal.ReadwriteTransaction
	f *faultDB
}

func (t *faultTx) Get(ctx context.Context, r record.Record) error {
	if err := t.f.hit("get"); err != nil {
		return err
	}
	return t.ReadwriteTransaction.Get(ctx, r)
}

func (t *faultTx) Exists(ctx context.Context, k *record.Key) (bool, error) {
	if err := t.f.hit("exists"); err != nil {
		return false, err
	}
	return t.ReadwriteTransaction.Exists(ctx, k)
}

func (t *faultTx) GetMulti(ctx context.Context, rs []record.Record) error {
	if err := t.f.hit("getmulti"); err != nil {
		return err
	}
	return t.ReadwriteTransaction.GetMulti(ctx, rs)
}

func (t *faultTx) Set(ctx context.Context, r record.Record) error {
	if err := t.f.hit("set"); err != nil {
		return err
	}
	return t.ReadwriteTransaction.Set(ctx, r)
}

func (t *faultTx) Insert(ctx context.Context, r record.Record, o ...dal.InsertOption) error {
	if err := t.f.hit("insert"); err != nil {
		return err
	}
	return t.ReadwriteTransaction.Insert(ctx, r, o...)
}

func (t *faultTx) Update(ctx context.Context, k *record.Key, u []update.Update, p ...dal.Precondition) error {
	if err := t.f.hit("update"); err != nil {
		return err
	}
	return t.ReadwriteTransaction.Update(ctx, k, u, p...)
}

func (t *faultTx) Delete(ctx context.Context, k *record.Key) error {
	if err := t.f.hit("delete"); err != nil {
		return err
	}
	return t.ReadwriteTransaction.Delete(ctx, k)
}

func (t *faultTx) DeleteMulti(ctx context.Context, k []*record.Key) error {
	if err := t.f.hit("deletemulti"); err != nil {
		return err
	}
	return t.ReadwriteTransaction.DeleteMulti(ctx, k)
}

func (t *faultTx) ExecuteQueryToRecordsReader(ctx context.Context, q dal.Query) (dal.RecordsReader, error) {
	if err := t.f.hit("query"); err != nil {
		return nil, err
	}
	return t.ReadwriteTransaction.ExecuteQueryToRecordsReader(ctx, q)
}

func (t *faultTx) ExecuteQueryToRecordsetReader(ctx context.Context, q dal.Query, o ...recordset.Option) (dal.RecordsetReader, error) {
	return t.ReadwriteTransaction.ExecuteQueryToRecordsetReader(ctx, q, o...)
}

// kit is one facade over a fresh memory DB and fakes.
type kit struct {
	t      *testing.T
	db     *faultDB
	f      *Facade
	sealer *sealer
	roles  *roles
	links  *links
	media  *media
	yt     *youtube
	now    time.Time
	ctx    context.Context
}

func newKit(t *testing.T) *kit {
	t.Helper()
	k := &kit{
		t:      t,
		db:     &faultDB{DB: dalgo2memory.New(dalgo2memory.FirestoreProfile())},
		sealer: &sealer{},
		roles:  &roles{m: map[string][]string{alice + "|" + space1: {"owner"}, alice + "|" + space2: {"admin"}, bob + "|" + space1: {"admin"}}},
		links:  &links{},
		media: &media{assets: map[string]MediaAsset{mediaOK: {
			MediaID: mediaOK, Status: "ready", Access: "public", ContentType: "image/jpeg", Size: 2 << 20, Width: 3000, Height: 2000, CreatedBy: alice,
		}}},
		yt: &youtube{ch: map[string]YouTubeChannel{
			chID:        {ID: chID, Title: "Alex Live", Handle: "@alexlive"},
			"@alexlive": {ID: chID, Title: "Alex Live", Handle: "@alexlive"},
			chID2:       {ID: chID2, Title: "Brand", Handle: "brand"},
		}},
		now: time.Date(2026, 11, 20, 9, 10, 0, 0, time.UTC),
		ctx: context.Background(),
	}
	k.f = New(func(context.Context) (dal.DB, error) { return k.db, nil }, Options{
		Sealer: k.sealer, SpaceRoles: k.roles, SpaceLinks: k.links, Media: k.media, YouTube: k.yt,
		Now: func() time.Time { return k.now },
	})
	return k
}

// fail makes the n-th call of op fail.
func (k *kit) fail(op string, n int) {
	k.db.op, k.db.n, k.db.calls, k.db.failed = op, n, 0, false
}

// setDescription puts text into a channel's public description.
func (k *kit) setDescription(id, text string) {
	c := k.yt.ch[id]
	c.Description = text
	k.yt.ch[id] = c
}

// verified claims and verifies chID for alice (and links space1).
func (k *kit) verified(id string) {
	k.t.Helper()
	claim, err := k.f.ClaimChannel(k.ctx, alice, dto4videostreaming.ClaimChannelRequest{Channel: id})
	if err != nil {
		k.t.Fatalf("claim: %v", err)
	}
	k.setDescription(id, "Welcome! "+claim.Code)
	if _, err := k.f.VerifyChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: id}); err != nil {
		k.t.Fatalf("verify: %v", err)
	}
}

func (k *kit) linked(id, spaceID string) {
	k.t.Helper()
	if err := k.f.LinkSpace(k.ctx, alice, dto4videostreaming.SpaceLinkRequest{ChannelID: id, SpaceID: spaceID}); err != nil {
		k.t.Fatalf("link: %v", err)
	}
}

func (k *kit) saveDest(id, orientation string, key string) dto4videostreaming.DestinationView {
	k.t.Helper()
	v, err := k.f.SaveDestination(k.ctx, alice, dto4videostreaming.SaveDestinationRequest{
		ChannelID: id, Orientation: orientation, Label: "Main", IngestURL: ingest, Key: dto4videostreaming.Secret(key)})
	if err != nil {
		k.t.Fatalf("save destination: %v", err)
	}
	return v
}

func (k *kit) channel(id string) dto4videostreaming.ChannelView {
	k.t.Helper()
	v, err := k.f.GetChannel(k.ctx, alice, dto4videostreaming.ChannelRequest{ChannelID: id})
	if err != nil {
		k.t.Fatalf("get channel: %v", err)
	}
	return v
}

// events reads a channel's audit actions, sorted.
func (k *kit) events(id string) []string {
	k.t.Helper()
	recs, err := queryAll(k.ctx, k.db.DB, d.SelectChildren[dbo4videostreaming.EventDbo](d.NewEventsRef(youtubeRef(id))))
	if err != nil {
		k.t.Fatal(err)
	}
	var out []string
	for _, r := range recs {
		out = append(out, r.Data().(*dbo4videostreaming.EventDbo).Action)
	}
	slices.Sort(out)
	return out
}

// sweep runs a scenario once per possible failure of op, each on a fresh
// kit, until a run hits no failure; every injected failure must surface.
func sweep(t *testing.T, op string, scenario func(k *kit) func() error) {
	t.Helper()
	for n := 1; n < 60; n++ {
		k := newKit(t)
		run := scenario(k)
		k.fail(op, n)
		err := run()
		failed := k.db.failed
		if !failed {
			return
		}
		if err == nil {
			t.Fatalf("%s #%d: injected failure swallowed", op, n)
		}
	}
	t.Fatalf("%s: runaway sweep", op)
}

// sweepAll sweeps every operation.
func sweepAll(t *testing.T, scenario func(k *kit) func() error) {
	t.Helper()
	for _, op := range []string{"get", "exists", "getmulti", "set", "insert", "delete", "deletemulti", "query", "tx"} {
		sweep(t, op, scenario)
	}
}

func isCode(t *testing.T, err error, want *dto4videostreaming.Error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %s", err, want.Code)
	}
}

// prove claims and verifies a channel as user (a description-code proof).
func (k *kit) prove(id, user string) error {
	k.t.Helper()
	claim, err := k.f.ClaimChannel(k.ctx, user, dto4videostreaming.ClaimChannelRequest{Channel: id})
	if err != nil {
		return err
	}
	k.setDescription(id, claim.Code)
	_, err = k.f.VerifyChannel(k.ctx, user, dto4videostreaming.ChannelRequest{ChannelID: id})
	return err
}

// forceOwners appends owners who never proved (legacy data) straight to the store.
func (k *kit) forceOwners(id string, users ...string) {
	k.t.Helper()
	rec, ch := d.NewChannelRecord(youtubeRef(id))
	if err := k.db.DB.RunReadwriteTransaction(k.ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := tx.Get(ctx, rec); err != nil {
			return err
		}
		ch.OwnerUserIDs = append(ch.OwnerUserIDs, users...)
		return tx.Set(ctx, rec)
	}); err != nil {
		k.t.Fatal(err)
	}
}
