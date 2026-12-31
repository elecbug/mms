# Backups and data recovery

[All documentation](../README.md) · **English** · [한국어](recovery.kr.md) · [Storage](../architecture/storage.md) · [Server configuration](configuration.md) · [Recover traffic](rollout.md)

Start by identifying the data that should be present. A healthy database at the wrong path can look like a new installation. A rollback to a previous application revision can leave the same data in place. A restore to an earlier time can undo valid changes made since then.

[Choose a path](#choose-a-path) · [File rehearsal](#rehearse-a-file-restore) · [Firestore inventory](#inspect-firestore-recovery-options) · [Check a candidate](#check-a-recovery-candidate) · [Reopening](#before-reopening)

## Choose a path

| Observation | Check first | Next decision |
| --- | --- | --- |
| Only one browser lost a login | [Session and cookie](../api/http.md#cookies), browser profile, expected origin and recent password changes | Verify with a fresh session using the player's normal login method. Avoid a database change for a tab problem. |
| Accounts appear absent after starting the server differently | Actual backend, current directory, absolute file path or volume, project and database ID | Compare [where settings came from](configuration.md#where-settings-come-from). Stop writes to an unintended destination before reconciling changes. |
| A release contains a client or game bug | [Serving revision and bundle](rollout.md#record-the-baseline), current readers of stored data | Assess a compatible application rollback. Verify whether the attempted release already changed stored records. |
| A deletion or faulty write is confirmed | Earliest affected UTC time, last known good time, scope and subsequent legitimate writes | Keep the current source available for comparison. Investigate an isolated recovery candidate. |

Record the source identifier, storage backend, release revision, environment, observation time and expected result. Confirm the planned recovery point and the time available for restoration with the operator. Keep account documents, personal messages, login material and raw backups out of tickets, Git, screenshots, image builds and public test servers. [Readable names and credential records](../architecture/storage.md#what-an-account-document-reveals) can be present in copies.

## Rehearse a file restore

Run on a Unix-like development machine with Python 3.10 or newer, the [Go toolchain and dependencies](../testing.md#test-targets) available locally and loopback access. The [exercise](../../tests/file_recovery.py) accepts **no path, login or server argument**. It builds this checkout with module downloads disabled and starts the binary in a private temporary directory. Each process receives only the exercise's settings and uses a separate working directory from the repository. It never opens the checkout's normal `var/mms.db` or loads its `.env`.

```bash
python3 tests/file_recovery.py
```

The driver starts six short-lived processes in sequence on the same loopback address. It keeps three simulated browser cookie jars in memory. It sends SIGTERM and waits for a successful exit before copying a file or opening the same path again. Only working copies are opened. The snapshot is left alone until the exercise compares its bytes again and removes the temporary directory.

| Start | Database | Expected result using [session discovery](../api/http.md#get-apiauthsession) |
| ---: | --- | --- |
| 1 | Original | Create `EarlyCat` and confirm the session. After shutdown make a snapshot and compare every byte. |
| 2 | Original | `EarlyCat` still works. Create `LateCat` after the snapshot. |
| 3 | New empty path | `/healthz` succeeds. Neither existing cookie identifies a guest here. |
| 4 | Fresh working copy of the snapshot | Only `EarlyCat` exists. Create `CopyCat` in this branch. |
| 5 | Reopen the working copy | `EarlyCat` and `CopyCat` work. `LateCat` is absent. |
| 6 | Reopen the original | `EarlyCat` and `LateCat` work. `CopyCat` is absent. The saved snapshot bytes are unchanged. |

Expect four `PASS` lines at the end and exit code zero. This checks stopped copies, session visibility, independent writes and restarts with synthetic records. It does not inspect existing files or validate every stored collection.

### Using a stopped copy

1. Resolve the application's working directory and the absolute source path before stopping it. The [file adapter](../../internal/storage/file.go) creates missing parent directories and can initialize a missing file. The direct default is `var/mms.db`. [Compose](packaging.md#local-container) normally mounts a volume at `/app/var` and uses `/app/var/mms.db`. Check the actual mount and project.
2. Coordinate a write stop. Wait for the serving process to exit. Confirm the expected source file already exists and is nonempty. Leave the original in place. If it is missing, check the path, working directory and mount before starting anything.
3. Copy the stopped file to a new protected destination. Compare the complete copy before opening it. Record the time and source revision. Keep the verified snapshot separate and make a second writable copy for testing. A regular file copy during writes is outside this procedure.
4. Start one compatible server against the **working copy** in isolation with explicit settings and no public traffic. Even a read via a normal account can cause [legacy data migration](../architecture/storage.md#older-records). Keep migrations out of the preserved snapshot.
5. Check representative data and deadlines before considering a change of destination. [Health checks](configuration.md#health-checks) confirm a successful storage operation even when the probe document is absent. If the restored data is unexpected, stop the test instance and start again with a new copy.

The local file, a Compose volume and a Firestore database use different locations and representations. Changing `MMS_DB_BACKEND` does not migrate data. Cloud Run [requires Firestore](../../cmd/server/config.go) in this application.

## Inspect Firestore recovery options

The [deployment helper](../../mms-cloudrun.sh) can create a database, grant access and request TTL policies during `setup`. It does not create backup schedules or enable point-in-time recovery. A registry image contains the server and client assets. Account and room data live in the configured database.

**Read-only cloud commands.** Use Bash, `jq` and an authenticated gcloud CLI with metadata access. Set `PROJECT_ID` to the confirmed project ID. Set `MMS_FIRESTORE_DATABASE` if the source differs from `mms-game`. Verify these against the serving revision first. This assumes the source database still exists. The commands query the [database](https://docs.cloud.google.com/sdk/gcloud/reference/firestore/databases/describe), [schedules](https://docs.cloud.google.com/sdk/gcloud/reference/firestore/backups/schedules/list), [backups in its location](https://docs.cloud.google.com/sdk/gcloud/reference/firestore/backups/list) and [TTL policies](https://docs.cloud.google.com/sdk/gcloud/reference/firestore/fields/ttls/list). They read metadata and do not request application documents.

```bash
(
  set -euo pipefail
  project="${PROJECT_ID:?Set PROJECT_ID for the source project}"
  db="${MMS_FIRESTORE_DATABASE:-mms-game}"
  info="$(gcloud firestore databases describe --project="$project" --database="$db" \
    --format='json(name,uid,type,locationId,pointInTimeRecoveryEnablement,earliestVersionTime,versionRetentionPeriod)')"
  jq . <<<"$info"
  source="$(jq -er '.name | strings | select(length > 0)' <<<"$info")"
  uid="$(jq -er '.uid | strings | select(length > 0)' <<<"$info")"
  location="$(jq -er '.locationId | strings | select(length > 0)' <<<"$info")"
  gcloud firestore backups schedules list --project="$project" --database="$db" \
    --format='json(name,retention,dailyRecurrence,weeklyRecurrence)'
  gcloud firestore backups list --project="$project" --location="$location" --format=json |
    jq --arg name "$source" --arg uid "$uid" \
      '[.[] | select(.database == $name) |
        {name, state, snapshotTime, expireTime, sameDatabase: (.databaseUid == $uid)}]'
  gcloud firestore fields ttls list --project="$project" --database="$db" \
    --format='json(name,ttlConfig.state)'
)
```

Read the four outputs in order.

1. Confirm `name`, `uid`, `type` and `locationId` from the [database resource](https://docs.cloud.google.com/firestore/docs/reference/rest/v1/projects.databases). The database location can differ from the Cloud Run region. Read `earliestVersionTime` again before using a historical time. It advances.
2. Check the [schedule](https://docs.cloud.google.com/firestore/docs/reference/rest/v1/projects.databases.backupSchedules) cadence and retention. A configured schedule by itself gives no evidence of a completed backup.
3. The command filters to the source resource name and computes `sameDatabase` by comparing the system identifiers in the [backup metadata](https://docs.cloud.google.com/firestore/docs/reference/rest/v1/projects.locations.backups). For the current database, look for `true`, `READY`, a suitable `snapshotTime` and an unexpired `expireTime`. A false result can indicate an earlier database under a reused name. Establish its identity separately.
4. Compare `expiresAt` and policy states with the [nine TTL collection groups](../architecture/storage.md#three-kinds-of-expiry). Record policies for the intended destination too. An empty list after a successful read and a failed authorization check have different meanings. The script stops on errors.

If the source has already been deleted, the first command will fail. Obtain its last verified database ID, UID and location from the operational record. Use the [backup listing command](https://docs.cloud.google.com/sdk/gcloud/reference/firestore/backups/list) with that location and check the source fields before considering a candidate. Avoid running `setup` as a diagnostic. It can create an empty database for a missing name.

### Select a recovery point

| Option | What to verify |
| --- | --- |
| [Scheduled backup](https://docs.cloud.google.com/firestore/native/docs/backups) | Pick a completed backup from before the incident. [Restore](https://docs.cloud.google.com/sdk/gcloud/reference/firestore/databases/restore) creates a separate database at the backup's location. The backup includes data and index configuration. Recheck TTL policies and any Firebase Security Rules separately because they are excluded. |
| [Historical versions](https://docs.cloud.google.com/firestore/native/docs/pitr) | Inspect the actual available window first. With point-in-time recovery enabled the retained history can grow to seven days. Enabling it now cannot recreate older missing history. |
| [Clone at a timestamp](https://docs.cloud.google.com/sdk/gcloud/reference/firestore/databases/clone) | Use a past whole UTC minute within the available window. Cloning a point older than one hour requires point-in-time recovery on the source. The destination is created in the same location as the source. |

For example, suppose the first bad write was at **12:07:24 UTC**. A candidate at **12:07:00** on the same date is earlier. Check that it is still available and verify there were no previous bad writes. A legitimate award at **12:07:10** and later account changes need reconciliation even though they precede detection. A scheduled backup from the previous night leaves a longer interval to examine. Record an absolute timestamp with date and UTC offset for an actual operation.

Recovery can create billable resources and additional copies of player data. Choose a new, isolated destination and agree on access and cleanup before authorizing a restore or clone. None of the inventory commands performs those writes.

## Check a recovery candidate

Compare related records at one consistent point. Copying just one collection can produce a state that normal transactions would never commit. Use controlled test identities in the isolated environment. Keep the preserved source and the chosen snapshot intact.

| Area | Verify together | Risk after an older restore |
| --- | --- | --- |
| [Accounts](../architecture/accounts.md) | Credential, two Google owner records when linked, session keys, current role configuration and account deletion history | A revoked session, old binding or deleted user can reappear. Reconcile access decisions before admitting players. |
| [Wallet and history](../architecture/progress.md) | Match outcome, settled coins, purchases, claims, recipient inventory, mail and gift receipt | An accepted transaction can disappear. A second credit can result from replaying it without checking [the original outcome](../api/errors.md#when-a-response-is-lost). |
| [Moderation](../architecture/moderation.md) | Decisions, report index, target notices, restrictions, lifts, deletions and evidence lifetimes | A lifted restriction can return, an active one can disappear or already removed evidence can reappear. Restrict access during review. |
| [Announcements](../architecture/notifications.md) | Feed, removals, member cursors, inbox and active deadlines | A withdrawn post or already acknowledged popup could be visible again. Review maintenance notices before reconnecting clients. |
| [Matches](../architecture/rooms.md) | Room, queue entry, scoring rules, seats and result receipts | Saved clocks still use real time. An old connected flag cannot establish a current lease, a live socket or an unsettled result. |

## Before reopening

- Account for good writes after the cut. Keep a private record of unresolved outcomes, who will review them and the acceptable data gap. Check original deadlines, active restrictions and recent deletions. A stored timestamp continues to age while a backup sits on disk.
- For Firestore, verify the database ID and service account access explicitly. The helper's [IAM condition](../../mms-cloudrun.sh) includes the database path. A grant for the old ID may leave a new ID inaccessible. Inspect destination TTL policies, index readiness, relevant rules and backup settings.
- Test with one isolated instance and controlled users. Run [readiness checks](configuration.md#health-checks), then sign in, inspect a known profile and inbox, use a disposable public room, reconnect and verify one settlement. A fresh room can succeed on an empty database, so include a record expected from **before** the cut.
- Keep active writers on a single authoritative store. Account for old revisions, open game sockets and long-lived subscriptions when changing destinations. [Traffic recovery](rollout.md#check-a-rollback-candidate) can route calls back to a revision whose configuration still points to the previous store.
- Keep the reopening decision separate from the rehearsal. Record the verified destination, revision, recovery time, operator, limitations and follow-up removal or retention of temporary copies. A failed validation is a reason to keep the candidate isolated.
