# Firestore TTL for videostreaming

Two kinds of videostreaming records carry an `expiresAt` timestamp that a
Firestore TTL policy should delete:

| Record | Path | `expiresAt` |
|---|---|---|
| Audit row | `ext/videostreaming/platforms/{platform}/channels/{channelID}/streamEvents/{eventID}` | `at` + 400 days, always set |
| Pending channel claim | `ext/videostreaming/platforms/{platform}/channels/{channelID}` | latest live claim expiry, **only while the channel is pending**; cleared when it is verified |

`firebase/policy.json` cannot declare TTL: the sneat-firebase rules composer
accepts only `serverOnlyExtension`, `indexes` (composite) and
`publicGlobalDocumentGets` from a product policy; TTL field overrides live in
sneat-firebase's own `firebase/policy/base-indexes.json` (`fieldOverrides` with
`"ttl": true`). So the TTL is either added there by a reviewed sneat-firebase
PR, or set by an operator with the commands below. Nothing here has been run.

## Collection-group overlap risk (read before enabling)

A Firestore TTL policy is set per **collection group and field**, not per path.
A policy on `streamEvents.expiresAt` deletes **every** document in **any**
collection named `streamEvents` once its `expiresAt` is in the past; the same
holds for `channels.expiresAt`. Before enabling either, confirm no other
module has a collection of that name with an `expiresAt` of another meaning.

Checked on 2026-11-19 (read-only source search over `~/projects/sneat-co` and
`~/projects/github.com/sneat-co`, worktrees excluded):

- `streamEvents`: no other collection of that name. The audit collection was
  renamed from `events` (founder, 2026-11-19: "Rename to streamEvents
  (Recommended)") because competios, chessraiders and sourcer have `events`.
- `channels`: no other `channels` collection in Go or TypeScript sources; the
  only other hit is sneat-go-core's `firestorepolicy/videostreaming_placement_test.go`,
  which is about this module.

Re-run the search before enabling if new modules have landed.

Verified channels never carry `expiresAt` (the model's `Validate()` refuses
it), so a policy on `channels.expiresAt` never deletes a verified channel.

## Commands (operator; project from the deploy)

```sh
PROJECT=<firebase-project-id>

# Audit rows: delete 400 days after they were written.
gcloud firestore fields ttls update expiresAt \
  --collection-group=streamEvents --enable-ttl --project="$PROJECT"

# Abandoned pending claims: delete when the last code expired.
gcloud firestore fields ttls update expiresAt \
  --collection-group=channels --enable-ttl --project="$PROJECT"

# Check.
gcloud firestore fields ttls list --project="$PROJECT"
```

TTL deletion runs within about 24 hours of expiry, so the code never relies
on it: expired claims are ignored and pruned on the next claim, and a deleted
channel's audit rows are removed in batches by `DeleteChannel`.
