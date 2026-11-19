// Package api4videostreaming is the HTTP API of the videostreaming facade,
// mounted by the host under /v0/videostreaming/. It authenticates through a
// host-bound Authenticate, decodes bounded JSON bodies and answers errors
// with fixed codes only. Nothing it logs or answers ever holds a stream key.
package api4videostreaming

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
	"github.com/sneat-co/videostreaming/backend/facade4videostreaming"
)

// RoutePrefix is where the host mounts the routes.
const RoutePrefix = "/v0/videostreaming/"

// HandleFunc registers one route: the same shape as sneat-go-core
// extension.HTTPHandleFunc, so the host passes its own.
type HandleFunc = func(method, path string, handler http.HandlerFunc)

// Authenticate returns the signed-in user of a request (the host verifies
// its Firebase ID token); an error answers 401.
type Authenticate func(r *http.Request) (userID string, err error)

// maxBody bounds a request body.
const maxBody = 16 << 10

// API serves the facade over HTTP.
type API struct {
	f       *facade4videostreaming.Facade
	auth    Authenticate
	logger  *slog.Logger
	youtube *limiter // claim + verify per user
}

// New returns the API. logger gets one fixed line per failed request.
func New(f *facade4videostreaming.Facade, auth Authenticate, logger *slog.Logger) *API {
	if logger == nil {
		logger = slog.Default()
	}
	return &API{f: f, auth: auth, logger: logger, youtube: newLimiter(youtubeBurst, youtubePerMin, youtubePerDay, time.Now)}
}

// Route is one registered endpoint.
type Route struct {
	Method, Name string
}

// Routes lists every endpoint, for the host's tests and docs.
func Routes() []Route {
	return []Route{
		{http.MethodGet, "my_channels"},
		{http.MethodGet, "channel"},
		{http.MethodGet, "space_channels"},
		{http.MethodGet, "presets"},
		{http.MethodPost, "claim_channel"},
		{http.MethodPost, "verify_channel"},
		{http.MethodPost, "delete_channel"},
		{http.MethodPost, "remove_channel_owner"},
		{http.MethodPost, "link_space"},
		{http.MethodPost, "unlink_space"},
		{http.MethodPost, "save_stream_destination"},
		{http.MethodPost, "forget_stream_destination"},
		{http.MethodPost, "add_background"},
		{http.MethodPost, "delete_background"},
		{http.MethodPost, "set_channel_defaults"},
	}
}

// RegisterRoutes registers every route under RoutePrefix.
func (a *API) RegisterRoutes(handle HandleFunc) {
	handlers := map[string]http.HandlerFunc{
		"my_channels": a.get(func(ctx context.Context, userID string, _ *http.Request) (any, error) {
			channels, err := a.f.ListMyChannels(ctx, userID)
			return map[string]any{"channels": channels}, err
		}),
		"channel": a.get(func(ctx context.Context, userID string, r *http.Request) (any, error) {
			ch, err := a.f.GetChannel(ctx, userID, dto4videostreaming.ChannelRequest{ChannelID: r.URL.Query().Get("channelID")})
			return map[string]any{"channel": ch}, err
		}),
		"space_channels": a.get(func(ctx context.Context, userID string, r *http.Request) (any, error) {
			channels, err := a.f.ListSpaceChannels(ctx, userID, r.URL.Query().Get("spaceID"))
			return map[string]any{"channels": channels}, err
		}),
		"presets": a.get(func(context.Context, string, *http.Request) (any, error) {
			return map[string]any{"presets": a.f.Presets()}, nil
		}),
		"claim_channel": post(a, func(ctx context.Context, userID string, req dto4videostreaming.ClaimChannelRequest) (any, error) {
			if !a.youtube.allow(userID) {
				return nil, dto4videostreaming.ErrTooManyRequests
			}
			claim, err := a.f.ClaimChannel(ctx, userID, req)
			return map[string]any{"claim": claim}, err
		}),
		"verify_channel": post(a, func(ctx context.Context, userID string, req dto4videostreaming.ChannelRequest) (any, error) {
			if !a.youtube.allow(userID) {
				return nil, dto4videostreaming.ErrTooManyRequests
			}
			ch, err := a.f.VerifyChannel(ctx, userID, req)
			return map[string]any{"channel": ch}, err
		}),
		"delete_channel":       post(a, empty(a.f.DeleteChannel)),
		"remove_channel_owner": post(a, empty(a.f.RemoveOwner)),
		"link_space":           post(a, empty(a.f.LinkSpace)),
		"unlink_space":         post(a, empty(a.f.UnlinkSpace)),
		"save_stream_destination": post(a, func(ctx context.Context, userID string, req dto4videostreaming.SaveDestinationRequest) (any, error) {
			dest, err := a.f.SaveDestination(ctx, userID, req)
			return map[string]any{"destination": dest}, err
		}),
		"forget_stream_destination": post(a, empty(a.f.ForgetDestination)),
		"add_background": post(a, func(ctx context.Context, userID string, req dto4videostreaming.AddBackgroundRequest) (any, error) {
			bg, err := a.f.AddBackground(ctx, userID, req)
			return map[string]any{"background": bg}, err
		}),
		"delete_background":    post(a, empty(a.f.DeleteBackground)),
		"set_channel_defaults": post(a, empty(a.f.SetDefaults)),
	}
	for _, route := range Routes() {
		handle(route.Method, RoutePrefix+route.Name, handlers[route.Name])
	}
}

