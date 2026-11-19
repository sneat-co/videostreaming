# Firestore TTL for videostreaming

Two kinds of videostreaming records carry an `expiresAt` timestamp that a
Firestore TTL policy should delete:

| Record | Path | `expiresAt` |
|---|---|---|
| Audit row | `ext/videostreaming/platforms/{platform}/channels/{channelID}/events/{eventID}` | `at` + 400 days, always set |
| Pending channel claim | `ext/videostreaming/platforms/{platform}/channels/{channelID}` | latest live claim expiry, **only while the channel is pending**; cleared when it is verified |

`firebase/policy.json` cannot declare TTL: the sneat-firebase rules composer
accepts only `serverOnlyExtension`, `indexes` (composite) and
`publicGlobalDocumentGets` from a product policy; TTL field overrides live in
sneat-firebase's own `firebase/policy/base-indexes.json` (`fieldOverrides` with
`"ttl": true`). So the TTL is either added there by a reviewed sneat-firebase
PR, or set by an operator with the commands below. Nothing here has been run.

## Collection-group overlap risk (read before enabling)

A Firestore TTL policy is set per **collection group and field**, not per path.
A policy on `events.expiresAt` deletes **every** document in **any**
collection named `events` anywhere in the database once its `expiresAt` is in
the past; the same holds for `channels.expiresAt`. Before enabling either:

1. List the other products' collections named `events` or `channels` (search
   all repos for collection constants and paths ending in `/events/` or
   `/channels/`).
2. For each, confirm it either has no `expiresAt` field or uses `expiresAt`
   with the same meaning ("delete me after this time").
3. If any conflicts, rename the videostreaming collection (for example
   `videostreamingEvents`) in `const4videostreaming` before enabling the
   policy; never enable a policy that would delete another product's data.

Found on 2026-11-19 (a source search for `= "events"` / `= "channels"`):
competios, chessraiders and sourcer declare an `events` collection. Check
their fields before enabling the `events` policy; if any uses `expiresAt`
differently, renaming the videostreaming audit collection needs founder
approval (it changes the approved layout).

Verified channels never carry `expiresAt` (the model's `Validate()` refuses
it), so a policy on `channels.expiresAt` never deletes a verified channel.

## Commands (operator; project from the deploy)

```sh
PROJECT=<firebase-project-id>

# Audit rows: delete 400 days after they were written.
gcloud firestore fields ttls update expiresAt \
  --collection-group=events --enable-ttl --project="$PROJECT"

# Abandoned pending claims: delete when the last code expired.
gcloud firestore fields ttls update expiresAt \
  --collection-group=channels --enable-ttl --project="$PROJECT"

# Check.
gcloud firestore fields ttls list --project="$PROJECT"
```

TTL deletion runs within about 24 hours of expiry, so the code never relies
on it: expired claims are ignored and pruned on the next claim, and a deleted
channel's audit rows are removed in batches by `DeleteChannel`.
