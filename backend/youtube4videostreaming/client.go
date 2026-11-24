// Package youtube4videostreaming is the YouTube Data API adapter of the
// facade's YouTube port: channels.list?part=snippet with an API key (1
// quota unit a call), the same read path qnastage's showpurchase uses.
package youtube4videostreaming

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/sneat-co/videostreaming/backend/dto4videostreaming"
	"github.com/sneat-co/videostreaming/backend/facade4videostreaming"
)

// DefaultEndpoint is YouTube's channels.list.
const DefaultEndpoint = "https://www.googleapis.com/youtube/v3/channels"

// maxBody bounds the answer read (one channel's snippet is a few KB).
const maxBody = 1 << 20

// Client looks up public channels. APIKey is a YouTube Data API key (host
// secret); it travels only in the request query and is never logged.
type Client struct {
	APIKey    string
	Transport http.RoundTripper // default http.DefaultTransport
	Endpoint  string            // default DefaultEndpoint (tests use a fake)
	Timeout   time.Duration     // default 10 s
}

var _ facade4videostreaming.YouTube = Client{}

var errUnavailable = errors.New("youtube: lookup failed")

// LookupChannel takes "UC…", "@handle" or "user:name".
func (c Client) LookupChannel(ctx context.Context, idOrHandle string) (facade4videostreaming.YouTubeChannel, error) {
	var empty facade4videostreaming.YouTubeChannel
	if c.APIKey == "" {
		return empty, errors.New("youtube: no API key")
	}
	filter, value := "forHandle", idOrHandle
	switch {
	case dto4videostreaming.YouTubeChannelID.MatchString(idOrHandle):
		filter = "id"
	case strings.HasPrefix(idOrHandle, facade4videostreaming.UserLocatorPrefix) && len(idOrHandle) > len(facade4videostreaming.UserLocatorPrefix):
		filter, value = "forUsername", strings.TrimPrefix(idOrHandle, facade4videostreaming.UserLocatorPrefix)
	case !strings.HasPrefix(idOrHandle, "@") || len(idOrHandle) < 2:
		return empty, errors.New("youtube: an ID, an @handle or user:name")
	}
	endpoint, timeout, transport := c.Endpoint, c.Timeout, c.Transport
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	if timeout == 0 {
		timeout = 10 * time.Second
	}
	if transport == nil {
		transport = http.DefaultTransport
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return empty, err
	}
	u.RawQuery = url.Values{
		"part":   {"snippet"},
		"fields": {"items(id,snippet(title,description,customUrl))"},
		filter:   {value},
		"key":    {c.APIKey},
	}.Encode()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	res, err := transport.RoundTrip(req)
	if err != nil {
		return empty, errUnavailable // the URL (with the key) never goes into an error
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return empty, errUnavailable
	}
	var page struct {
		Items []struct {
			ID      string `json:"id"`
			Snippet struct {
				Title       string `json:"title"`
				Description string `json:"description"`
				CustomURL   string `json:"customUrl"`
			} `json:"snippet"`
		} `json:"items"`
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil || len(raw) > maxBody || json.Unmarshal(raw, &page) != nil || len(page.Items) > 1 {
		return empty, errUnavailable
	}
	if len(page.Items) == 0 {
		return empty, facade4videostreaming.ErrYouTubeChannelNotFound
	}
	item := page.Items[0]
	if filter == "id" && item.ID != idOrHandle {
		return empty, errUnavailable
	}
	return facade4videostreaming.YouTubeChannel{
		ID: item.ID, Title: item.Snippet.Title, Handle: item.Snippet.CustomURL, Description: item.Snippet.Description,
	}, nil
}
