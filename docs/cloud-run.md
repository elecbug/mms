# Deploy MultiMinesweeper to Google Cloud Run

**English** · [한국어](cloud-run.kr.md)

[README](../README.md) · [Deployment script](../mms-cloudrun.sh) · [Command reference](operations/commands.md) · [Startup and restart](operations/configuration.md) · [Failure recovery](operations/commands.md#where-a-failure-leaves-you)

The target URL is `https://multiminesweeper.cloud.run`. Deploy the Cloud Run service as `multiminesweeper` and verify it at its default URL. Then run `domain-check` in the target project to check whether you can map `multiminesweeper.cloud.run` to the service. See [Cloud Run custom URLs](https://docs.cloud.google.com/run/docs/custom-urls).

| Setting | Default |
| --- | --- |
| `REGION` | `asia-northeast3` (Seoul) |
| `SERVICE` | `multiminesweeper` |
| `MMS_DOMAIN` | `multiminesweeper.cloud.run` |
| `MMS_FIRESTORE_DATABASE` | `mms-game` (dedicated Firestore database in Native mode) |
| Build and runtime service accounts | `mms-build` and `mms-run` |

## 1. Check and prepare the project

If `Services.GetService` fails with `UNAUTHENTICATED` or `ACCESS_TOKEN_TYPE_UNSUPPORTED`, use [the credential checks](operations/credentials.md#when-cloud-run-rejects-the-credential) before running setup or modifying IAM.

In Google Cloud Shell, select a project with billing enabled. Run these commands from **the root of this repository**. If `.PROJECT_ID` already exists, check its contents before overwriting it. The `PROJECT_ID` environment variable takes precedence over the file. If you override any defaults, use the same values for setup and subsequent deployments.

```bash
gcloud config get-value project > .PROJECT_ID
./mms-cloudrun.sh project
./mms-cloudrun.sh billing
./mms-cloudrun.sh files
```

Check the project ID, billing status and list of files to upload. [Compare the preview with Go's build inputs](operations/packaging.md#quick-checks) before a source build. The `setup` command requires permission to enable APIs, create service accounts and a database, change IAM bindings, and configure time-to-live (TTL) policies. It creates resources that may incur charges.

```bash
./mms-cloudrun.sh setup
```

- The script grants `roles/run.builder` to `mms-build`. It grants `mms-run` the `roles/datastore.user` role only on the selected database. The runtime uses Application Default Credentials. Keep service account key files out of the upload. Browsers need no direct Firestore access. See [Manage Firestore databases](https://firebase.google.com/docs/firestore/manage-databases) and [Firestore IAM](https://docs.cloud.google.com/firestore/native/docs/security/iam).
- The script enables TTL on `expiresAt` in `mms_sessions`, `mms_attempts`, `mms_nonces`, `mms_rooms`, `mms_queue`, `mms_presence`, `mms_chat_blocks`, `mms_reports` and `mms_moderation`. The app rejects expired documents even before Firestore deletes them. Accounts and match records live in separate collections. See [Firestore TTL](https://firebase.google.com/docs/firestore/ttl).
- The deployer needs permission to deploy Cloud Run services from source, the Service Usage Consumer role, and permission to use both service accounts. Public access also requires permission to disable the invoker IAM check, and the organization policy must allow that change. See [Source deployment permissions](https://docs.cloud.google.com/run/docs/deploying-source-code) and [Public access](https://docs.cloud.google.com/run/docs/authenticating/public).

## 2. Choose a sign-in and registration policy

**New accounts require a Google web client ID.** Signing in never creates an account. With the default `open` policy, players choose **Create account** at the bottom of the sign-in window and verify their Google account to receive a random nickname. The `invite` policy also requires an invitation code after Google verification. The `closed` policy hides **Create account** and blocks registration. Existing members can still sign in. Without a client ID, players can join as guests or sign in with an existing password.

Set the variables in the shell you use for deployment. The deployment script ignores the local `.env` file.

| Registration policy | Command to run before deployment |
| --- | --- |
| Allow registration with Google | `export MMS_SIGNUP_MODE=open` |
| Disable new registrations | `export MMS_SIGNUP_MODE=closed` |
| Require an invitation code | Run `./mms-cloudrun.sh invite`, then execute the `export` commands it prints. |

When `invite` prompts you, enter eight characters using Latin letters and digits. The code is case-sensitive and the prompt hides your input. The command creates a new version of `mms-invite` in Secret Manager and grants the runtime account read access to that secret. Deploy with `MMS_SIGNUP_MODE=invite` and `MMS_INVITE_SECRET=mms-invite:VERSION_NUMBER`. To rotate the code, select the new version and run `deploy` again. See [Configure secrets in Cloud Run](https://docs.cloud.google.com/run/docs/configuring/services/secrets).

### Google sign-in

1. Configure the consent screen in Google Auth Platform and create an OAuth client of type **Web application**. If the app is in testing, add the Google accounts you plan to use as test users. See [Set up a Google web client](https://developers.google.com/identity/gsi/web/guides/get-google-api-clientid).
2. Add `https://multiminesweeper.cloud.run` to the authorized JavaScript origins. To test the default Cloud Run URL, also add the HTTPS origin printed by `./mms-cloudrun.sh url`. For local development, use `http://localhost:8080`. Omit paths and query strings.
3. Replace `YOUR_WEB_CLIENT_ID` with the web client ID and run the regular `deploy` command in the next section. You do not need a client secret.

```bash
export MMS_GOOGLE_CLIENT_ID='YOUR_WEB_CLIENT_ID'
```

The server validates the ID token’s signature, issuer, audience, timestamps, verified email status, and single-use nonce. Registration and account linking require a Gmail or Google-managed Workspace account. The server identifies members by their Google account identifier (`sub`). It never links accounts automatically based on email alone. See [Verify Google ID tokens](https://developers.google.com/identity/gsi/web/guides/verify-google-id-token).

- Each verification request is valid for one action in one browser session and expires after 10 minutes. This applies to registration, account linking, sign-in, password setup and recovery, and account deletion. Verification results are single-use. The `mms_google` collection stores hashes of Google account IDs and email addresses to prevent duplicate links.
- Members can keep signing in with Google alone or [add a sign-in ID and password](guide.md#add-or-manage-sign-in-methods) in **Account → Set up ID and password**. This requires verifying the same Google account again. The ID becomes the public nickname. The permanent **Account ID** stays the same, so `MMS_ADMIN_ID` needs no change. Other devices sign out.
- To add Google to an existing account, sign in with your ID and password and select **Account → Add Google account**. Verify the Google account and enter your current game password. This works even when registration is closed.
- To change a linked Google account, set up a password if needed and select **Account → Switch account**. Adding or replacing a link signs you out on other devices. To reset an existing password, select **Sign in → Forgot password?**, verify the linked Google account again, and set a new password. A reset ends all sessions.
- The [Google sign-in button](screenshots/google-login.en.png) loads only in a same-origin frame at `/google.html`. If a proxy adds security headers, make sure this document can load the Google script, button frame, inline styles, and `data:` logo. Keep the policies for other pages intact. If a blank white rectangle appears, check the browser console for blocked styles. If the sign-in window reports an error, check the OAuth client ID and authorized origins. See [Google button setup](https://developers.google.com/identity/gsi/web/guides/get-google-api-clientid).
- Before disabling the integration, give Google-only members time to set up an ID and password so they can still sign in. Then run `export MMS_GOOGLE_CLIENT_ID=''` and redeploy. This disables registration, Google sign-in, account linking, password setup and recovery.

### Optional administrator

You can designate one administrator. Sign in and select **your nickname in the lobby → Account → Account ID**. Copy the immutable game account ID exactly. It contains 16–128 case-sensitive characters from `[A-Za-z0-9_-]`. Nicknames and Google IDs cannot be used.

Set `export MMS_ADMIN_ID='YOUR_GAME_ACCOUNT_ID'` before a regular `deploy`. Omitting the variable keeps the current Cloud Run setting. To revoke access, run `export MMS_ADMIN_ID=''` and redeploy. A `deploy --source-only` always preserves the setting.

The administrator can wear any cosmetic without earning the associated achievement. Use [Customize cat → Gifts](cosmetics.md#administrator-access-and-gifts) to send coins or any item except the Admin badge. Use **Inbox → Send message** for private messages and [announcements](guide.md#inbox). Address gifts and private messages by nickname or case-sensitive account ID. Standard announcements reach all current members. Live announcements reach members connected at publication. Set a delivery deadline in your browser’s time zone to include members who connect before then, including new signups. Both announcement types can include guests. Revoking administrator access leaves deliveries intact.

## 3. Deploy from source and verify the service

```bash
./mms-cloudrun.sh deploy
./mms-cloudrun.sh status
./mms-cloudrun.sh url
./mms-cloudrun.sh check
```

The `deploy` command sends the current checkout to Cloud Build, which uses the [Dockerfile](../Dockerfile). The upload excludes the local database, `.env`, `.PROJECT_ID`, and test files. Deployment does not migrate existing local games or accounts to Firestore.

The lobby and Google sign-in page load fresh HTML. The entry scripts use the full embedded bundle version. Imported modules, styles, fonts and the lobby image use versions based on their contents and local dependencies. Updating one script lets the browser reuse unrelated files from the previous release.

An open tab checks the version on session and presence requests. After an update, select **Reload to update** in the lobby. This keeps matches and open dialogs uninterrupted. Tabs opened before version checks were introduced need one normal reload.

A full deployment selects request-based billing with `--cpu-throttling`. Source-only and image updates keep the existing billing mode. Each instance gets 1 CPU, 512 MiB of memory, and up to 80 concurrent requests. The service scales from 0 to 3 instances. An instance must pass the `/healthz` startup check, which includes a Firestore read. The `check` command tests the default `.run.app` URL. It expects HTTP 200 for the lobby, health check, and session lookup, and HTTP 401 for a signed-out request for match stats.

### Online players and match stats

See [storage and retention](architecture/storage.md) for every document group, what is readable inside an account record and how item deadlines differ from database cleanup.

The lobby estimates how many browsers have viewed the game in the last 90 seconds. A visible tab requests a count about every 30 seconds. It can include `X-MMS-Presence: 1` in `POST /api/notifications`, including on entry or return. A [separate count](api/http.md#post-apipresence) through `POST /api/presence` covers intervals without a timely combined reply. Counting only that route misses some visits. Tabs on the same host share a temporary cookie. Separate devices and browser profiles count individually.

Each instance [merges activity on demand](architecture/presence.md#merge-procedure) on a ten-second schedule. It reads `mms_presence/online`, drops expired entries and skips writes when the record is unchanged. A request canceled mid-merge can leave the next visit eligible to retry immediately. This single document holds up to 10,000 temporary key hashes and timestamps. Use separate metrics for real-time user analytics.

To add just the new presence TTL policy to an existing project, verify the target project and database, then run the following command. The next merge excludes expired entries even if Firestore has yet to delete the document. A cached reply can still include them. See the [two-server example](architecture/presence.md#two-servers-two-browsers). See [Configure Firestore TTL](https://firebase.google.com/docs/firestore/ttl).

```bash
gcloud firestore fields ttls update expiresAt \
  --project="${PROJECT_ID:-$(cat .PROJECT_ID)}" \
  --database="${MMS_FIRESTORE_DATABASE:-mms-game}" \
  --collection-group=mms_presence --enable-ttl --async
```

The `mms_stats` collection stores each member’s score summary, last 10 matches, public match win streaks, coin balance, [inventory and saved outfits](cosmetics.md). The `ai` field on the same document keeps separate totals and the last 10 matches with AI. **Do not enable document TTL on this collection.** For older accounts, the app calculates score summaries from the matches still on file when it reads the record. It saves the totals with the next player-only result, so no batch migration is needed.

### Inbox and announcements

To choose the right audience and delivery cutoff for maintenance, use the [timeline and verification steps](architecture/notifications.md#a-timed-maintenance-example).

Leave TTL disabled on `mms_inbox`, `mms_announcements` and `mms_announcement_removals`. Each inbox stores the latest 100 entries with message text, item keys or coin amounts, timestamps and individual delivery and read status. Deleting an account removes its inbox. The server keeps coin gift receipts in `mms_attempts` for 24 hours to prevent duplicate credits on retries.

For live announcements, `POST /api/auth/announcement` accepts an optional `deliveryUntil` value in Unix milliseconds. The server requires a future timestamp and `live: true`. Omit the deadline for delivery only to current connections. At the deadline, delivery and alerts stop. Already delivered entries remain in member inboxes under the usual 100-entry limit.

`GET /api/announcements/latest` returns the member’s newest unexpired announcement without changing read status. The inbox retains the latest announcement without a deadline in `LobbyPost`. It also keeps up to 100 timed entries in `TimedLobby` so the lobby can restore an earlier announcement when a newer one expires.

Only the administrator can list retained announcements with `GET /api/announcements` and delete one with `POST /api/announcements/delete`. Send `{"key":"<announcementKey>"}` using the string from the selected entry. Each recipient’s inbox assigns its own local `id`.

The [announcement service](../internal/account/announcements.go) keeps these records in `mms_announcements`.

- `history` keeps the last 100 standard announcements. Signup records the current standard announcement number from `latest` to skip earlier posts. Members import newer posts in order while connected or on their next visit.
- `live_history` keeps up to 100 recent live announcements for the administrator, including expired posts.
- `feed` keeps the last 100 live announcements without deadlines and guest-inclusive standard announcements combined, plus up to 100 timed posts and 100 deletion events. Only unexpired timed announcements qualify for delivery on connection. The server removes expired posts from the feed on its next write. An account-level cursor prevents duplicate delivery across tabs and instances.
- `removals` tracks the deletion revision and a batch of up to 100 removed keys. The server [applies deletions](../internal/account/announcement_removal.go) when it next loads a mailbox, including older inboxes. If an inbox’s revision predates the batch, the server checks its retained keys against permanent, per-key markers in `mms_announcement_removals`. These markers contain no message text.
- `cursor_key` is a server-only random key for [notification checks](api/notifications.md). The first check initializes it once per database. Keep it outside logs and exports for support, and protect access to backups. Existing database permissions suffice.

If 100 alerts await display, new gifts and private messages to that member fail. Standard announcements can still be imported as space opens while they remain in `history`. The page retries eligible live entries still retained in the feed while it continues checking. Earlier versions keep a temporary queue of up to 200 live announcements per stream. A new connection can still retrieve unexpired timed posts from `feed`.

Visible pages call `POST /api/notifications`. For a member the server returns counters and a deletion revision so tabs refresh their inbox and lobby even if the latest local ID stays the same. A tab reserves one alert for up to 30 seconds and acknowledges it after display. If it disconnects before the acknowledgement reaches the server, the alert becomes available again after that interval.

Guests and signed-out visitors check the public feed on the same endpoint. **Include active guests** makes the announcement public to connected guests and, if a deadline is set, to guests who arrive or reload before the deadline. On deletion or reconnect, the server sends removal keys only for guest-visible announcements. Guests have no inbox or read receipts. The browser stores the last timed alert number to suppress repeat banners.

## 4. Map multiminesweeper.cloud.run

```bash
./mms-cloudrun.sh domain-check
./mms-cloudrun.sh domain
./mms-cloudrun.sh domains
./mms-cloudrun.sh check-domain
```

The `domain-check` command runs a `--dry-run` check. The `domain` command repeats the preflight check before requesting the mapping. When the mapping is ready, `check-domain` verifies that it points to the intended service and repeats the HTTP checks at the public URL. See [Cloud Run domain mapping commands](https://docs.cloud.google.com/sdk/gcloud/reference/beta/run/domain-mappings/create).

Browsers keep cookies separate for each host. Open the same `multiminesweeper.cloud.run` URL in two to four browser profiles. Verify that members can sign in, invite one another, start a match when everyone is ready, reconnect after a refresh, and see updated match stats. Sign in to the same account in two browsers that allow Google sign-in. Change the language and cat outfit on one device and refresh the other to verify that the changes appear.

Check the [lobby choices](guide.md#finding-a-match) in separate browser profiles.

- In **Public match → Find opponents**, queue one guest for Normal and another for Hardcore. Firestore keeps a separate `mms_queue` entry for each mode, player count and board. Verify that the guests wait in separate rooms, then select **Join an open room** on one device to move to the other room.
- Open a **Private match** invite link as a guest. Verify that the guest must sign in before joining and that the room stays out of public searches. In a match on a [100×100 board](screenshots/large-board.en.jpg), use the minimap to reach a corner, place a flag and refresh. Check that the flag remains visible only to the player who placed it.
- Verify that a guest can start **Solo practice** without waiting for an opponent.

### Chat moderation

The account designated by `MMS_ADMIN_ID` can [review reports](guide.md#reviewing-reports) under **Account → Chat reports**. Room chat, reports and restriction notices have separate retention periods.

| Collection | Contents and retention |
| --- | --- |
| `mms_rooms` | Up to 30 chat messages per room. Each expires 48 hours after its own `sentAt`. Room activity never extends this deadline. The room itself expires after 24 hours of inactivity. |
| `mms_reports` | Reports last up to 30 days from submission. Only visible messages from the reported player are attached. Closing without action clears all attached chat. With a restriction, only the reported message remains until the restriction ends or the report expires, whichever comes first. |
| `mms_moderation` | Report queue, identity references and separate [restriction notices](guide.md#if-you-receive-a-restriction). Each notice keeps the reported message, administrator's explanation and timing for the duration of the restriction. A permanent suspension has no expiry. |
| `mms_chat_blocks` | Member block lists persist. Guest lists expire with the guest session. |

In a connected room a timer removes each message as it expires. Otherwise, reads exclude expired messages and the next room update removes them. Firestore TTL may delete expired documents later.

The server enforces restrictions on the account or guest session independently of the report. Deleting a report leaves restrictions and notices intact. An administrator can [lift a mute or suspension](guide.md#lifting-restrictions) even after the report expires. When the last restriction from a report is lifted, its private notice is deleted and the reviewed report loses the message and administrator’s explanation. The lift time stays on the report until its original expiration date.

When a member replaces their automatic nickname with a sign-in ID, `mms_moderation/member-<account ID>` points to their new `mms_names` record. This keeps earlier reports tied to the correct account. The server removes that reference when the member deletes the account.

New restrictions store a target name alongside the immutable ID. If an older notice has no name, no surviving report and no account reference, opening **Active restrictions** may read the `mms_names` collection once to rebuild missing references by ID. The list sent to the browser contains no credentials or chat text.

The existing `expiresAt` TTL policies cover restriction notices. Source-only deployments leave TTL policies unchanged. If the database predates chat moderation and lacks these policies, verify the project and database before enabling them once.

```bash
for group in mms_chat_blocks mms_reports mms_moderation; do
  gcloud firestore fields ttls update expiresAt \
    --project="${PROJECT_ID:-$(cat .PROJECT_ID)}" \
    --database="${MMS_FIRESTORE_DATABASE:-mms-game}" \
    --collection-group="$group" --enable-ttl --async
done
```

## Updates and operations

[Record the serving revisions and digests](operations/rollout.md) before updating. The guide also covers a failed rollout and verification after a traffic change.

[Inventory Firestore recovery options](operations/recovery.md#inspect-firestore-recovery-options) before a migration. The `setup` command does not configure scheduled backups or point-in-time recovery.

| Task | Command |
| --- | --- |
| Deploy the current source and keep the service configuration | `./mms-cloudrun.sh deploy --source-only` |
| Pull, build with Cloud Build and deploy the resulting image | `./mms-cloudrun.sh update-deploy` |
| Pull, build locally, push to Artifact Registry and deploy | `./mms-cloudrun.sh update-deploy-local` |
| Pull and deploy the newest Artifact Registry image without building | `./mms-cloudrun.sh update-image` |
| Check recent revisions and traffic | `./mms-cloudrun.sh status` |
| Read the latest 100 log entries | `./mms-cloudrun.sh logs 100` |
| Reapply the build and database roles | `./mms-cloudrun.sh fix-iam` |

All three deployment updates require an existing service, Git, the Google Cloud CLI and `jq`. With a clean tracked working tree, they run `git pull --ff-only` and restart the updated helper. They preserve the current service settings.

- **`update-image`** skips Cloud Build. It selects the most recently created [image version](https://docs.cloud.google.com/sdk/gcloud/reference/artifacts/versions/list) for `$REGION-docker.pkg.dev/$PROJECT_ID/cloud-run-source-deploy/$SERVICE`. The image may predate the commit you just pulled. Use this command when the build is already in the registry.
- **`update-deploy`** warns before building if Git HEAD stayed the same. It uses [Cloud Build](../mms-cloudbuild.yaml) with the existing build account and Dockerfile, then deploys the digest returned by that build. Cloud Build can create a regional source staging bucket. Build logs go to Cloud Logging.
- **`update-deploy-local`** gives the same Git warning, builds with Docker Buildx and pushes to the service's `:latest` tag. It runs `gcloud run deploy` locally with the [digest returned by Buildx](https://docs.docker.com/reference/cli/docker/buildx/build/#metadata-file). A failed build or push stops the deployment.

Before deployment, the helper compares the selected SHA-256 digest with [each revision](https://docs.cloud.google.com/run/docs/reference/rest/v1/namespaces.revisions) receiving traffic. A match prints a **warning and continues**. If the image or current revisions cannot be resolved, the command stops before rollout. Use `status` to check traffic after deployment, especially if you pinned it to a specific revision.

To change the registration policy, Google client ID, board settings, or scoring, set the relevant variables in your shell and run the regular `deploy` command. Optional settings you omit retain their current service values. If you customized `REGION`, `SERVICE`, or `MMS_FIRESTORE_DATABASE`, check those values each time you open a new shell.

### Build and deploy from a local terminal

Use a running local Docker engine with a Buildx builder that supports `linux/amd64`. Your account needs Cloud Run deployment access and [Artifact Registry Writer](https://cloud.google.com/artifact-registry/docs/docker/pushing-and-pulling) on the existing repository. [Configure Docker authentication](https://cloud.google.com/artifact-registry/docs/docker/authentication) once per registry host. For the default region, run the following from the repository root.

```bash
gcloud auth login
gcloud auth configure-docker asia-northeast3-docker.pkg.dev
./mms-cloudrun.sh project
./mms-cloudrun.sh update-deploy-local
```

Run the helper as the same user who configured Docker. On Linux, [`sudo docker` normally reads root's credentials](https://docs.cloud.google.com/artifact-registry/docs/docker/authentication#method-gcloud), which can cause `failed to fetch anonymous token: 403 Forbidden`. If the default local socket denies access and belongs to the `docker` group, the helper may prompt for your sudo password. It runs Docker as your user with that group for this operation only. It leaves your group membership and Docker settings unchanged.

Before building, Buildx checks access to the service's `:latest` image. A missing tag is fine for a first push. If authentication fails, check the [effective CLI account and registry helper](operations/credentials.md) before changing credentials. An override can outlive a new login. If the check succeeds but a push is denied, check the account's write access to the repository.

For `project` and `update-deploy-local`, the helper checks `PROJECT_ID`, then `.PROJECT_ID`, then an optional `.image` file. That file must contain a single matching reference such as `asia-northeast3-docker.pkg.dev/YOUR_PROJECT_ID/cloud-run-source-deploy/multiminesweeper:latest`. The [Docker build context](../.dockerignore) excludes these local files and `.env`.

### Runtime and costs

The deployment sets a 60-minute timeout for WebSocket requests and disables HTTP/2 between Cloud Run and the container. Browsers reconnect automatically after a disconnection. Server instances share room state through Firestore transactions and change listeners. The lobby keeps no WebSocket open. See [Using WebSockets on Cloud Run](https://docs.cloud.google.com/run/docs/triggering/websockets).

The browser checks for notifications every four seconds while active, every 15 seconds after two minutes without input, and pauses when hidden. Each check finishes. On Cloud Run the application ends the three older `/events` subscriptions on the server after 30 seconds. Refresh old tabs in the lobby. See [diagnosing request time and cost](operations/costs.md).

Keeping connections open in game rooms can incur Cloud Run charges and Firestore read and write costs as the server synchronizes state. Container images, builds, and stored data can still incur costs when the service scales to zero instances. Review budget alerts and logs regularly and adjust alerts to match actual usage.
