#!/usr/bin/env bash
# Run from a checkout of MultiMinesweeper in Cloud Shell or a local terminal.
set -euo pipefail
export LC_ALL=C

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
SERVICE="${SERVICE:-multiminesweeper}"
REGION="${REGION:-asia-northeast3}"
DOMAIN="${MMS_DOMAIN:-multiminesweeper.cloud.run}"
DATABASE="${MMS_FIRESTORE_DATABASE:-mms-game}"
REPOSITORY=cloud-run-source-deploy

usage() {
  cat <<'HELP'
Usage: ./mms-cloudrun.sh <command> [argument]
  project                Show target project, region, service and URL
  billing                Check billing status
  setup                  Enable APIs, provision Firestore, service accounts and TTLs
  fix-iam                Grant build and database access to the two service accounts
  invite                 Add an invitation code to Secret Manager (hidden input)
  files                  Preview the local source upload list
  deploy                 Deploy this checkout with Cloud Run and Firestore settings
  deploy --source-only   Deploy using the existing service configuration
  update                 Pull the tracked branch (fast-forward only)
  update-deploy          Pull, build with Cloud Build and deploy the resulting image
  update-deploy-local    Pull, build and push with local Docker Buildx, then deploy
  update-image           Pull, then deploy the newest registry image without building
  status | url           Show revision and traffic, or print the default .run.app URL
  logs [count]           Show recent service logs (default 50)
  check                  Test public endpoints and signed-out access on .run.app
  domain-check [host]    Validate multiminesweeper.cloud.run without reserving it
  domain [host]          Validate and attach the .cloud.run address
  domains                List mappings in the project and region
  check-domain           Check the configured .cloud.run URL after mapping

Use PROJECT_ID or a single project ID in .PROJECT_ID.
project and update-deploy-local also accept a matching .image file as a fallback.

Defaults:
SERVICE=multiminesweeper    REGION=asia-northeast3
MMS_DOMAIN=multiminesweeper.cloud.run    MMS_FIRESTORE_DATABASE=mms-game
To grant admin access, export MMS_ADMIN_ID with the ID from the Account tab.
An empty value disables admin access. Omit it to keep the existing setting.
All three deployment updates keep service settings and warn on duplicate images.
Run update-deploy-local as the user who configured Docker for REGION-docker.pkg.dev.
See docs/cloud-run.md for permissions, login options and costs.
HELP
}

die() { printf '%s\n' "$*" >&2; exit 1; }
require() { command -v "$1" >/dev/null || die "Missing $1. Install it and retry."; }

update_source() {
  require git
  local changes before after
  changes="$(git -C "$ROOT" status --porcelain --untracked-files=no)"
  [[ -z "$changes" ]] || die "Tracked files have local changes. Review git status before updating."
  if [[ "$cmd" == update-deploy* ]]; then before="$(git -C "$ROOT" rev-parse HEAD)"; fi
  git -C "$ROOT" pull --ff-only
  if [[ "$cmd" == update-deploy* ]]; then
    after="$(git -C "$ROOT" rev-parse HEAD)"
    if [[ "$before" == "$after" ]]; then
      printf 'WARNING: Git HEAD is unchanged. This checkout will still be rebuilt.\n' >&2
    fi
  fi
}

