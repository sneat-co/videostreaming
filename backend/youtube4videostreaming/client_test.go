package youtube4videostreaming

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sneat-co/videostreaming/backend/facade4videostreaming"
)

const id = "UCa1B2c3D4e5F6g7H8i9J0kL"

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func answer(status int, body string) roundTrip {
	return func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
}

type badBody struct{}

func (badBody) Read([]byte) (int, error) { return 0, errors.New("read") }
func (badBody) Close() error             { return nil }

func TestLookupChannel(t *testing.T) {
	var seen string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.URL.RawQuery
		_, _ = io.WriteString(w, `{"items":[{"id":"`+id+`","snippet":{"title":"Alex Live","description":"hi askstage-7Q2M9K","customUrl":"@alexlive"}}]}`)
	}))
	defer srv.Close()
	c := Client{APIKey: "secret-api-key", Endpoint: srv.URL, Transport: http.DefaultTransport, Timeout: time.Second}
	ch, err := c.LookupChannel(context.Background(), id)
	if err != nil || ch.ID != id || ch.Title != "Alex Live" || ch.Handle != "@alexlive" || !strings.Contains(ch.Description, "askstage-7Q2M9K") {
		t.Fatalf("%+v %v", ch, err)
	}
	if !strings.Contains(seen, "id="+id) || !strings.Contains(seen, "part=snippet") || !strings.Contains(seen, "key=secret-api-key") {
		t.Fatalf("query %s", seen)
	}
	if _, err := c.LookupChannel(context.Background(), "@alexlive"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(seen, "forHandle=%40alexlive") {
		t.Fatalf("query %s", seen)
	}
	if _, err := c.LookupChannel(context.Background(), "user:alexlive"); err != nil || !strings.Contains(seen, "forUsername=alexlive") {
		t.Fatalf("query %s %v", seen, err)
	}
}

func TestLookupChannelDefaultsAndErrors(t *testing.T) {
	ctx := context.Background()
	if _, err := (Client{}).LookupChannel(ctx, id); err == nil {
		t.Fatal("no key accepted")
	}
	for _, bad := range []string{"alexlive", "@", "UCshort", "user:"} {
		if _, err := (Client{APIKey: "k"}).LookupChannel(ctx, bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, err := (Client{APIKey: "k", Endpoint: "://bad"}).LookupChannel(ctx, id); err == nil {
		t.Fatal("bad endpoint accepted")
	}
	// the default transport and endpoint, with a cancelled context: no network
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := (Client{APIKey: "k"}).LookupChannel(cancelled, id); err == nil || strings.Contains(err.Error(), "k") && strings.Contains(err.Error(), "key=") {
		t.Fatalf("cancelled lookup: %v", err)
	}
	cases := map[string]roundTrip{
		"transport": func(*http.Request) (*http.Response, error) { return nil, errors.New("dial tcp: key=k") },
		"status":    answer(403, `{}`),
		"json":      answer(200, `{`),
		"two":       answer(200, `{"items":[{"id":"`+id+`"},{"id":"`+id+`"}]}`),
		"other id":  answer(200, `{"items":[{"id":"UCzzzzzzzzzzzzzzzzzzzzzz"}]}`),
		"huge":      answer(200, `{"items":[],"x":"`+strings.Repeat("a", maxBody)+`"}`),
		"read": func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: badBody{}}, nil
		},
	}
	for name, rt := range cases {
		_, err := Client{APIKey: "k", Transport: rt}.LookupChannel(ctx, id)
		if !errors.Is(err, errUnavailable) || strings.Contains(err.Error(), "key=") {
			t.Errorf("%s: %v", name, err)
		}
	}
	_, err := Client{APIKey: "k", Transport: answer(200, `{"items":[]}`)}.LookupChannel(ctx, id)
	if !errors.Is(err, facade4videostreaming.ErrYouTubeChannelNotFound) {
		t.Fatalf("none: %v", err)
	}
}
