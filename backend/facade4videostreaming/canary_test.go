package facade4videostreaming

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/dal-go/record"
	d "github.com/sneat-co/videostreaming/backend/dal4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dbo4videostreaming"
	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
)

// assertNoCanary fails if the canary key shows in v through JSON, fmt or
// any string/[]byte field (the ciphertext is allowed to hold it encrypted).
func assertNoCanary(t *testing.T, label string, v any, allowCiphertext bool) {
	t.Helper()
	j, _ := json.Marshal(v)
	for _, s := range []string{string(j), fmt.Sprintf("%v", v), fmt.Sprintf("%+v", v), fmt.Sprintf("%#v", v)} {
		if strings.Contains(s, canary) {
			t.Fatalf("%s leaks the canary: %s", label, s)
		}
	}
	var walk func(path string, rv reflect.Value)
	walk = func(path string, rv reflect.Value) {
		switch rv.Kind() {
		case reflect.Pointer, reflect.Interface:
			if !rv.IsNil() {
				walk(path, rv.Elem())
			}
		case reflect.Struct:
			for i := 0; i < rv.NumField(); i++ {
				walk(path+"."+rv.Type().Field(i).Name, rv.Field(i))
			}
		case reflect.Slice, reflect.Array:
			if rv.Type().Elem().Kind() == reflect.Uint8 {
				if (!allowCiphertext || !strings.HasSuffix(path, ".Ciphertext")) && bytes.Contains(rv.Bytes(), []byte(canary)) {
					t.Fatalf("%s%s holds the canary", label, path)
				}
				return
			}
			for i := 0; i < rv.Len(); i++ {
				walk(path, rv.Index(i))
			}
		case reflect.Map:
			for _, key := range rv.MapKeys() {
				walk(path, rv.MapIndex(key))
			}
		case reflect.String:
			if strings.Contains(rv.String(), canary) {
				t.Fatalf("%s%s holds the canary", label, path)
			}
		}
	}
	walk(label, reflect.ValueOf(v))
}

// TestCanary drives save, list, go-live, replace and forget with a canary
// key and asserts it never appears in an answer, a log line or a stored
// field other than the ciphertext.
func TestCanary(t *testing.T) {
	k := newKit(t)
	var logs bytes.Buffer
	k.f.o.Logger = slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	k.verified(chID)
	k.linked(chID, space1)
	saved, err := k.f.SaveDestination(k.ctx, alice, dto4videostreaming.SaveDestinationRequest{ChannelID: chID, Orientation: "landscape", IngestURL: ingest, Key: canary})
	if err != nil {
		t.Fatal(err)
	}
	assertNoCanary(t, "save answer", saved, false)
	assertNoCanary(t, "channel view", k.channel(chID), false)
	list, _ := k.f.ListSpaceChannels(k.ctx, alice, space1)
	assertNoCanary(t, "space channels", list, false)

	resolved, err := k.f.ResolveGoLive(k.ctx, goLive(saved.ID))
	if err != nil || resolved.Landscape[0].Key.Reveal() != canary {
		t.Fatalf("go-live %v", err)
	}
	// the in-memory answer itself never prints or logs the key
	for _, s := range []string{fmt.Sprint(resolved), fmt.Sprintf("%+v %#v %s %q", resolved, resolved, resolved.Landscape[0], resolved.Landscape[0].Key)} {
		if strings.Contains(s, canary) {
			t.Fatalf("formatted go-live leaks: %s", s)
		}
	}
	k.f.o.Logger.Info("debug dump", "resolved", resolved.Landscape[0], "key", resolved.Landscape[0].Key, "all", resolved)
	if j, _ := json.Marshal(resolved); strings.Contains(string(j), canary) {
		t.Fatalf("json go-live leaks: %s", j)
	}

	// a failed open and a failed seal log fixed codes only
	k.sealer.failOpen = true
	_, _ = k.f.ResolveGoLive(k.ctx, goLive(saved.ID))
	k.sealer.failOpen, k.sealer.failSeal = false, true
	_, _ = k.f.SaveDestination(k.ctx, alice, dto4videostreaming.SaveDestinationRequest{ChannelID: chID, DestinationID: saved.ID, Orientation: "landscape", IngestURL: ingest, Key: canary})
	k.sealer.failSeal = false

	// every stored record: channel, destination, events
	ref := youtubeRef(chID)
	chRec, _ := d.NewChannelRecord(ref)
	destRec := record.NewRecordWithData(d.NewDestinationKey(ref, saved.ID), new(dbo4videostreaming.DestinationDbo))
	for _, rec := range []record.Record{chRec, destRec} {
		if err := k.db.Get(k.ctx, rec); err != nil {
			t.Fatal(err)
		}
		assertNoCanary(t, rec.Key().String(), rec.Data(), true)
	}
	events, err := queryAll(k.ctx, k.db.DB, d.SelectChildren[dbo4videostreaming.EventDbo](d.NewEventsRef(ref)))
	if err != nil || len(events) < 4 {
		t.Fatalf("events %d %v", len(events), err)
	}
	for _, ev := range events {
		assertNoCanary(t, "event", ev.Data(), false)
	}
	if err := k.f.ForgetDestination(k.ctx, alice, dto4videostreaming.DestinationRequest{ChannelID: chID, DestinationID: saved.ID}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(logs.String(), canary) {
		t.Fatalf("logs leak the canary: %s", logs.String())
	}
}
