# Verify a release and recover traffic

[All documentation](../README.md) · **English** · [한국어](rollout.kr.md) · [Cloud Run](../cloud-run.md) · [Helper commands](commands.md) · [Credentials](credentials.md)

Use this procedure before an update, when a deployment loses its terminal connection, or when a player still sees the previous version. Start with the **read-only checks**. The two sections marked **Changes traffic** contain separate operator decisions. They do not run as part of this repository's helper.

## Record the baseline

Keep a short release note with the UTC time, service, region, current traffic, tested revision names and resolved image digests. Include the tested account policy, database name and client version. Record whether traffic was intended to follow future releases. Keep session data, credentials, private logs, account IDs, chat and database documents out of this note.

| Identifier | Where to find it | What can differ |
| --- | --- | --- |
| Git commit | `git rev-parse HEAD` on the builder | A developer checkout can contain uncommitted changes. The helper pulls on the three update paths. Record the resulting commit as well. |
| Candidate image | Digest from Cloud Build, Buildx metadata or the selected registry version | [Image selection](commands.md#update-sequence) can pick a build from another checkout. A tag can move. Keep the digest. |
| Cloud Run revision | Service traffic and revision details | Two revisions can use the same image with different environment, identity or secret references. A ready revision may receive zero ordinary traffic. |
| Web bundle | [Entry script URL and `X-MMS-Client-Version`](../architecture/assets.md#first-checks) | Changing only Go logic or deployment settings can leave this 32-character client ID unchanged. A browser tab can retain earlier assets. |
| Saved match | Room, round and [saved scoring rules](../architecture/scoring.md) | Reopening the same round can preserve previous settings. Compare a fresh room separately. |

For the steps below use Bash, `gcloud` and `jq`. Set and verify `PROJECT_ID` explicitly in the same shell. Raw `gcloud` commands here receive it directly. If you normally use [the helper's project file](commands.md#destination), check that the environment agrees with it. Set overrides for any service outside the default region and name.

```bash
export PROJECT_ID="${PROJECT_ID:?Set PROJECT_ID for the service you intend to inspect}"
export SERVICE="${SERVICE:-multiminesweeper}"
export REGION="${REGION:-asia-northeast3}"
./mms-cloudrun.sh project
git status --short
git rev-parse HEAD
./mms-cloudrun.sh status
```

Confirm the intended project and the names of the Cloud Run service (`multiminesweeper` by default) and public host (`multiminesweeper.cloud.run`). Use [the authentication guide](credentials.md#failure-map) if the service read fails. A failed read does not establish whether the update reached the service.

## Inspect the serving revisions

**Read only.** Run this in the same shell before and after a release. The first JSON object compares configuration with the last reported traffic. Each following object describes one revision receiving a positive share. The filters omit environment values, condition messages, URLs and container arguments. Keep shell tracing disabled if the session handles operational details.

```bash
(
  set -euo pipefail
  : "${PROJECT_ID:?}" "${SERVICE:?}" "${REGION:?}"
  target=(--project="$PROJECT_ID" --region="$REGION")
  state="$(gcloud run services describe "$SERVICE" "${target[@]}" \
    --format='json(metadata.generation,spec.traffic,status.observedGeneration,status.conditions,status.latestCreatedRevisionName,status.latestReadyRevisionName,status.traffic)')"
  jq '{
    generation: .metadata.generation,
    observed: .status.observedGeneration,
    ready: [.status.conditions[]? | select(.type == "Ready") | .status][0],
    created: .status.latestCreatedRevisionName,
    readyRevision: .status.latestReadyRevisionName,
    desired: [.spec.traffic[]? | {revisionName,latestRevision,percent,tag}],
    resolved: [.status.traffic[]? | {revisionName,latestRevision,percent,tag}]
  }' <<< "$state"
  revisions="$(jq -er '
    .status as $s |
    [$s.traffic[]? | select(.percent > 0) |
      .revisionName // (if .latestRevision then $s.latestReadyRevisionName else null end)
      // error("unresolved serving revision")] | unique[]' <<< "$state")"
  while IFS= read -r revision; do
    gcloud run revisions describe "$revision" "${target[@]}" \
      --format='json(metadata.name,metadata.creationTimestamp,status.imageDigest,status.conditions)' |
      jq -e '{
        revision: .metadata.name,
        created: .metadata.creationTimestamp,
        ready: [.status.conditions[]? | select(.type == "Ready") | .status][0],
        digest: .status.imageDigest
      }'
  done <<< "$revisions"
)
```

Read the fields together using the [Cloud Run service status](https://docs.cloud.google.com/run/docs/reference/rest/v1/namespaces.services) and [revision status](https://docs.cloud.google.com/run/docs/reference/rest/v1/namespaces.revisions) definitions.

| Field | Interpretation |
| --- | --- |
| `generation` and `observed` | The first is the requested configuration generation. Wait for the controller to report the same generation. An absent or older observation cannot confirm a completed change. |
| `ready` | Inspect the `Ready` condition. Wait while unknown or absent. For false, inspect the failed revision and its logs before deciding how to recover. |
| `created` and `readyRevision` | Compare the most recent creation with the latest revision that reached readiness. A new creation can fail while earlier revisions keep responding. |
| `desired` and `resolved` | Inspect fixed revision names, `latestRevision`, percentages and tags. A tag can give a revision a direct address even when its share is zero. The report follows ordinary service traffic. |
| `digest` | Compare the `sha256:…` suffix with the selected build. A missing digest, unresolved revision, empty serving set or incomplete result after a command failure is inconclusive. |

### Worked example

A deployment created revision C. Before sending another deployment, consider three observations on the same service.

| Created / latest ready | Resolved ordinary traffic | Next action |
| --- | --- | --- |
| C / B | A 100% | Check C's readiness, startup configuration, probe and logs. A successful visit to A cannot confirm C. |
| C / C | A 100%, C tagged at 0% | Check whether a previous rollback pinned A. A request to C's tag, if one exists, tests C separately. |
| C / C | A 85%, C 15% | Check both digests and client versions. Inspect compatibility in both directions before increasing C's share. |

A [traffic allocation](https://docs.cloud.google.com/run/docs/rollouts-rollbacks-traffic-migration) can persist across later deployments. A warning from the helper about an [already-serving image](commands.md#duplicate-warnings) permits the deploy to continue. Only the resulting traffic report tells you which ordinary destinations Cloud Run reports after the change. Existing requests can still be running on an earlier revision during the transition.

## Verify the game

1. Run the checks below against the default service URL. With a configured and verified domain, also run `./mms-cloudrun.sh check-domain`. The [four HTTP probes](commands.md#http-checks) send no game cookies. The URL lookup uses your Cloud CLI authentication. The expected 401 is for the signed-out profile.
2. Open a fresh test profile and inspect the session's signup mode, levels and client version. Confirm the entry module and CSS load. For a stale tab compare [requests served by different revisions](../architecture/assets.md#when-requests-reach-different-revisions). A missing module can produce 404. A server can supply its own bytes with `no-store` under an older directory.
3. On an approved test origin, open a guest practice board and leave. To verify multiplayer, use isolated test users in a test environment. Check a waiting seat, a three-second countdown, one private mark and reconnection. Matchmaking can involve real players on a public service.
4. Verify messages and restrictions with [the local integration exercise](../api/integration.md). Confirm stream format and reconnect behavior without sending a real broadcast or applying a real restriction. Keep [Cloud Run's WebSocket request timeout](https://docs.cloud.google.com/run/docs/triggering/websockets) in mind when interpreting a disconnect.
5. For a persistent failure identify the last working layer. A [healthy storage read](configuration.md#health-checks) leaves Google consent, writes, gameplay, streaming, DNS and client compatibility to check separately.

```bash
./mms-cloudrun.sh status
./mms-cloudrun.sh check
```

## Check a rollback candidate

If the incident includes bad writes, review [backups and data recovery](recovery.md) as well. Routing traffic to a known revision can leave the affected records in place.

**Read only.** Choose a specific previously tested revision of this service from the release record. Set `ROLLBACK_REVISION` in the current shell to its full name. The first command below lists names and requires an exact match. The second inspects its generation, readiness and resolved image.

```bash
(
  set -euo pipefail
  : "${PROJECT_ID:?}" "${SERVICE:?}" "${REGION:?}" "${ROLLBACK_REVISION:?}"
  target=(--project="$PROJECT_ID" --region="$REGION")
  gcloud run revisions list --service="$SERVICE" "${target[@]}" --format='value(metadata.name)' |
    grep -Fx -- "$ROLLBACK_REVISION"
  gcloud run revisions describe "$ROLLBACK_REVISION" "${target[@]}" \
    --format='json(metadata.name,metadata.generation,status.observedGeneration,status.conditions,status.imageDigest)' |
    jq -e '{
      revision: .metadata.name,
      generation: .metadata.generation,
      observed: .status.observedGeneration,
      ready: [.status.conditions[]? | select(.type == "Ready") | .status][0],
      digest: .status.imageDigest
    }'
)
```

Before routing to this revision, check the following.

- Compare its digest with the recorded working build. Check the runtime account, Firestore database, database access, current secret availability and the OAuth configuration used by that release. Cloud Run's [rollback procedure](https://docs.cloud.google.com/run/docs/rollouts-rollbacks-traffic-migration) does not repeat deployment health checks or validate those dependencies.
- Check [data compatibility](../architecture/storage.md#saved-data-compatibility). A reader for old data in the new version proves only one direction. An older binary must also tolerate records the newer version has already written. Review room encodings, achievement claims, wallet transactions and active moderation records.
- A traffic change leaves stored data, delivered messages, credited coins, shared IAM grants and published images in place. Do not replay a gift or restore a database as a side effect of a code rollback. Follow [the lost-response checks](../api/errors.md#when-a-response-is-lost) before a separate retry decision.
- A previous traffic split needs its recorded allocation. Sending 100% to a single revision replaces that allocation. Coordinate other releases before making a change.

## Changes traffic — pin one revision

Use this **only after deciding to route all ordinary requests to the verified revision**. If the candidate lookup failed, its configuration is incompatible or the destination is uncertain, stop at the read-only investigation. This command changes production routing when pointed at production.

```bash
(
  set -euo pipefail
  : "${PROJECT_ID:?}" "${SERVICE:?}" "${REGION:?}" "${ROLLBACK_REVISION:?}"
  [[ "$ROLLBACK_REVISION" =~ ^[a-z]([a-z0-9-]*[a-z0-9])?$ ]] || exit 1
  gcloud run services update-traffic "$SERVICE" --project="$PROJECT_ID" --region="$REGION" \
    --to-revisions="$ROLLBACK_REVISION=100"
  ./mms-cloudrun.sh status
)
```

Run the [serving report](#inspect-the-serving-revisions) and [game checks](#verify-the-game) again. A successful rollback can leave `latestReadyRevisionName` pointing at a different build. Keep the service pinned until you have verified the replacement.

## Changes traffic — follow the latest revision

Use this separate choice **only after confirming the intended fixed build is the latest ready revision** and that future deployments should receive all ordinary traffic automatically. Running it immediately after a rollback can reintroduce the problem. For a deliberate split or another fixed target, use the [traffic command reference](https://docs.cloud.google.com/sdk/gcloud/reference/run/services/update-traffic) with the approved allocation.

```bash
(
  set -euo pipefail
  : "${PROJECT_ID:?}" "${SERVICE:?}" "${REGION:?}"
  gcloud run services update-traffic "$SERVICE" --project="$PROJECT_ID" --region="$REGION" --to-latest
  ./mms-cloudrun.sh status
)
```

Verify actual traffic and the game again. Record the time, resolved revisions, allocation, digest, client version and any unresolved symptoms. If a terminal disconnects during either change, re-read traffic before repeating an action. [Review the helper's partial effects](commands.md#where-a-failure-leaves-you) before deciding whether any build or deploy is still needed.