cmd="${1:-help}"
if (( $# )); then shift; fi
case "$cmd" in
  help|-h|--help) usage; exit 0 ;;
  deploy|logs|domain-check|domain) (( $# <= 1 )) || die "Too many arguments." ;;
  _deploy-updated)
    [[ $# == 1 && ( "$1" == update-image || "$1" == update-deploy || "$1" == update-deploy-local ) ]] || die "Invalid update mode." ;;
  project|billing|setup|fix-iam|invite|files|update|update-deploy|update-deploy-local|update-image|status|url|check|check-domain|domains)
    (( $# == 0 )) || die "Unexpected argument to $cmd." ;;
  *) usage >&2; exit 2 ;;
esac

case "$cmd" in
  files) require gcloud; cd "$ROOT"; gcloud meta list-files-for-upload; exit ;;
  update) update_source; exit ;;
esac

if [[ -z "${PROJECT_ID:-}" ]]; then
  if [[ -r "$ROOT/.PROJECT_ID" ]]; then
    stored="$(<"$ROOT/.PROJECT_ID")"
    [[ "$stored" =~ ^[[:space:]]*([^[:space:]]+)[[:space:]]*$ ]] || die "Expected one project ID in .PROJECT_ID."
    PROJECT_ID="${BASH_REMATCH[1]}"
  elif [[ ( "$cmd" == update-deploy-local || "$cmd" == project ) && -r "$ROOT/.image" ]]; then
    # Accept only the expected service path. Never source a local image file.
    stored="$(<"$ROOT/.image")"
    part="${stored#*/}"
    PROJECT_ID="${part%%/*}"
    [[ "$stored" == "$REGION-docker.pkg.dev/$PROJECT_ID/$REPOSITORY/$SERVICE:latest" ]] ||
      die "Expected $REGION-docker.pkg.dev/PROJECT_ID/$REPOSITORY/$SERVICE:latest in .image."
    export PROJECT_ID
  else
    die "Set PROJECT_ID or save the target project ID in .PROJECT_ID."
  fi
fi
[[ "$PROJECT_ID" =~ ^[a-z][a-z0-9-]{4,28}[a-z0-9]$ ]] || die "Invalid Google Cloud project ID."
[[ "$REGION" =~ ^[a-z]+-[a-z]+[0-9]+$ ]] || die "Invalid REGION."
[[ "$SERVICE" =~ ^[a-z]([a-z0-9-]{0,47}[a-z0-9])?$ ]] || die "SERVICE must be a Cloud Run service ID. Use MMS_DOMAIN for the host."
[[ "$DATABASE" =~ ^[a-z][a-z0-9-]{2,61}[a-z0-9]$ && ! "$DATABASE" =~ ^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$ ]] ||
  die "Use a dedicated Firestore database ID (4-63 lowercase letters, digits or hyphens)."
RUNTIME="mms-run@$PROJECT_ID.iam.gserviceaccount.com"
BUILDER="mms-build@$PROJECT_ID.iam.gserviceaccount.com"
IMAGE="$REGION-docker.pkg.dev/$PROJECT_ID/$REPOSITORY/$SERVICE"

cloud() { gcloud --project="$PROJECT_ID" "$@"; }
url() { cloud run services describe "$SERVICE" --region="$REGION" --format='value(status.url)'; }

ensure_account() {
  local email="$1"
  if ! cloud iam service-accounts describe "$email" --format=none 2>/dev/null; then
    cloud iam service-accounts create "${email%@*}" --display-name="MultiMinesweeper ${email%@*}"
  fi
}

fix_iam() {
  ensure_account "$RUNTIME"
  ensure_account "$BUILDER"
  cloud projects add-iam-policy-binding "$PROJECT_ID" --member="serviceAccount:$BUILDER" \
    --role=roles/run.builder --condition=None --format=none
  cloud projects add-iam-policy-binding "$PROJECT_ID" --member="serviceAccount:$RUNTIME" \
    --role=roles/datastore.user --format=none \
    --condition="title=mms-$DATABASE,expression=resource.name=='projects/$PROJECT_ID/databases/$DATABASE'"
}

setup() {
  cloud services enable run.googleapis.com cloudbuild.googleapis.com artifactregistry.googleapis.com storage.googleapis.com \
    firestore.googleapis.com iam.googleapis.com secretmanager.googleapis.com
  if ! cloud firestore databases describe --database="$DATABASE" --format=none 2>/dev/null; then
    cloud firestore databases create --database="$DATABASE" --location="$REGION" --type=firestore-native
  fi
  [[ "$(cloud firestore databases describe --database="$DATABASE" --format='value(type)')" == FIRESTORE_NATIVE ]] ||
    die "A Firestore Native database is required."
  fix_iam
  local group
  for group in mms_sessions mms_attempts mms_nonces mms_rooms mms_queue mms_presence mms_chat_blocks mms_reports mms_moderation; do
    cloud firestore fields ttls update expiresAt --collection-group="$group" --database="$DATABASE" --enable-ttl --async
  done
}

invite() {
  local code version
  read -r -s -p 'Invitation code (8 ASCII letters or digits): ' code
  printf '\n' >&2
  [[ "$code" =~ ^[A-Za-z0-9]{8}$ ]] || die "Expected 8 ASCII letters or digits."
  if ! cloud secrets describe mms-invite --format=none 2>/dev/null; then
    cloud secrets create mms-invite --replication-policy=automatic
  fi
  version="$(printf '%s' "$code" | cloud secrets versions add mms-invite --data-file=- --format='value(name)')"
  unset code
  cloud secrets add-iam-policy-binding mms-invite --member="serviceAccount:$RUNTIME" \
    --role=roles/secretmanager.secretAccessor --format=none
  version="${version##*/}"
  [[ "$version" =~ ^[1-9][0-9]*$ ]] || die "Unable to read the new secret version."
  printf 'export MMS_SIGNUP_MODE=invite MMS_INVITE_SECRET=mms-invite:%s\n' "$version"
}

deploy_source() {
  cloud run deploy "$SERVICE" --region="$REGION" --source="$ROOT" \
    --build-service-account="projects/$PROJECT_ID/serviceAccounts/$BUILDER" "$@"
}

# A service may be pinned to an older revision or split across several.
# Ignore tagged revisions that are not receiving any regular traffic.
warn_if_serving() {
  local candidate="$1" revisions revision current
  revisions="$(cloud run services describe "$SERVICE" --region="$REGION" \
    --format='json(status.traffic,status.latestReadyRevisionName)' |
    jq -er '.status as $s | [$s.traffic[] | select(.percent > 0) |
      .revisionName // (if .latestRevision then $s.latestReadyRevisionName else null end)
      // error("Missing serving revision name")] | unique[]')" ||
    die "Unable to determine which revisions serve $SERVICE."
  while IFS= read -r revision; do
    current="$(cloud run revisions describe "$revision" --region="$REGION" --format='value(status.imageDigest)')"
    current="${current##*@}"
    [[ "$current" =~ ^sha256:[0-9a-f]{64}$ ]] || die "Missing or invalid image digest for $revision."
    if [[ "$current" == "$candidate" ]]; then
      printf 'WARNING: %s already serves image %s. Continuing deployment.\n' "$revision" "$candidate" >&2
      return
    fi
  done <<< "$revisions"
}

# Keep the caller's Docker and gcloud credentials. Plain sudo docker switches
# to root's configuration and can turn a registry push into an anonymous one.
build_and_push_local() (
  local metadata error user key
  local -a client=(docker)
  if ! error="$(docker version --format '{{.Server.Version}}' 2>&1 >/dev/null)"; then
    if [[ "$error" != *"permission denied"* || "$error" != *"unix:///var/run/docker.sock"* ||
          -n "${DOCKER_HOST:-}" || "$(docker context show)" != default ||
          "$(stat -c %G /var/run/docker.sock 2>/dev/null)" != docker ]]; then
      die "Cannot connect to Docker. $error"
    fi
    require sudo
    user="$(id -un)" || exit 1
    printf 'Docker socket access denied. Using sudo as %s with the docker group for this build.\n' "$user" >&2
    client=(sudo -u "$user" -g docker -- env "HOME=$HOME" "PATH=$PATH")
    for key in DOCKER_CONFIG CLOUDSDK_CONFIG CLOUDSDK_ACTIVE_CONFIG_NAME CLOUDSDK_CORE_ACCOUNT BUILDX_CONFIG BUILDX_BUILDER; do
      if [[ -n "${!key:-}" ]]; then client+=("$key=${!key}"); fi
    done
    client+=(docker)
    "${client[@]}" version --format '{{.Server.Version}}' >/dev/null ||
      die "Could not access the Docker socket as $user with the docker group."
  fi

  # Probe with the same client that will push. A first push can lack a latest tag.
  if ! error="$("${client[@]}" buildx imagetools inspect "$IMAGE:latest" 2>&1 >/dev/null)"; then
    case "$error" in
      *"401 Unauthorized"*|*"403 Forbidden"*|*"anonymous token"*|*"unauthorized"*|*"denied"*)
        printf '%s\n' "$error" >&2
        die "Check registry permissions and run gcloud auth configure-docker $REGION-docker.pkg.dev as your login user." ;;
      *": not found"*|*"manifest unknown"*|*"404 Not Found"*) ;;
      *) die "Unable to check registry access for $IMAGE. $error" ;;
    esac
  fi

  # Deploy the digest from this push even if another build later moves the tag.
  metadata="$(mktemp "${TMPDIR:-/tmp}/mms-build.XXXXXXXX")" || exit 1
  trap 'rm -f -- "$metadata"' EXIT
  "${client[@]}" buildx build --platform=linux/amd64 --tag="$IMAGE:latest" --push \
    --metadata-file="$metadata" "$ROOT" >&2 ||
    die "Local build or push failed. Check Docker and Artifact Registry Writer access to $REPOSITORY."
  jq -er '."containerimage.digest"' "$metadata" || die "No image digest returned by Docker Buildx."
)

