#!/usr/bin/env bash
# Exercise the helper offline. Only stubs in the temporary directory are called.
set -euo pipefail
root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
scratch="$(mktemp -d)"
trap 'rm -rf -- "$scratch"' EXIT
cp "$root/mms-cloudrun.sh" "$root/mms-cloudbuild.yaml" "$scratch/"
cd "$scratch"
export PATH="$scratch:$PATH"
unset PROJECT_ID SERVICE REGION MMS_DOMAIN MMS_FIRESTORE_DATABASE MMS_SIGNUP_MODE MMS_INVITE_SECRET MMS_GOOGLE_CLIENT_ID MMS_ADMIN_ID
unset BOARD_WIDTH BOARD_HEIGHT MINE_COUNT SCORE_RATE CELL_BONUS IDLE_AFTER DISCONNECT_GRACE
unset DOCKER_HOST DOCKER_CONTEXT DOCKER_CONFIG CLOUDSDK_CONFIG CLOUDSDK_ACTIVE_CONFIG_NAME CLOUDSDK_CORE_ACCOUNT BUILDX_CONFIG BUILDX_BUILDER
cat > gcloud <<'STUB'
#!/usr/bin/env bash
set -eu
printf '%s\n' "$*" >> calls
case "$*" in
  *"databases describe"*"value(type)"*) echo FIRESTORE_NATIVE ;;
  *"databases describe"*|*"service-accounts describe"*|*"secrets describe"*) exit 1 ;;
  *"secrets versions add"*) [[ "$(cat)" == 'Example1' ]]; echo projects/test/secrets/mms-invite/versions/12 ;;
  *"domain-mappings describe"*) echo "${ROUTE_NAME:-multiminesweeper}" ;;
  *"domain-mappings create"*"--dry-run"*) exit "${DRY_RUN_RESULT:-0}" ;;
  *"services describe"*"value(status.url)"*) echo https://service.run.app ;;
  *"run services describe"*)
    if [[ "$*" == *"json("* ]]; then echo "${MOCK_SERVICE}"; fi
    exit "${DESCRIBE_STATUS:-0}" ;;
  *"run revisions describe "*"--format=value(status.imageDigest)"*)
    case "$*" in
      *"describe first "*) echo "${LIVE_IMAGE}" ;;
      *"describe second "*) echo "${NEW_DIGEST}" ;;
      *) exit 1 ;;
    esac ;;
  *"artifacts versions list "*)
    echo "${REGISTRY_DIGEST-$NEW_DIGEST}"
    exit "${REGISTRY_STATUS:-0}" ;;
  *"builds submit "*)
    [[ "$*" == *"--config=$PWD/mms-cloudbuild.yaml"* && -r mms-cloudbuild.yaml ]]
    echo "${BUILD_DIGEST-$NEW_DIGEST}"
    exit "${BUILD_STATUS:-0}" ;;
esac
STUB
cat > sudo <<'STUB'
#!/usr/bin/env bash
set -eu
[[ "$1" == -u && "$2" == "$(id -un)" && "$3 $4 $5 $6" == '-g docker -- env' ]]
[[ "$7" == "HOME=$HOME" && "$8" == "PATH=$PATH" && "$*" == *" docker "* ]]
printf 'sudo as caller with docker group\n' >> calls
shift 5
export MOCK_GROUP=docker
export HOME=/mock/root DOCKER_CONFIG=/wrong CLOUDSDK_CONFIG=/wrong
exec "$@"
STUB
cat > stat <<'STUB'
#!/usr/bin/env bash
[[ "$*" == '-c %G /var/run/docker.sock' ]] || exit 1
echo "${SOCKET_GROUP:-docker}"
STUB
cat > docker <<'STUB'
#!/usr/bin/env bash
set -eu
printf 'docker %s\n' "$*" >> calls
if [[ "${MOCK_GROUP:-}" == docker ]]; then
  [[ "$HOME" == "$PWD/home" && "$DOCKER_CONFIG" == "$PWD/docker config" && "$CLOUDSDK_CONFIG" == "$PWD/gcloud config" ]]
elif [[ -n "${SOCKET_ERROR:-}" && "$*" != "context show" ]]; then
  echo "$SOCKET_ERROR" >&2
  exit 1
fi
case "$*" in
  "version "*) echo 29.0; exit "${VERSION_STATUS:-0}" ;;
  "context show") echo "${DOCKER_CONTEXT:-default}"; exit 0 ;;
  "buildx imagetools inspect "*)
    if [[ -n "${INSPECT_ERROR:-}" ]]; then echo "$INSPECT_ERROR" >&2; exit 1; fi
    echo 'Manifest output'
    exit 0 ;;
  "buildx build "*) [[ "${!#}" == "$PWD" ]] ;;
  *) exit 1 ;;
