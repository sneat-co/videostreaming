// Package dto4videostreaming holds the request and response shapes of the
// videostreaming facade and HTTP API, and the fixed error codes.
package dto4videostreaming

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
)

// Redacted is what every printed, logged or marshalled Secret shows.
const Redacted = "[redacted]"

// Secret holds a stream key in memory. It never prints, logs or marshals its
// value: fmt (every verb), slog and encoding/json all show Redacted. Only
// Reveal returns the value, for the one place that hands it to the video
// provider. It unmarshals from a JSON string, so a request can carry it.
type Secret string

// Reveal returns the plain value. Call it only to hand the key to the
// streaming provider or the cipher.
func (s Secret) Reveal() string { return string(s) }

// IsEmpty reports whether no key was given.
func (s Secret) IsEmpty() bool { return s == "" }

// String implements fmt.Stringer.
func (s Secret) String() string { return Redacted }

// GoString implements fmt.GoStringer.
func (s Secret) GoString() string { return Redacted }

// Format implements fmt.Formatter for every verb.
func (s Secret) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, Redacted) }

// LogValue implements slog.LogValuer.
func (s Secret) LogValue() slog.Value { return slog.StringValue(Redacted) }

// MarshalJSON never writes the value.
func (s Secret) MarshalJSON() ([]byte, error) { return json.Marshal(Redacted) }

// MarshalText never writes the value.
func (s Secret) MarshalText() ([]byte, error) { return []byte(Redacted), nil }

// UnmarshalJSON reads a JSON string.
func (s *Secret) UnmarshalJSON(b []byte) error {
	var v string
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*s = Secret(v)
	return nil
}

// StreamTarget is one decrypted RTMP destination, in memory only. It prints
// and logs its URL and never its key.
type StreamTarget struct {
	URL string `json:"url"`
	Key Secret `json:"key"`
}

// String implements fmt.Stringer.
func (t StreamTarget) String() string { return "{" + t.URL + " key:" + Redacted + "}" }

// GoString implements fmt.GoStringer.
func (t StreamTarget) GoString() string { return t.String() }

// Format implements fmt.Formatter for every verb.
func (t StreamTarget) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, t.String()) }

// LogValue implements slog.LogValuer.
func (t StreamTarget) LogValue() slog.Value {
	return slog.GroupValue(slog.String("url", t.URL), slog.String("key", Redacted))
}
