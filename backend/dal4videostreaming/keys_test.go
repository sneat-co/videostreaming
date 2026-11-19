package dal4videostreaming

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"

	"github.com/sneat-co/videostreaming/backend/dbo4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

func TestKeys(t *testing.T) {
	ref := ChannelRef{Platform: "youtube", ChannelID: "UCa1B2c3D4e5F6g7H8i9J0kL"}
	base := "ext/videostreaming/platforms/youtube/channels/UCa1B2c3D4e5F6g7H8i9J0kL"
	for got, want := range map[string]string{
		NewChannelKey(ref).String():                   base,
		NewDestinationKey(ref, "d7Qa2m").String():     base + "/destinations/d7Qa2m",
		NewBackgroundKey(ref, "bg_k2Pz00").String():   base + "/backgrounds/bg_k2Pz00",
		NewEventKey(ref, "ev_1").String():             base + "/streamEvents/ev_1",
		NewHandleKey("youtube", "@alexlive").String(): "ext/videostreaming/platforms/youtube/handles/@alexlive",
		ref.AccountID("d7Qa2m"):                       "youtube/UCa1B2c3D4e5F6g7H8i9J0kL/d7Qa2m",
		ref.MediaTargetID("bg_k2Pz00"):                "youtube/UCa1B2c3D4e5F6g7H8i9J0kL/bg_k2Pz00",
		NewChannelsRef("youtube").Name():              "channels",
		NewDestinationsRef(ref).Name():                "destinations",
		NewBackgroundsRef(ref).Name():                 "backgrounds",
		NewEventsRef(ref).Name():                      "streamEvents",
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	if r, d := NewChannelRecord(ref); r.Key().String() != base || d == nil {
		t.Error("channel record")
	}
	if r, d := NewDestinationRecord(ref, "d"); r.Key().ID != "d" || d == nil {
		t.Error("destination record")
	}
	if r, d := NewHandleRecord("youtube", "@h"); r.Key().ID != "@h" || r.Key().Collection() != "handles" || d == nil {
		t.Error("handle record")
	}
	if r, d := NewBackgroundRecord(ref, "b"); r.Key().ID != "b" || d == nil {
		t.Error("background record")
	}
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	ctx := context.Background()
	now := time.Now().UTC()
	ch := &dbo4videostreaming.ChannelDbo{
		Platform: "youtube", Title: "T",
		Verification:      dbo4videostreaming.Verification{Status: "verified", Method: "description_code", VerifiedAt: &now, VerifiedByUserID: "u"},
		OwnerUserIDs:      []string{"u"},
		Spaces:            map[string]dbo4videostreaming.SpaceLink{"s1": {LinkedAt: now, LinkedByUserID: "u"}},
		DefaultBackground: dto4videostreaming.BackgroundChoice{Preset: "sunrise-soft"},
		CreatedAt:         now, CreatedByUserID: "u", UpdatedAt: now, UpdatedByUserID: "u",
	}
	ch.SyncIndexes()
	if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := tx.Set(ctx, record.NewRecordWithData(NewChannelKey(ref), ch)); err != nil {
			return err
		}
		return tx.Set(ctx, record.NewRecordWithData(NewEventKey(ref, "ev_1"), dbo4videostreaming.NewEvent("key_used", "u", now)))
	}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []dal.Query{
		SelectChildren[dbo4videostreaming.EventDbo](NewEventsRef(ref)),
		SelectKeys(NewEventsRef(ref)),
		SelectChannelsWhereContains("youtube", "spaceIDs", "s1"),
	} {
		if recs, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q, db); err != nil || len(recs) != 1 {
			t.Errorf("%d %v", len(recs), err)
		}
	}
}