esac
for arg in "$@"; do
  if [[ "$arg" == --metadata-file=* ]]; then metadata="${arg#*=}"; fi
done
printf '%s\n' "$metadata" >> metadata-files
echo 'Docker Buildx progress'
if [[ -z "${SKIP_METADATA:-}" ]]; then
  printf '{"containerimage.digest":"%s","containerimage.config.digest":"%s"}\n' \
    "${PUSH_DIGEST-$NEW_DIGEST}" "${LIVE_IMAGE##*@}" > "$metadata"
fi
exit "${PUSH_STATUS:-0}"
STUB
cat > curl <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >> calls
case "${!#}" in */api/profile) printf '%s' "${PROFILE_STATUS:-401}" ;; *) printf 200 ;; esac
STUB
cat > git <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >> calls
case "$*" in
  *"status --porcelain"*) printf '%s' "${TRACKED_CHANGES:-}" ;;
  *"rev-parse HEAD"*)
    if grep -q 'pull --ff-only' calls && [[ -z "${UNCHANGED:-}" ]]; then echo after; else echo before; fi ;;
  *"pull --ff-only"*)
    if [[ -f updated-helper ]]; then mv updated-helper mms-cloudrun.sh; fi
    exit "${PULL_STATUS:-0}" ;;
  *) exit 1 ;;
esac
STUB
chmod +x gcloud docker sudo stat curl git
run() { ./mms-cloudrun.sh "$@"; }
expect_failure() { if run "$@" >/dev/null 2>&1; then echo "Unexpected success: $*" >&2; exit 1; fi; }
called() { grep -Fq -- "$1" calls || { echo "Missing command fragment: $1" >&2; exit 1; }; }

expect_failure deploy
printf 'invalid\nextra\n' > .PROJECT_ID
expect_failure setup
printf 'demo-mms-test\n' > .PROJECT_ID
run setup
called --project=demo-mms-test
called 'databases create --database=mms-game --location=asia-northeast3 --type=firestore-native'
called 'roles/run.builder'
called "resource.name=='projects/demo-mms-test/databases/mms-game'"
for group in sessions attempts rooms queue nonces presence chat_blocks reports moderation; do called "ttls update expiresAt --collection-group=mms_$group"; done
MMS_FIRESTORE_DATABASE=mms expect_failure setup

: > calls
printf 'MMS_INVITE_CODE=NeverReadThis\n' > .env
PROJECT_ID=demo-override MMS_GOOGLE_CLIENT_ID=123-abc.apps.googleusercontent.com CELL_BONUS=0 run deploy
called '--project=demo-override run deploy multiminesweeper --region=asia-northeast3'
called '--no-use-http2'
called '--cpu-throttling'
called '--min=0'
called '--timeout=3600s'
called 'MMS_SECURE_COOKIES=true'
called 'MMS_DB_BACKEND=firestore'
called 'MMS_GOOGLE_CLIENT_ID=123-abc.apps.googleusercontent.com'
called 'CELL_BONUS=0'
grep -q NeverReadThis calls && exit 1
grep -q MMS_ADMIN_ID calls && exit 1
MMS_ADMIN_ID=AbC-deF_01234567 run deploy
called 'MMS_ADMIN_ID=AbC-deF_01234567'
: > calls
MMS_ADMIN_ID='' run deploy
grep -Eq ',MMS_ADMIN_ID=($|[ ,])' calls
MMS_ADMIN_ID=admin expect_failure deploy
MMS_ADMIN_ID='AbC-deF_01234567,other=oops' expect_failure deploy
MMS_SIGNUP_MODE=invite expect_failure deploy
MMS_GOOGLE_CLIENT_ID='bad,other=oops' expect_failure deploy
BOARD_WIDTH=12.5 expect_failure deploy
BOARD_HEIGHT=101 expect_failure deploy
BOARD_WIDTH=100 BOARD_HEIGHT=100 MINE_COUNT=2000 run deploy
BOARD_WIDTH=8 BOARD_HEIGHT=8 MINE_COUNT=55 expect_failure deploy
SCORE_RATE=0 expect_failure deploy
DISCONNECT_GRACE=601 expect_failure deploy
IDLE_AFTER=0.5 expect_failure deploy
BOARD_WIDTH=08 BOARD_HEIGHT=8 MINE_COUNT=10 IDLE_AFTER=4.5 run deploy
called 'BOARD_WIDTH=08,BOARD_HEIGHT=8,MINE_COUNT=10,IDLE_AFTER=4.5'
MMS_SIGNUP_MODE=invite MMS_INVITE_SECRET=mms-invite:12 run deploy
called '--update-secrets=MMS_INVITE_CODE=mms-invite:12'
run invite <<< 'Example1' | grep -q 'export MMS_SIGNUP_MODE=invite MMS_INVITE_SECRET=mms-invite:12'
grep -q Example1 calls && exit 1
: > calls
MMS_ADMIN_ID=AbC-deF_01234567 run deploy --source-only
called 'services describe multiminesweeper'
called 'run deploy multiminesweeper'
called '--source='
grep -Eq -- '--update-env-vars|--update-secrets|--remove-secrets|--(no-)?cpu-throttling|--min=' calls && exit 1

