# Videostreaming backend

Go domain module for this extension. Module path: `github.com/sneat-co/videostreaming/backend`
(the module is rooted here in `backend/`, not at the repo root — same shape as
`eventius/backend` and `togethered/backend`).

Built to the org standard
[`extension-backend-architecture.md`](https://github.com/sneat-co/sneat-specs/blob/main/standards/extension-backend-architecture.md):
the module depends on **`dal-go/dalgo` only**. It must not import `sneat-go-core`,
`sneat-core-modules`, or another extension's backend. Platform needs are
expressed as **ports** — small interfaces defined here — satisfied by
**adapters** that live in the host composition root (`sneat-go`).

This gets the module: no version treadmill against the kernel, independent
`backend/vX.Y.Z` releases, trivial testability (fake the port, no Firestore
emulator), and no public/private CI friction (a dalgo-only module builds
anywhere, no GOPRIVATE needed).

## What's here

Video streaming channels (approved layout, 2026-11-19): a global YouTube
channel record verified by a description code, its owners, linked Spaces,
write-only stream destinations (keys sealed through a host-bound
`SecretSealer`), custom backgrounds (references to the shared media module)
and the go-live resolution AskStage calls.

```
ext/videostreaming/platforms/youtube/channels/{channelID}
  …/destinations/{destinationID}   max 6, key sealed, orientation-tagged
  …/backgrounds/{backgroundID}     max 5, mediaID only
  …/streamEvents/{eventID}               audit, TTL on expiresAt (400 days)
```

| Package | What it is |
|---|---|
| `const4videostreaming` | Extension ID, collection names, caps, presets |
| `dto4videostreaming` | Requests, views, the contract §4 go-live shapes, fixed error codes, redacting `Secret`/`StreamTarget` |
| `dbo4videostreaming` | Stored shapes; `Validate()` holds the model limits |
| `dal4videostreaming` | Keys and queries |
| `facade4videostreaming` | Commands and the ports the host binds (`ports.go`) |
| `youtube4videostreaming` | API-key adapter of the `YouTube` port (channels.list) |
| `api4videostreaming` | HTTP routes under `/v0/videostreaming/` |
| `videostreamingext` | `NewRuntime` + options: what the host wires |

Ports the host binds: `SecretSealer` (platformcrypto.SecretBox),
`SpaceRoles`, `MediaLibrary` (sneat-images facade4media, plus a link adapter
for target type `videostreaming.channelBackground`), `YouTube` (or an API
key), optional `SpaceChannelLinks` (qnastage's Space-side copy), and an
`Authenticate` func for the API. Firestore rules: `firebase/policy.json`
makes `ext/videostreaming/**` server-only.

## Build & test

```bash
go build ./...
go test ./...
go vet ./...
```

## CI & versioning

`../.github/workflows/backend-ci.yml` runs strongo's Standard Go CI (lint ·
test · build) on every push/PR touching `backend/**`, and auto-tags the next
`backend/vX.Y.Z` on push to `main` from conventional-commit messages. Nothing
to configure — it inherits the org's `SNEAT_CI_READWRITE_TOKEN`.

## Where shared types go

If a type here turns out to be needed by more than one extension, it likely
belongs in the extension's contract module, not here — by default that's
`<id>/go.mod` in `sneat-co/sneat-ext-contracts`; a standalone `ext-<id>`
repo's `backend/` is the explicit-decision exception. See the architecture
doc's "decision ladder" for exactly which packages move (`dto4<id>`,
brief/read models, facade *interfaces*) versus which stay private to this
implementation (`dbo4<id>`, `dal4<id>`, facade *implementations*).