deploy_updated() {
  require jq
  local digest
  if [[ "$1" == update-image ]]; then
    # Creation time is unaffected by moving a tag on an older version.
    digest="$(cloud artifacts versions list --location="$REGION" --repository="$REPOSITORY" \
      --package="$SERVICE" --sort-by='~create_time' --limit=1 --format='value(name.basename())')"
    [[ -n "$digest" ]] || die "No image found for $IMAGE. Build it first with update-deploy."
  else
    # Check the service before building or publishing an image.
    cloud run services describe "$SERVICE" --region="$REGION" --format=none
    if [[ "$1" == update-deploy-local ]]; then
      require docker
      digest="$(build_and_push_local)"
    else
      digest="$(cloud builds submit "$ROOT" --region="$REGION" --config="$ROOT/mms-cloudbuild.yaml" \
        --service-account="projects/$PROJECT_ID/serviceAccounts/$BUILDER" --substitutions="_IMAGE=$IMAGE" \
        --default-buckets-behavior=regional-user-owned-bucket --suppress-logs --format='value(results.images[0].digest)')"
    fi
  fi
  [[ "$digest" =~ ^sha256:[0-9a-f]{64}$ ]] || die "Missing or invalid image digest for $IMAGE."
  warn_if_serving "$digest"
  printf 'Deploying %s@%s\n' "$IMAGE" "$digest"
  cloud run deploy "$SERVICE" --region="$REGION" --image="$IMAGE@$digest"
}

