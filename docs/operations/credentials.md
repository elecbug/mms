# Diagnose Cloud Run login and registry errors

[Deployment](../cloud-run.md) · **English** · [한국어](credentials.kr.md) · [Commands](commands.md) · [Runtime checks](configuration.md) · [Player login](../architecture/accounts.md)

Start with the **first command that failed**. A local checkout can be current, the game can be online and the command-line account can still be unable to read the service. The diagnostic steps below separate account selection, service access, Docker configuration, registry access and runtime health.

[Failure map](#failure-map) · [CLI identity](#check-the-cli-identity) · [Token errors](#when-cloud-run-rejects-the-credential) · [Registry 403](#when-docker-cannot-read-or-push) · [Roles](#who-needs-access) · [After a failure](#resume-at-the-right-stage)

## Failure map

| First failure | Operation | Start here |
| --- | --- | --- |
| `UNAUTHENTICATED` or `ACCESS_TOKEN_TYPE_UNSUPPORTED` on `run.googleapis.com`, `Services.GetService` | The Cloud Run management API rejected the supplied credential. | Check [CLI identity and overrides](#check-the-cli-identity). An active account name alone cannot identify the supplied token. |
| `PERMISSION_DENIED` naming `run.services.get` | Reading the target service | Confirm the caller, effective project, region, service ID, permission and any conditions. See [Cloud Run service GET](https://docs.cloud.google.com/run/docs/reference/rest/v1/namespaces.services/get). |
| `permission denied` on `unix:///var/run/docker.sock` | Local engine connection | Check the [Docker context](#check-the-client-and-engine) and socket policy before investigating registry access. |
| `failed to fetch anonymous token`, 401 or 403 at `REGION-docker.pkg.dev` | Reading or pushing an image | Check the exact [registry host and user](#inspect-only-the-host-mapping), then repository access. The message alone cannot distinguish a missing helper from denied access. |
| Cloud Build failure after submission | Remote source build | Inspect the first failing build step, staging location and [build identity](#who-needs-access). |
| New revision fails its startup probe | Container startup or storage read | Check [server configuration and health](configuration.md#health-checks), the revision's service identity and the selected Firestore database. |
| Deployed page loads but Google sign-in fails | Browser login | Check [web client ID and allowed origins](../cloud-run.md#google-sign-in) and the [account flow](../api/auth.md). |

Use a private terminal. Keep project IDs, accounts and registry paths private when appropriate. Never paste access tokens, credential files, Docker configuration, cookies or full environment dumps into an issue. Disable shell tracing before inspecting credentials.

## Check the CLI identity

### Local inspection

Run the following from the repository root in the shell that runs the helper. Keep the account name local.

```bash
./mms-cloudrun.sh project
gcloud config configurations list --filter='is_active:true' --format='value(name)'
gcloud auth list --filter='status:ACTIVE' --format='value(account)'
gcloud config get project
```

- The helper prints its [selected destination](commands.md#destination) without contacting Cloud Run. A service ID is typically `multiminesweeper`. The public hostname is `multiminesweeper.cloud.run`. The helper passes its own project selector to remote commands. Compare it to the CLI project before running separate commands.
- [Named configurations](https://docs.cloud.google.com/sdk/docs/configurations) select a set of CLI properties. A different shell, OS user or `CLOUDSDK_CONFIG` can select a different set. [Credentialed accounts](https://docs.cloud.google.com/sdk/gcloud/reference/auth/list) show the active stored account. An empty result is possible in a fresh configuration or an environment with externally provided credentials.
- A project selected only through `.image` can work for `project` and `update-deploy-local`. For `status` and other commands provide `PROJECT_ID` or a valid `.PROJECT_ID`. A shell variable must be exported to reach the helper.

### Look for overrides without printing credentials

This example uses Python 3 and the local [gcloud property reader](https://docs.cloud.google.com/sdk/gcloud/reference/config/get). It prints the **names** of populated environment variables and the presence of selected effective CLI properties. A failed property read is labeled separately. It does not request a token or call a project API.

```bash
python3 - <<'PY'
import os
import subprocess

for key in (
    "CLOUDSDK_CONFIG", "CLOUDSDK_ACTIVE_CONFIG_NAME", "CLOUDSDK_CORE_ACCOUNT",
    "CLOUDSDK_AUTH_ACCESS_TOKEN", "CLOUDSDK_AUTH_ACCESS_TOKEN_FILE",
    "CLOUDSDK_AUTH_CREDENTIAL_FILE_OVERRIDE", "CLOUDSDK_AUTH_IMPERSONATE_SERVICE_ACCOUNT",
    "CLOUDSDK_AUTH_DISABLE_CREDENTIALS", "GOOGLE_APPLICATION_CREDENTIALS",
    "DOCKER_CONFIG", "DOCKER_HOST", "DOCKER_CONTEXT", "BUILDX_BUILDER",
):
    if os.environ.get(key):
        print(key, "present")

for prop in ("auth/access_token_file", "auth/credential_file_override",
             "auth/impersonate_service_account", "auth/disable_credentials"):
    result = subprocess.run(["gcloud", "config", "get", prop],
                            capture_output=True, text=True)
    value = result.stdout.strip()
    if result.returncode:
        state = "could not read"
    elif not value or value == "(unset)":
        state = "unset"
    elif prop == "auth/disable_credentials":
        state = "enabled" if value.lower() in {"true", "1"} else "disabled"
    else:
        state = "present"
    print(prop, state)
PY
```

Interpret the result using Google's [credential priority](https://docs.cloud.google.com/sdk/docs/authenticate) and [environment property rules](https://docs.cloud.google.com/sdk/docs/properties).

1. An explicit access token in the environment takes priority. Next come access-token files, then credential-file overrides, then the active principal. Environment settings can override the stored property with the same name. A manually invoked CLI command may also specify a file flag.
2. A service account impersonation setting can change the final principal after the initial credentials have been selected. Check this separately. Confirm whether the selected configuration intentionally disables credentials.
3. `GOOGLE_APPLICATION_CREDENTIALS` can affect application libraries and some Docker helpers. A local [Application Default Credentials setup](https://docs.cloud.google.com/docs/authentication/troubleshoot-adc) and the CLI's interactive login have independent uses. An ADC refresh alone does not establish which account a CLI request used.

## When Cloud Run rejects the credential

For an existing service, reproduce the read without pulling code, building or deploying. This step contacts the Cloud Run API.

```bash
./mms-cloudrun.sh status
```

A token-type rejection tells you the API did not accept the credential for this request. It does not establish who set it, whether another credential expired or which repair resolved an earlier incident. [Google Cloud access tokens and ID tokens](https://docs.cloud.google.com/docs/authentication/token-types) serve different purposes. A browser sign-in assertion for the game is unsuitable for a Cloud Run management API call.

| Finding | Recovery for the intended identity |
| --- | --- |
| Unexpected shell override | In a personal interactive shell, remove only the confirmed stale variable, for example `unset CLOUDSDK_AUTH_ACCESS_TOKEN`. Check the shell startup or launcher that supplied it. |
| Unexpected persistent override | Check the selected configuration first. If a stale file setting belongs to you, `gcloud config unset auth/access_token_file` removes that property. [Unsetting a property](https://docs.cloud.google.com/sdk/gcloud/reference/config/unset) modifies the configuration. It leaves the referenced file in place. |
| Managed or federated login, Cloud Shell or deliberate impersonation | Keep the intended credential path. Renew the managed session using its normal process. Have the owner check the target principal and any expired session or token source. |
| Ordinary interactive workstation with no intended overrides | Reauthorize the CLI with the intended account, then retry just the read below. The first command updates local credentials. |
| Read succeeds, later step fails with a named permission | Continue at the specific failing step. Verify the resource and principal before requesting a role. |

```bash
gcloud auth login
./mms-cloudrun.sh status
```

Changing several settings before retrying makes it hard to attribute success to one of them. Change one thing, repeat the same read and record the result. Avoid mass revocation or service account key creation for diagnosis.

## When Docker cannot read or push

### Check the client and engine

Run as the same OS user who runs `update-deploy-local`. Use a trusted local Docker context. The version query contacts the selected daemon.

```bash
docker context show
docker version --format '{{.Server.Version}}'
docker buildx version
```

The [helper](../../mms-cloudrun.sh) tries the caller's Docker client first. Its limited Linux fallback applies only when the error mentions access denial on the standard socket, `DOCKER_HOST` is empty, the current context is `default` and the socket's group is `docker`. It invokes the caller as that user with the Docker group for this operation. Check that any prompt is expected. Do not change machine-wide permissions to diagnose a registry failure.

The fallback explicitly forwards `HOME`, `PATH` and any nonempty values of `DOCKER_CONFIG`, `CLOUDSDK_CONFIG`, `CLOUDSDK_ACTIVE_CONFIG_NAME`, `CLOUDSDK_CORE_ACCOUNT`, `BUILDX_CONFIG` and `BUILDX_BUILDER`. A local sudo policy can affect other variables. Running the entire script as root can switch both sets of credentials. See [Google's Docker authentication guidance](https://docs.cloud.google.com/artifact-registry/docs/docker/authentication).

### Inspect only the host mapping

The following Bash and `jq` check reads the [Docker client configuration](https://docs.docker.com/reference/cli/docker/) used without a separate `--config` flag. For the default region, the key is `asia-northeast3-docker.pkg.dev`. It contains no scheme, project, repository or tag.

```bash
registry="${REGION:-asia-northeast3}-docker.pkg.dev"
client_config="${DOCKER_CONFIG:-$HOME/.docker}/config.json"
if [[ -r "$client_config" ]]; then
  jq --arg host "$registry" '{
    hasHelper: (.credHelpers[$host] != null),
    usesGcloud: (.credHelpers[$host] == "gcloud"),
    hasAuthEntry: (.auths[$host] != null),
    hasDefaultStore: (.credsStore != null)
  }' "$client_config"
else
  printf '%s\n' "Docker client config is absent or unreadable"
fi
```

- `usesGcloud: true` means that host maps to the gcloud helper. Verify the CLI identity and make sure Docker and gcloud are on the [same PATH](https://docs.cloud.google.com/sdk/gcloud/reference/auth/configure-docker). The mapping proves neither token validity nor write access.
- If `hasHelper` is true and `usesGcloud` is false, a different credential helper may be intentional. Check its configured identity. A host-specific helper takes precedence over an `auths` entry for the same host. A default store or an auth entry can also be present.
- If the host is missing and the interactive gcloud helper is the chosen method, the next command updates the local Docker helper configuration. Inspect the proposed change, then rerun the mapping check. It does not grant IAM access.

```bash
gcloud auth configure-docker "${REGION:-asia-northeast3}-docker.pkg.dev"
```

### Separate registry read from write

The following **remote reads** require an explicitly selected `PROJECT_ID` equal to the verified helper target. Match `REGION` and `SERVICE` too. Run only for an intended existing repository. This mirrors the script's [manifest inspection](https://docs.docker.com/reference/cli/docker/buildx/imagetools/inspect/) without starting a build.

```bash
(
  set -eu
  : "${PROJECT_ID:?Set PROJECT_ID to the verified project from the project command}"
  location="${REGION:-asia-northeast3}"
  package="${SERVICE:-multiminesweeper}"
  registry="$location-docker.pkg.dev"
  repository=cloud-run-source-deploy
  gcloud artifacts repositories describe "$repository" \
    --project="$PROJECT_ID" --location="$location" --format='value(format)'
  docker buildx imagetools inspect \
    "$registry/$PROJECT_ID/$repository/$package:latest" >/dev/null
  printf '%s\n' 'Registry manifest read succeeded'
)
```

1. If the [repository lookup](https://docs.cloud.google.com/sdk/gcloud/reference/artifacts/repositories/describe) fails, verify the CLI identity, repository name and location. The helper expects a Docker repository. The CLI repository request and Docker manifest request use separate clients.
2. The manifest check here stops on any error. The deployment helper tolerates a recognized missing image or tag for a first push. A missing tag does not establish whether the repository exists or is writable.
3. If reads work but the push is denied, check [Artifact Registry Writer](https://docs.cloud.google.com/artifact-registry/docs/docker/pushing-and-pulling) on the exact repository for the identity used by Docker. No write test is performed here. An actual push can change the `latest` tag even if later deployment fails.

## Who needs access

| Actor | Used by this project | Checks |
| --- | --- | --- |
| CLI principal after overrides | `status`, deployment, image version lookup and Cloud Build submission | Match the operation to [source deployment](https://docs.cloud.google.com/run/docs/deploying-source-code) or [image deployment](https://docs.cloud.google.com/run/docs/deploying) permissions. Attaching an identity also requires authority to use it. |
| Docker's effective principal | Local Buildx read and push | Check repository location and the intended writer's access. A credential helper only supplies an identity. |
| `mms-build` | Source deployment and submitted cloud build | The script selects this [build identity](https://docs.cloud.google.com/run/docs/configuring/services/build-service-account) and grants `roles/run.builder` in its setup path. Local Buildx uses the Docker client. |
| `mms-run` | [Runtime service identity](https://docs.cloud.google.com/run/docs/configuring/services/service-identity) | The script adds a database-scoped condition to `roles/datastore.user`. The separate invite command grants access to its specific secret. Check the actual revision and database. |
| Game member with `MMS_ADMIN_ID` | Chat review, gifts and announcements | This role is checked by the application. Deployment and repository access require their own identities. |

`fix-iam` can create service accounts and add project bindings. It does not select a CLI account or give the caller registry push access. `setup` can also create resources and enable APIs. Treat both as planned changes.

## Resume at the right stage

Before retrying a deployment, inspect [what may already have changed](commands.md#where-a-failure-leaves-you). Capture the Git commit, expected image digest, failed command name, redacted error code, region and time. If upload already completed, confirm which image is newest before any `update-image`. An image can move independently of Git. A ready revision can receive zero traffic.

After an authorized rollout, these reads check traffic and the default URL. For a mapped host, also run `./mms-cloudrun.sh check-domain`. The latter verifies the selected route first.

```bash
./mms-cloudrun.sh status
./mms-cloudrun.sh check
```

The helper expects three HTTP 200 responses and a signed-out **401** from `/api/profile`. That last response is a successful privacy check. A CLI authentication failure while describing the service occurs before those requests. Review the [probe order](commands.md#http-checks) and [client version](../architecture/assets.md#first-checks) before reporting a failed rollout.
