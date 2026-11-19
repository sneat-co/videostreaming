package api4videostreaming

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	f4 "github.com/sneat-co/videostreaming/backend/facade4videostreaming"
)

const (
	chID   = "UCa1B2c3D4e5F6g7H8i9J0kL"
	canary = "CANARY-k3y-7f9b-x7Qa"
	media  = "m_abcdefghijklmnopqrstu"
)

type sealer struct{}

func gcm() cipher.AEAD {
	b, _ := aes.NewCipher([]byte("0123456789abcdef0123456789abcdef"))
	g, _ := cipher.NewGCM(b)
	return g
}

func aad(b f4.SecretBinding) []byte { j, _ := json.Marshal(b); return j }

func (sealer) Seal(b f4.SecretBinding, p []byte) (f4.SecretEnvelope, error) {
	n := []byte("123456789012")
	return f4.SecretEnvelope{Format: 1, RootVersion: "1", Nonce: n, Ciphertext: gcm().Seal(nil, n, p, aad(b))}, nil
}

func (sealer) Open(b f4.SecretBinding, e f4.SecretEnvelope) ([]byte, error) {
	return gcm().Open(nil, e.Nonce, e.Ciphertext, aad(b))
}

type roles struct{}

func (roles) SpaceRoles(_ context.Context, userID, spaceID string) ([]string, error) {
	if userID == "u_alice" {
		return []string{"owner"}, nil
	}
	return nil, nil
}

type yt struct{ description string }

func (y *yt) LookupChannel(_ context.Context, id string) (f4.YouTubeChannel, error) {
	return f4.YouTubeChannel{ID: chID, Title: "Alex Live", Handle: "@alexlive", Description: y.description}, nil
}

type links struct{}

func (links) LinkChannel(context.Context, dal.ReadwriteTransaction, string, f4.ChannelLink) error {
	return nil
}
func (links) UnlinkChannel(context.Context, dal.ReadwriteTransaction, []string, f4.ChannelLink) error {
	return nil
}

type lib struct{}

func (lib) Asset(context.Context, string) (f4.MediaAsset, error) {
	return f4.MediaAsset{MediaID: media, Status: "ready", Access: "public", ContentType: "image/png", Size: 1 << 20, Width: 1920, Height: 1080, CreatedBy: "u_alice"}, nil
}
func (lib) Link(context.Context, string, string, string, f4.MediaTarget, string) error { return nil }
func (lib) Unlink(context.Context, string, f4.MediaTarget, string) error               { return nil }
func (lib) VariantURL(id, v string) string                                             { return "https://media.sneat.co/m/" + id + "/" + v }

type server struct {
	t      *testing.T
	mux    *http.ServeMux
	logs   *bytes.Buffer
	yt     *yt
	bodies []string
	facade *f4.Facade
}

func newServer(t *testing.T) *server {
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	db := dalgo2memory.New(dalgo2memory.FirestoreProfile())
	y := &yt{}
	f := f4.New(func(context.Context) (dal.DB, error) { return db, nil }, f4.Options{
		Sealer: sealer{}, SpaceRoles: roles{}, SpaceLinks: links{}, Media: lib{}, YouTube: y, Logger: logger,
	})
	s := &server{t: t, mux: http.NewServeMux(), logs: logs, yt: y, facade: f}
	auth := func(r *http.Request) (string, error) {
		if u := r.Header.Get("X-User"); u != "" {
			return u, nil
		}
		return "", errors.New("no token")
	}
	New(f, auth, logger).RegisterRoutes(func(method, path string, h http.HandlerFunc) {
		s.mux.HandleFunc(method+" "+path, h)
	})
	return s
}

func (s *server) call(method, name, user, body string) (int, map[string]any) {
	s.t.Helper()
	req := httptest.NewRequest(method, RoutePrefix+name, strings.NewReader(body))
	if user != "" {
		req.Header.Set("X-User", user)
	}
	w := httptest.NewRecorder()
	s.mux.ServeHTTP(w, req)
	s.bodies = append(s.bodies, w.Body.String())
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if w.Header().Get("Cache-Control") != "no-store" {
		s.t.Fatalf("%s: cache-control %q", name, w.Header().Get("Cache-Control"))
	}
	return w.Code, out
}

func (s *server) ok(method, name, body string) map[string]any {
	s.t.Helper()
	code, out := s.call(method, name, "u_alice", body)
	if code != 200 {
		s.t.Fatalf("%s %s: %d %v", method, name, code, out)
	}
	return out
}