# Reject invalid overrides before starting a billable build. Existing service
# values are preserved for settings that the operator did not provide.
validate_setting() {
  local key="$1" value="$2"
  [[ "$value" =~ ^[0-9]+(\.[0-9]+)?$ ]] || die "Invalid $key."
  case "$key" in
    BOARD_WIDTH|BOARD_HEIGHT|MINE_COUNT)
      [[ "$value" =~ ^[0-9]+$ ]] || die "$key must be an integer." ;;
  esac
  awk -v key="$key" -v n="$value" 'BEGIN {
    n += 0
    if (key == "BOARD_WIDTH" || key == "BOARD_HEIGHT") exit !(n >= 4 && n <= 100)
    if (key == "MINE_COUNT") exit !(n >= 1 && n <= 9990)
    if (key == "SCORE_RATE") exit !(n > 0 && n <= 10000)
    if (key == "CELL_BONUS") exit !(n >= 0 && n <= 10000)
    if (key == "IDLE_AFTER") exit !(n >= 1 && n <= 3600)
    if (key == "DISCONNECT_GRACE") exit !(n >= 1 && n <= 600)
    exit 1
  }' || die "$key is outside the allowed range. See README.md."
}

deploy() {
  if [[ "${1:-}" == --source-only ]]; then
    cloud run services describe "$SERVICE" --region="$REGION" --format=none
    deploy_source
    return
  fi
  (( $# == 0 )) || die "Usage: $0 deploy [--source-only]"
  local vars="MMS_DB_BACKEND=firestore,GOOGLE_CLOUD_PROJECT=$PROJECT_ID,MMS_FIRESTORE_DATABASE=$DATABASE,MMS_SECURE_COOKIES=true,GOMEMLIMIT=384MiB"
  local -a args=()
  local key
  case "${MMS_SIGNUP_MODE:-}" in
    invite)
      [[ "${MMS_INVITE_SECRET:-}" =~ ^[A-Za-z0-9_-]+:[1-9][0-9]*$ ]] || die "Use ./mms-cloudrun.sh invite and export the printed settings."
      vars+=",MMS_SIGNUP_MODE=invite"
      args+=("--update-secrets=MMS_INVITE_CODE=$MMS_INVITE_SECRET")
      ;;
    open|closed)
      vars+=",MMS_SIGNUP_MODE=$MMS_SIGNUP_MODE"
      args+=(--remove-secrets=MMS_INVITE_CODE)
      ;;
    "")
      [[ -z "${MMS_INVITE_SECRET:-}" ]] || die "Set MMS_SIGNUP_MODE=invite to use MMS_INVITE_SECRET."
      ;;
    *) die "MMS_SIGNUP_MODE must be open, invite or closed." ;;
  esac
  if [[ -v MMS_GOOGLE_CLIENT_ID ]]; then
    [[ -z "$MMS_GOOGLE_CLIENT_ID" || "$MMS_GOOGLE_CLIENT_ID" =~ ^[0-9]+-[A-Za-z0-9_-]+\.apps\.googleusercontent\.com$ ]] ||
      die "Invalid MMS_GOOGLE_CLIENT_ID."
    vars+=",MMS_GOOGLE_CLIENT_ID=$MMS_GOOGLE_CLIENT_ID"
  fi
  if [[ -v MMS_ADMIN_ID ]]; then
    [[ -z "$MMS_ADMIN_ID" || "$MMS_ADMIN_ID" =~ ^[A-Za-z0-9_-]{16,128}$ ]] ||
      die "Invalid MMS_ADMIN_ID. Copy the account ID from the Account tab."
    vars+=",MMS_ADMIN_ID=$MMS_ADMIN_ID"
  fi
  for key in BOARD_WIDTH BOARD_HEIGHT MINE_COUNT SCORE_RATE CELL_BONUS IDLE_AFTER DISCONNECT_GRACE; do
    if [[ -v "$key" ]]; then
      validate_setting "$key" "${!key}"
      vars+=",$key=${!key}"
    fi
  done
  if [[ -v BOARD_WIDTH && -v BOARD_HEIGHT && -v MINE_COUNT ]]; then
    (( 10#$BOARD_WIDTH * 10#$BOARD_HEIGHT - 10#$MINE_COUNT >= 10 )) || die "Leave at least ten safe cells."
  fi
  deploy_source --execution-environment=gen2 --service-account="$RUNTIME" --port=8080 \
    --cpu=1 --cpu-throttling --memory=512Mi --min=0 --max=3 --concurrency=80 --timeout=3600s --no-use-http2 \
    --startup-probe=httpGet.path=/healthz,httpGet.port=8080,timeoutSeconds=7,periodSeconds=10,failureThreshold=10 \
    --no-invoker-iam-check --ingress=all --update-env-vars="$vars" "${args[@]}"
}

validate_domain() {
  [[ "$1" =~ ^[a-z0-9][a-z0-9-]{4,61}[a-z0-9]\.cloud\.run$ ]] ||
    die "Expected 6-63 lowercase letters, digits or hyphens followed by .cloud.run."
}

check() {
  require curl
  local base="$1" path status
  [[ "$base" == https://* ]] || die "No HTTPS service URL."
  for path in / /healthz /api/auth/session; do
    status="$(curl -sS --max-time 90 -o /dev/null -w '%{http_code}' "$base$path")"
    [[ "$status" == 200 ]] || die "$path returned HTTP $status"
    printf '%s%s HTTP %s\n' "$base" "$path" "$status"
  done
  status="$(curl -sS --max-time 30 -o /dev/null -w '%{http_code}' "$base/api/profile")"
  [[ "$status" == 401 ]] || die "Signed-out /api/profile returned HTTP $status, expected 401."
  printf 'Private profile requires a session.\n'
}

if [[ "$cmd" == project ]]; then
  printf 'Project %s · %s · %s · https://%s · Firestore %s\n' "$PROJECT_ID" "$REGION" "$SERVICE" "$DOMAIN" "$DATABASE"
  exit
fi
require gcloud
case "$cmd" in
  billing) cloud beta billing projects describe "$PROJECT_ID" --format='yaml(projectId,billingEnabled)' ;;
  setup) setup ;;
  fix-iam) fix_iam ;;
  invite) invite ;;
  deploy) deploy "$@" ;;
  update-deploy|update-deploy-local|update-image)
    update_source
    # Run the helper we just pulled, with the same project validation as deploy.
    exec bash "$ROOT/mms-cloudrun.sh" _deploy-updated "$cmd" ;;
  _deploy-updated) deploy_updated "$1" ;;
  url) url ;;
  status) cloud run services describe "$SERVICE" --region="$REGION" --format='yaml(status.url,status.latestReadyRevisionName,status.traffic)' ;;
  logs)
    count="${1:-50}"
    [[ "$count" =~ ^[1-9][0-9]*$ ]] || die "Specify a positive entry count."
    cloud run services logs read "$SERVICE" --region="$REGION" --limit="$count"
    ;;
  domain-check|domain)
    host="${1-$DOMAIN}"
    validate_domain "$host"
    mapping=(beta run domain-mappings create --domain="$host" --service="$SERVICE" --region="$REGION")
    cloud "${mapping[@]}" --dry-run
    if [[ "$cmd" == domain ]]; then cloud "${mapping[@]}"; fi
    ;;
  domains) cloud beta run domain-mappings list --region="$REGION" ;;
  check) check "$(url)" ;;
  check-domain)
    validate_domain "$DOMAIN"
    [[ "$(cloud beta run domain-mappings describe --domain="$DOMAIN" --region="$REGION" --format='value(spec.routeName)')" == "$SERVICE" ]] ||
      die "The configured domain is not mapped to this service."
    check "https://$DOMAIN"
    ;;
esac