: > calls
run domain-check
called 'domain-mappings create --domain=multiminesweeper.cloud.run --service=multiminesweeper --region=asia-northeast3 --dry-run'
expect_failure domain 'bad.cloud.run'
expect_failure domain 'not-a-cloud-name.example'
DRY_RUN_RESULT=1 expect_failure domain
[[ "$(wc -l < calls)" == 2 ]]
run domain
[[ "$(wc -l < calls)" == 4 ]]
run check >/dev/null
run check-domain >/dev/null
called 'https://multiminesweeper.cloud.run/healthz'
called 'https://service.run.app/api/profile'
ROUTE_NAME=wrong-service expect_failure check-domain
PROFILE_STATUS=200 expect_failure check

image=asia-northeast3-docker.pkg.dev/demo-mms-test/cloud-run-source-deploy/multiminesweeper
export NEW_DIGEST="sha256:$(printf 'a%.0s' {1..64})"
export LIVE_IMAGE="$image@sha256:$(printf 'b%.0s' {1..64})"
# Traffic is pinned to "first". The latest ready revision has the candidate
# image but should only trigger a warning if it actually receives traffic.
export MOCK_SERVICE='{"status":{"latestReadyRevisionName":"second","traffic":[{"revisionName":"first","percent":100},{"revisionName":"second","percent":0}]}}'
for command in update-image update-deploy update-deploy-local; do
  : > calls
  expect_failure "$command" extra
  TRACKED_CHANGES=' M Dockerfile' expect_failure "$command"
  grep -q 'pull --ff-only' calls && exit 1
  PULL_STATUS=1 expect_failure "$command"
  grep -Eq 'run deploy|builds submit|artifacts versions list|docker buildx build' calls && exit 1

  # Simulate a pull that changed the helper itself.
  : > calls
  printf '#!/usr/bin/env bash\necho refreshed >> calls\n' > updated-helper
  chmod +x updated-helper
  run "$command"
  called refreshed
  cp "$root/mms-cloudrun.sh" .

  : > calls
  run "$command" >/dev/null 2>>calls
  called 'pull --ff-only'
  called 'run revisions describe first '
  called 'run deploy multiminesweeper'
  called "--image=$image@$NEW_DIGEST"
  grep -Eq -- 'WARNING:|describe second |--source=|--update-env-vars|--update-secrets|--remove-secrets|--(no-)?cpu-throttling|--min=' calls && exit 1
  if [[ "$command" == update-image ]]; then
    called 'artifacts versions list'
    called '--package=multiminesweeper'
    called '--repository=cloud-run-source-deploy'
    called '--location=asia-northeast3'
    called '--sort-by=~create_time'
    called '--limit=1'
    grep -Eq 'builds submit|--build-service-account|docker buildx build' calls && exit 1
  elif [[ "$command" == update-deploy ]]; then
    called 'builds submit'
    called '--service-account=projects/demo-mms-test/serviceAccounts/mms-build@demo-mms-test.iam.gserviceaccount.com'
    called "--substitutions=_IMAGE=$image"
    called 'value(results.images[0].digest)'
    grep -Eq 'artifacts versions list|docker buildx build' calls && exit 1
  else
    called "docker buildx imagetools inspect $image:latest"
    grep -q 'sudo' calls && exit 1
    called 'docker buildx build'
    called '--platform=linux/amd64'
    called "--tag=$image:latest"
    called '--push'
    called '--metadata-file='
    grep -Eq 'builds submit|artifacts versions list' calls && exit 1
  fi

  # A warning must precede deployment and must not cancel the requested operation.
  : > calls
  LIVE_IMAGE="$image@$NEW_DIGEST" run "$command" >/dev/null 2>>calls
  awk -v digest="$NEW_DIGEST" '/WARNING:/ && index($0,digest) { warned=1 }
    /run deploy / { exit !warned }' calls
  called "--image=$image@$NEW_DIGEST"

  : > calls
  DESCRIBE_STATUS=1 expect_failure "$command"
  grep -Eq 'builds submit|run deploy|docker buildx build' calls && exit 1
  MOCK_SERVICE='{}' expect_failure "$command"
  LIVE_IMAGE=invalid expect_failure "$command"
  grep -q 'run deploy' calls && exit 1