// empty adapts a command without a result to an answer of {}.
func empty[Req any](fn func(context.Context, string, Req) error) func(context.Context, string, Req) (any, error) {
	return func(ctx context.Context, userID string, req Req) (any, error) {
		return struct{}{}, fn(ctx, userID, req)
	}
}

func (a *API) authenticate(w http.ResponseWriter, r *http.Request) (string, bool) {
	userID, err := a.auth(r)
	if err != nil || userID == "" {
		a.fail(w, r, dto4videostreaming.ErrUnauthorized)
		return "", false
	}
	return userID, true
}

func (a *API) get(fn func(ctx context.Context, userID string, r *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := a.authenticate(w, r)
		if !ok {
			return
		}
		res, err := fn(r.Context(), userID, r)
		a.answer(w, r, res, err)
	}
}

func post[Req any](a *API, fn func(ctx context.Context, userID string, req Req) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := a.authenticate(w, r)
		if !ok {
			return
		}
		var req Req
		dec := json.NewDecoder(io.LimitReader(r.Body, maxBody))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil || dec.Decode(&struct{}{}) != io.EOF {
			a.fail(w, r, dto4videostreaming.ErrBadRequest) // one JSON value only; the decoder's message may quote the body
			return
		}
		res, err := fn(r.Context(), userID, req)
		a.answer(w, r, res, err)
	}
}

func (a *API) answer(w http.ResponseWriter, r *http.Request, res any, err error) {
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// fail answers the fixed code only and logs the code and route, never the
// error text (which may carry a store message).
func (a *API) fail(w http.ResponseWriter, r *http.Request, err error) {
	code := dto4videostreaming.CodeOf(err)
	level := slog.LevelInfo
	if code.Status >= 500 {
		level = slog.LevelWarn
	}
	attrs := []any{"route", r.URL.Path, "code", code.Code}
	if cause := dto4videostreaming.CauseOf(err); cause != "" {
		attrs = append(attrs, "cause", cause) // a classified cause, never the error text
	}
	a.logger.Log(r.Context(), level, "videostreaming: request failed", attrs...)
	writeJSON(w, code.Status, map[string]string{"error": code.Code})
}

// marshal is a test seam for the encode failure answer.
var marshal = json.Marshal

func writeJSON(w http.ResponseWriter, status int, v any) {
	b, err := marshal(v)
	if err != nil {
		status, b = http.StatusInternalServerError, []byte(`{"error":"unavailable"}`)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}
