# Cloud Run helper command reference

[Deployment walkthrough](../cloud-run.md) · **English** · [한국어](commands.kr.md) · [Source selection](packaging.md) · [Server variables](configuration.md#server-variables) · [Script](../../mms-cloudrun.sh) · [Offline tests](../../tests/cloudrun.sh)

Use `./mms-cloudrun.sh COMMAND` from the repository root. The helper derives its root from the script file. A full `deploy` applies the service template. Use `deploy --source-only` when publishing the current checkout with the existing configuration. The three `update-` deployment commands pull first and pass an image digest to an existing service.

[Command list](#commands) · [Destination](#destination) · [Settings](#full-deployment) · [Updates](#update-sequence) · [Images](#duplicate-warnings) · [HTTP checks](#http-checks) · [Failure boundaries](#where-a-failure-leaves-you) · [Tests](#offline-checks)

## Commands

Square brackets indicate an optional argument. The bare command, `help`, `-h` and `--help` print help. The table lists public operations. The helper's internal re-entry command belongs to the pull sequence.

| Command | What it changes | Result or requirement |
| --- | --- | --- |
| `project` | Local inspection only | Prints the selected project, region, service, target host and database. No cloud login or service lookup. |
| `billing` | Reads project billing | Prints the project ID and billing flag. Inspect the flag even if the command succeeds. |
| `setup` | Enables APIs, can create a database and service accounts, grants access and submits TTL changes | Requires a selected project. Confirm billing and the intended database first. |
| `fix-iam` | Ensures the build and runtime identities exist and adds two project IAM bindings | Does not enable APIs, create a database or grant the caller registry access. |
| `invite` | Can create a secret, adds a version and grants runtime access | Reads a hidden code. Prints an export with a **version reference** for a subsequent full deploy. |
| `files` | Local inspection only | Runs the gcloud [upload preview](packaging.md#quick-checks) at the script root. Needs the CLI but no project selector. |
| `deploy` | Builds from the current source and applies service settings | Can create the service. No Git pull, clean-tree check or duplicate-digest warning. |
| `deploy --source-only` | Verifies an existing service and deploys current source | Uses the build identity. Omits runtime settings and secret changes. No pull. |
| `update` | Updates the tracked checkout | Git only, with the tracked-file check and fast-forward pull. No project selector or deployment. |
| `update-deploy` | Pulls, submits to Cloud Build and deploys its returned image | Requires an existing service, Git, gcloud and `jq`. |
| `update-deploy-local` | Pulls, builds locally, pushes to Artifact Registry and deploys the push digest | Also requires Docker Buildx and registry access under the invoking account. |
| `update-image` | Pulls and deploys a registry version without building | Selects the most recently created version of the region, repository and package. |
| `status` | Reads the selected service | Shows the default URL, latest ready revision and traffic split. Check the receiving revisions. |
| `url` | Reads the selected service | Prints `status.url`. This may differ from the configured domain. |
| `logs [count]` | Reads recent service logs | Defaults to 50. Supply a positive decimal integer without leading zeros. |
| `check` | Reads the default URL and sends four HTTP requests | Requires `curl`. Stops at the first unexpected response. |
| `domain-check [host]` | Requests a mapping dry run | Validates the proposed host locally and requests validation in the selected project. It reserves no host. |
| `domain [host]` | Requests a mapping after a successful dry run | The optional host applies to this invocation only. |
| `domains` | Lists domain mappings | Scoped to the selected project and region. |
| `check-domain` | Reads the mapping and sends four HTTP requests to the configured host | Stops if the mapping's route name differs from the selected service. |

For initial provisioning and the actions that can generate charges, follow the [deployment walkthrough](../cloud-run.md). Avoid using a mutating command to test basic login or project access.

## Destination

Use the following commands to inspect the current checkout and the local target. They do not run a deployment. The final command needs a valid project selector.

```bash
./mms-cloudrun.sh --help
git status --short
git log -1 --oneline
./mms-cloudrun.sh project
```

1. A nonempty `PROJECT_ID` wins. Otherwise a readable `.PROJECT_ID` must contain a single project ID with optional surrounding whitespace. A malformed readable file stops selection.
2. Only `project` and `update-deploy-local` can fall back to `.image` when the project file is unavailable. The content must match `REGION-docker.pkg.dev/PROJECT_ID/cloud-run-source-deploy/SERVICE:latest` for this region and service. The script treats the file as data and extracts the project name.
3. Remote helper calls pass the selected project explicitly. A different active CLI project does not replace it. The active credentials still determine which operations are allowed. The helper never loads `.env`.
4. The service ID defaults to `multiminesweeper`. The public host defaults to `multiminesweeper.cloud.run`. The package uses the service ID. The chosen default region is `asia-northeast3` and the database is `mms-game`.

The following are **local checks in this script**. A string passing a local check still needs to exist or be accepted by the remote API.

| Input | Script check |
| --- | --- |
| `PROJECT_ID` | 6–30 lowercase ASCII letters, digits or hyphens. Begin with a letter and end with a letter or digit. |
| `REGION` | Lowercase letters, a hyphen, lowercase letters and one or more digits. |
| `SERVICE` | 1–50 lowercase letters, digits or hyphens. Begin with a letter and end with a letter or digit. |
| `MMS_FIRESTORE_DATABASE` | 4–63 lowercase letters, digits or hyphens. Begin with a letter and end with a letter or digit. Exclude UUID-shaped IDs. The helper expects a dedicated database. |
| `MMS_DOMAIN` or host argument | A label of 6–63 lowercase letters, digits or hyphens with alphanumeric ends, followed by `.cloud.run`. The helper validates this on domain creation and checking. `project` only prints the host. |

After using `domain alternate-name.cloud.run`, supply the same `MMS_DOMAIN` when calling `check-domain`. Passing a host to `domain` does not edit a file or set a variable in the parent shell.

## Full deployment

The regular `deploy` path uses `--source` and the project build identity. It requests the following service settings on each full deployment.

| Group | Values supplied by the helper |
| --- | --- |
| Execution | Second generation, `mms-run` identity, port 8080, one CPU, 512 MiB |
| Billing | [Request-based billing](https://docs.cloud.google.com/run/docs/configuring/billing-settings) with `--cpu-throttling`. Source-only and image updates keep the current setting. |
| Scaling and requests | `--min=0`, `--max=3`, concurrency 80, timeout 3,600 seconds, `--no-use-http2` |
| Startup check | HTTP `/healthz` on 8080, timeout 7 seconds, period 10 seconds, failure threshold 10 |
| Exposure | `--ingress=all` and `--no-invoker-iam-check`. Review public access before running a full deployment. |
| Always updated environment | `MMS_DB_BACKEND=firestore`, selected `GOOGLE_CLOUD_PROJECT` and `MMS_FIRESTORE_DATABASE`, `MMS_SECURE_COOKIES=true` and `GOMEMLIMIT=384MiB` |

Select the right variable behavior before starting a build.

| Input in the calling shell | Effect in a full deploy |
| --- | --- |
| `MMS_GOOGLE_CLIENT_ID` or `MMS_ADMIN_ID` omitted | No change requested for that setting. |
| Either one explicitly empty | Send an empty value and disable that integration or role. Plan for Google-only members before clearing the client ID. |
| `MMS_SIGNUP_MODE=invite` | Requires a versioned `MMS_INVITE_SECRET` such as `mms-invite:12`. Inject the reference as `MMS_INVITE_CODE` through Secret Manager. |
| `MMS_SIGNUP_MODE=open` or `closed` | Update policy and remove the `MMS_INVITE_CODE` secret mapping. This does not delete secret versions. |
| No mode and no secret reference | Leave policy and secret mapping unchanged. A nonempty reference by itself fails validation. |
| Game overrides | Set only variables explicitly supplied to the process. Empty numeric values fail validation. |

Use the [approved account and board settings](../development.md#local-configuration). The helper validates decimal syntax and ranges. It checks for ten safe cells only if width, height and mine count are all supplied. For a board change, supply all three values together. A partial change can combine with older settings to form a board rejected by [the server](../../cmd/server/config.go). `deploy --source-only` and image updates omit these overrides even when the shell exports them.

## Update sequence

```mermaid
flowchart TB
    Start["Validate target and tracked changes"] --> Pull["Pull with fast forward only"]
    Pull --> Reload["Execute the pulled helper"]
    Reload --> Choice{"Update command"}
    Choice -->|update-image| Version["List the newest registry version"]
    Choice -->|update-deploy| Build["Describe service and submit Cloud Build"]
    Choice -->|update-deploy-local| Local["Describe service and run local Buildx push"]
    Version --> Digest["Validate the candidate digest"]
    Build --> Digest
    Local --> Digest
    Digest --> Compare["Check revisions with positive traffic"]
    Compare --> Apply["Deploy IMAGE at the resolved digest"]
```

- The **checkout** must have no staged or unstaged tracked changes before the pull. Untracked files are outside this check. Inspect [the actual upload set](packaging.md#source-selection). The script uses `git pull --ff-only` on the configured upstream and executes the helper from the resulting checkout. It never stashes, resets or picks a branch for you.
- For the **registry lookup**, the repository is `cloud-run-source-deploy` and the package is `$SERVICE`. `update-image` sorts versions by descending creation time and requests one name. Moving the `latest` tag to an older version does not change this sort. The selected digest may represent a different commit.
- With **Cloud Build**, `update-deploy` checks service visibility before submitting [the build configuration](../../mms-cloudbuild.yaml). It passes `_IMAGE`, the regional staging-bucket option and the `mms-build` identity. The candidate comes from `results.images[0].digest`. The YAML publishes the `latest` tag and requests Cloud Logging.
- For **local Buildx**, `update-deploy-local` checks service visibility, the Docker daemon and registry access. It builds for `linux/amd64`, pushes the `latest` tag and reads `containerimage.digest` from a temporary metadata file. The Docker image configuration digest is a different field. The helper removes the temporary file on exit.
- Before **deployment**, each update validates the digest format, compares it with serving revisions and runs `gcloud run deploy` with a fully qualified `IMAGE@sha256:…`. A later tag change cannot change the digest already passed to this command. The helper does not run a post-deploy smoke check automatically.

## Duplicate warnings

The two build paths warn when the Git commit is unchanged and continue building. The image-only path skips that comparison. All three paths compare the candidate digest to **ordinary traffic**. A pinned old revision can be serving users while a newer ready revision has no traffic.

| Traffic reported by the service | Candidate | Image warning |
| --- | --- | --- |
| A gets 100%, B gets 0% | B's distinct image | No |
| A gets 100%, B gets 0% | A's image | Yes |
| A gets 90%, latest gets 10% and resolves to B | B's image | Yes |
| No revision has positive traffic | Any | The helper cannot determine the serving set and stops. |

The helper resolves a `latestRevision` traffic entry to `latestReadyRevisionName` when the entry has no revision name. It deduplicates names, reads revision image digests and stops comparing on the first match. The warning **continues the deployment**. An unchanged commit and an already-serving image can yield two warnings on one invocation. A failed lookup or malformed digest is an error.

## HTTP checks

For deployment verification, [inspect traffic and resolved digests](rollout.md#inspect-the-serving-revisions) before interpreting the public probes.

`check` reads the service URL. `check-domain` first verifies the configured mapping. Both require an HTTPS base and send fresh, signed-out requests using `curl`. Neither follows redirects. Each successful row is required before the next request.

| Request | Expected status | Request timeout |
| --- | ---: | ---: |
| `GET /` | 200 | 90 s |
| `GET /healthz` | 200 | 90 s |
| `GET /api/auth/session` | 200 | 90 s |
| `GET /api/profile` | 401 | 30 s |

These checks discard bodies. Confirm the [client version](../architecture/assets.md#first-checks), sign-in policy, a guest practice round and the intended revision traffic separately. A 200 from the signed-out profile endpoint fails the check. Do not include a personal session cookie in a reproduction.

## Where a failure leaves you

For service authorization failures, a Docker socket error or a registry 403, first identify the [client and account that failed](credentials.md#failure-map).

| Last completed step | What may already have changed | Next action |
| --- | --- | --- |
| Pull | Local branch and helper | Review the new commit and selected project before retrying. |
| `setup` partially succeeded | Enabled APIs, database, accounts, IAM or asynchronous TTL requests | Identify the rejected command and inspect existing resources. A failed describe can lead the helper to attempt creation. |
| Secret version added | A new version can exist even if granting access failed | Check the version reference and runtime access before rotating again. |
| Build or push finished | A new registry version can exist even if traffic lookup or deployment fails | Record the candidate digest. Recheck which version is newest before using `update-image`. |
| Deploy returned or the terminal disconnected | A revision may exist even when the client did not see success | Inspect `status`, `logs` and `check`. Verify the mapping separately when using the public domain. |

The helper performs a sequence of independent operations. A later error does not roll back an earlier successful pull, build, upload, policy change or secret creation.

## Offline checks

```bash
bash -n mms-cloudrun.sh
bash tests/cloudrun.sh
```

[The tests](../../tests/cloudrun.sh) copy the helper into a temporary directory and substitute local programs for Git, gcloud, curl, Docker, sudo and stat. They exercise deployment arguments, invalid overrides, missing images, split traffic, duplicate warnings, registry errors and cleanup. They use the real Bash and `jq`. They cannot establish the permissions, billing status or current traffic of a live project.