done

: > calls
REGISTRY_STATUS=1 expect_failure update-image
REGISTRY_DIGEST='' expect_failure update-image
REGISTRY_DIGEST=latest expect_failure update-image
BUILD_STATUS=1 expect_failure update-deploy
BUILD_DIGEST=sha256:short expect_failure update-deploy
PUSH_STATUS=1 expect_failure update-deploy-local
SKIP_METADATA=1 expect_failure update-deploy-local
PUSH_DIGEST=sha256:short expect_failure update-deploy-local
grep -q 'run deploy' calls && exit 1

# Never invoke root's Docker configuration. Only a permission error on the
# standard local socket may use the caller's identity with the docker group.
: > calls
denied='permission denied while trying to connect to the docker API at unix:///var/run/docker.sock'
SOCKET_ERROR='Docker daemon stopped' expect_failure update-deploy-local
SOCKET_ERROR="$denied" SOCKET_GROUP=root expect_failure update-deploy-local
SOCKET_ERROR="$denied" DOCKER_CONTEXT=other expect_failure update-deploy-local
SOCKET_ERROR="$denied" DOCKER_HOST=tcp://other expect_failure update-deploy-local
grep -Eq 'sudo|buildx build|run deploy' calls && exit 1

export HOME="$PWD/home" DOCKER_CONFIG="$PWD/docker config" CLOUDSDK_CONFIG="$PWD/gcloud config"
SOCKET_ERROR="$denied" VERSION_STATUS=1 expect_failure update-deploy-local
SOCKET_ERROR="$denied" INSPECT_ERROR='failed to fetch anonymous token: 403 Forbidden' expect_failure update-deploy-local
called "docker buildx imagetools inspect $image:latest"
grep -Eq 'buildx build|run deploy' calls && exit 1
: > calls
SOCKET_ERROR="$denied" run update-deploy-local >/dev/null 2>>calls
called 'sudo as caller with docker group'
called 'docker buildx build'
called "--image=$image@$NEW_DIGEST"

: > calls
INSPECT_ERROR='401 Unauthorized' expect_failure update-deploy-local
INSPECT_ERROR='connection timed out' expect_failure update-deploy-local
grep -Eq 'buildx build|run deploy' calls && exit 1
INSPECT_ERROR="ERROR: $image:latest: not found" run update-deploy-local >/dev/null 2>>calls
called "--image=$image@$NEW_DIGEST"

# A local image reference supplies the project only when no project was set.
: > calls
mv .PROJECT_ID saved-project
printf '%s\n' "$image:latest" > .image
run update-deploy-local >/dev/null 2>>calls
called "--tag=$image:latest"
called "--image=$image@$NEW_DIGEST"
called '--project=demo-mms-test run deploy'

: > calls
REGION=us-west1 expect_failure update-deploy-local
SERVICE=staging expect_failure update-deploy-local
printf '%s\n' 'touch sourced-image' "$image:latest" > .image
expect_failure update-deploy-local
[[ ! -e sourced-image ]]
grep -Eq 'docker buildx build|run deploy' calls && exit 1

mv saved-project .PROJECT_ID
run update-deploy-local >/dev/null 2>>calls
called "--image=$image@$NEW_DIGEST"
: > calls
PROJECT_ID=demo-override run update-deploy-local >/dev/null 2>>calls
called "--image=${image/demo-mms-test/demo-override}@$NEW_DIGEST"
called '--project=demo-override run deploy'

: > calls
MOCK_SERVICE='{"status":{"latestReadyRevisionName":"second","traffic":[{"revisionName":"first","percent":90},{"latestRevision":true,"percent":10}]}}' \
  REGION=us-west1 SERVICE=staging run update-image >/dev/null 2>>calls
called '--location=us-west1'
called '--package=staging'
called 'run revisions describe second '
called 'WARNING:'
called "--image=us-west1-docker.pkg.dev/demo-mms-test/cloud-run-source-deploy/staging@$NEW_DIGEST"

for command in update-deploy update-deploy-local; do
  : > calls
  UNCHANGED=1 run "$command" >/dev/null 2>>calls
  called 'WARNING: Git HEAD is unchanged'
  called "--image=$image@$NEW_DIGEST"
done
while IFS= read -r file; do [[ ! -e "$file" ]] || exit 1; done < metadata-files

run logs 30
called 'services logs read multiminesweeper --region=asia-northeast3 --limit=30'
expect_failure logs -1
printf 'Cloud Run helper checks passed.\n'