func TestJourneyAndCanary(t *testing.T) {
	s := newServer(t)
	claim := s.ok("POST", "claim_channel", `{"channel":"https://www.youtube.com/@alexlive"}`)["claim"].(map[string]any)
	s.yt.description = "Hi " + claim["code"].(string)
	s.ok("GET", "my_channels", "")
	s.ok("POST", "verify_channel", `{"channelID":"`+chID+`"}`)
	s.ok("POST", "link_space", `{"channelID":"`+chID+`","spaceID":"sp_1"}`)
	dest := s.ok("POST", "save_stream_destination", `{"channelID":"`+chID+`","orientation":"portrait","label":"Vertical","ingestURL":"rtmp://a.rtmp.youtube.com/live2","key":"`+canary+`"}`)["destination"].(map[string]any)
	if dest["keyLast4"] != "x7Qa" {
		t.Fatalf("dest %v", dest)
	}
	id := dest["id"].(string)
	s.ok("POST", "save_stream_destination", `{"channelID":"`+chID+`","destinationID":"`+id+`","orientation":"portrait","ingestURL":"rtmp://a.rtmp.youtube.com/live2","key":"`+canary+`"}`)
	s.ok("POST", "set_channel_defaults", `{"channelID":"`+chID+`","verticalByDefault":true}`)
	bg := s.ok("POST", "add_background", `{"channelID":"`+chID+`","mediaID":"`+media+`","title":"Wall"}`)["background"].(map[string]any)
	s.ok("POST", "set_channel_defaults", `{"channelID":"`+chID+`","background":{"backgroundID":"`+bg["id"].(string)+`"}}`)
	ch := s.ok("GET", "channel?channelID="+chID, "")["channel"].(map[string]any)
	if len(ch["destinations"].([]any)) != 1 || len(ch["backgrounds"].([]any)) != 1 || ch["verticalByDefault"] != true {
		t.Fatalf("channel %v", ch)
	}
	list := s.ok("GET", "space_channels?spaceID=sp_1", "")["channels"].([]any)
	if len(list) != 1 {
		t.Fatalf("space channels %v", list)
	}
	if p := s.ok("GET", "presets", "")["presets"].([]any); len(p) != 8 {
		t.Fatalf("presets %v", p)
	}
	s.ok("POST", "add_channel_owner", `{"channelID":"`+chID+`","userID":"u_bob"}`)
	s.ok("POST", "remove_channel_owner", `{"channelID":"`+chID+`","userID":"u_bob"}`)
	s.ok("POST", "delete_background", `{"channelID":"`+chID+`","backgroundID":"`+bg["id"].(string)+`"}`)
	s.ok("POST", "unlink_space", `{"channelID":"`+chID+`","spaceID":"sp_1"}`)
	s.ok("POST", "forget_stream_destination", `{"channelID":"`+chID+`","destinationID":"`+id+`"}`)
	// a refused request that carried the key logs and answers a code only
	code, out := s.call("POST", "save_stream_destination", "u_alice", `{"channelID":"bad","orientation":"portrait","ingestURL":"rtmp://h/a","key":"`+canary+`"}`)
	if code != 400 || out["error"] != "bad_request" {
		t.Fatalf("%d %v", code, out)
	}
	code, _ = s.call("POST", "save_stream_destination", "u_alice", `{"key":"`+canary+`","extra":1}`)
	if code != 400 {
		t.Fatalf("unknown field: %d", code)
	}
	code, _ = s.call("POST", "claim_channel", "u_alice", `{"channel":"@a"} {"channel":"@b"}`)
	if code != 400 {
		t.Fatalf("two JSON values: %d", code)
	}
	s.ok("POST", "delete_channel", `{"channelID":"`+chID+`"}`)
	all := strings.Join(s.bodies, "\n") + s.logs.String()
	if strings.Contains(all, canary) {
		t.Fatalf("canary leaked:\n%s", all)
	}
	if !strings.Contains(s.logs.String(), `"code":"bad_request"`) {
		t.Fatalf("logs %s", s.logs.String())
	}
}

func TestErrorsAndAuth(t *testing.T) {
	s := newServer(t)
	for _, r := range Routes() {
		if code, out := s.call(r.Method, r.Name, "", "{}"); code != 401 || out["error"] != "unauthorized" {
			t.Errorf("%s: %d %v", r.Name, code, out)
		}
	}
	if code, out := s.call("POST", "claim_channel", "u_alice", `not json`); code != 400 || out["error"] != "bad_request" {
		t.Fatalf("%d %v", code, out)
	}
	if code, out := s.call("GET", "channel?channelID="+chID, "u_alice", ""); code != 404 || out["error"] != "channel_not_found" {
		t.Fatalf("%d %v", code, out)
	}
	if code, out := s.call("GET", "space_channels?spaceID=sp_1", "u_bob", ""); code != 403 || out["error"] != "forbidden" {
		t.Fatalf("%d %v", code, out)
	}
	if !strings.Contains(s.logs.String(), `"level":"INFO"`) {
		t.Fatal("refusals log at info")
	}
}

func TestUnavailableLogsWarnAndEncodeFailure(t *testing.T) {
	logs := &bytes.Buffer{}
	f := f4.New(func(context.Context) (dal.DB, error) { return nil, errors.New("db down: secret detail") }, f4.Options{})
	mux := http.NewServeMux()
	New(f, func(*http.Request) (string, error) { return "u", nil }, slog.New(slog.NewJSONHandler(logs, nil))).RegisterRoutes(func(m, p string, h http.HandlerFunc) {
		mux.HandleFunc(m+" "+p, h)
	})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", RoutePrefix+"my_channels", nil))
	if w.Code != 503 || !strings.Contains(w.Body.String(), `"unavailable"`) || strings.Contains(w.Body.String()+logs.String(), "secret detail") || !strings.Contains(logs.String(), "WARN") ||
		!strings.Contains(logs.String(), `"cause":"store"`) {
		t.Fatalf("%d %s %s", w.Code, w.Body.String(), logs.String())
	}
	marshal = func(any) ([]byte, error) { return nil, errors.New("x") }
	defer func() { marshal = json.Marshal }()
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", RoutePrefix+"presets", nil))
	if w.Code != 500 || w.Body.String() != `{"error":"unavailable"}` {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if New(f, nil, nil).logger == nil {
		t.Fatal("default logger")
	}
}
