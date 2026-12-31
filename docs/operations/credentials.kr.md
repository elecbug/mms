# Cloud Run 인증과 레지스트리 오류 진단

[배포](../cloud-run.kr.md) · [English](credentials.md) · **한국어** · [명령어](commands.kr.md) · [서버 점검](configuration.kr.md) · [플레이어 로그인](../architecture/accounts.kr.md)

**가장 먼저 실패한 명령**부터 확인하세요. 로컬 코드가 최신이고 게임이 정상 서비스 중이어도 명령줄의 계정으로 서비스 정보를 읽지 못할 수 있습니다. 아래에서 계정 선택, 서비스 접근, Docker 설정, 레지스트리 접근과 실행 중인 서버 상태를 나눠 확인합니다.

[증상](#첫-오류로-범위-좁히기) · [CLI 계정](#cli-계정-확인) · [토큰 오류](#cloud-run이-자격-증명을-거부할-때) · [레지스트리 403](#docker에서-이미지를-읽거나-푸시할-수-없을-때) · [권한](#어떤-계정에-권한이-필요한가) · [이후 작업](#실패한-단계에서-이어서-확인하기)

## 첫 오류로 범위 좁히기

| 첫 실패 | 해당 동작 | 먼저 볼 부분 |
| --- | --- | --- |
| `run.googleapis.com`의 `Services.GetService`에서 `UNAUTHENTICATED` 또는 `ACCESS_TOKEN_TYPE_UNSUPPORTED` | Cloud Run 관리 API가 전달된 자격 증명을 거부했습니다. | [CLI 계정과 우선 적용 설정](#cli-계정-확인)을 확인합니다. 활성 계정 이름 하나로 실제 전달된 토큰을 특정할 수 없습니다. |
| `run.services.get`을 명시한 `PERMISSION_DENIED` | 대상 서비스 조회 | 호출 주체, 실제 프로젝트, 리전, 서비스 ID, 권한과 조건을 확인합니다. [Cloud Run 서비스 조회](https://docs.cloud.google.com/run/docs/reference/rest/v1/namespaces.services/get)를 참고하세요. |
| `unix:///var/run/docker.sock`에서 `permission denied` | 로컬 엔진 연결 | 레지스트리를 보기 전에 [Docker 컨텍스트](#클라이언트와-엔진-확인)와 소켓 정책을 확인합니다. |
| `REGION-docker.pkg.dev`의 `failed to fetch anonymous token`, 401 또는 403 | 이미지 조회 또는 푸시 | 정확한 [레지스트리 호스트와 사용자](#해당-호스트의-설정만-검사)를 확인한 뒤 저장소 접근 권한을 봅니다. 메시지만으로 인증 도우미 누락과 접근 거부를 구분하기 어렵습니다. |
| 제출 후 Cloud Build 실패 | 원격 소스 빌드 | 처음 실패한 빌드 단계, 소스 보관 위치와 [빌드 계정](#어떤-계정에-권한이-필요한가)을 확인합니다. |
| 새 리비전의 시작 프로브 실패 | 컨테이너 시작 또는 저장소 읽기 | [서버 설정과 상태](configuration.kr.md#상태-점검), 해당 리비전의 실행 계정과 선택한 Firestore DB를 확인합니다. |
| 배포한 화면은 열리지만 Google 로그인 실패 | 브라우저 로그인 | [웹 클라이언트 ID와 허용 출처](../cloud-run.kr.md#google-로그인), [계정 처리 순서](../api/auth.kr.md)를 확인합니다. |

개인 터미널에서 실행하세요. 프로젝트 ID, 계정과 레지스트리 경로는 필요에 따라 가리세요. 액세스 토큰, 자격 증명 파일, Docker 구성 전체, 쿠키와 환경 변수 전체를 이슈에 붙여 넣지 마세요. 자격 증명을 확인하기 전에는 셸 명령 추적을 끄세요.

## CLI 계정 확인

### 로컬 점검

스크립트를 실행하는 셸에서 저장소 루트를 열고 다음을 실행합니다. 계정 이름은 로컬에서 확인하세요.

```bash
./mms-cloudrun.sh project
gcloud config configurations list --filter='is_active:true' --format='value(name)'
gcloud auth list --filter='status:ACTIVE' --format='value(account)'
gcloud config get project
```

- 스크립트는 Cloud Run에 접속하지 않고 [선택한 대상](commands.kr.md#대상)을 표시합니다. 보통 서비스 ID는 `multiminesweeper`, 공개 호스트는 `multiminesweeper.cloud.run`입니다. 스크립트가 원격 명령에 직접 프로젝트를 지정합니다. 개별 명령을 실행하기 전에 CLI 프로젝트와 비교하세요.
- [이름 있는 구성](https://docs.cloud.google.com/sdk/docs/configurations)에는 CLI 속성 집합이 있습니다. 셸, OS 사용자, `CLOUDSDK_CONFIG`가 다르면 다른 구성을 선택할 수 있습니다. [인증된 계정 목록](https://docs.cloud.google.com/sdk/gcloud/reference/auth/list)에서 저장된 활성 계정을 확인합니다. 새 구성이거나 외부에서 자격 증명을 전달하는 환경에서는 비어 있을 수 있습니다.
- `.image`만으로 프로젝트를 정하면 `project`와 `update-deploy-local`에서는 동작할 수 있습니다. `status`와 다른 명령에는 `PROJECT_ID` 또는 유효한 `.PROJECT_ID`가 필요합니다. 셸 변수는 내보내야 자식 프로세스에서 실행하는 스크립트가 읽습니다.

### 자격 증명을 출력하지 않고 우선 적용 설정 찾기

Python 3와 로컬 [gcloud 속성 조회](https://docs.cloud.google.com/sdk/gcloud/reference/config/get)를 사용합니다. 값이 있는 환경 변수의 **이름**과 선택한 CLI 속성의 설정 여부를 표시합니다. 속성 읽기에 실패하면 따로 표시합니다. 토큰을 요청하거나 프로젝트 API를 호출하지 않습니다.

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

Google의 [자격 증명 적용 순서](https://docs.cloud.google.com/sdk/docs/authenticate)와 [환경 변수 우선순위](https://docs.cloud.google.com/sdk/docs/properties)를 참고해 결과를 읽으세요.

1. 환경에 직접 지정한 액세스 토큰이 먼저입니다. 그다음 액세스 토큰 파일, 별도 지정한 자격 증명 파일, 활성 계정 순서입니다. 환경 변수는 대응하는 저장 속성보다 우선할 수 있습니다. CLI를 직접 호출할 때 파일을 지정하는 플래그도 확인하세요.
2. 처음 사용할 자격 증명을 고른 뒤 서비스 계정 가장 설정에 따라 최종 호출 주체가 바뀔 수 있습니다. 이 값도 따로 봅니다. 선택한 구성에서 자격 증명을 의도적으로 비활성화했는지 확인하세요.
3. `GOOGLE_APPLICATION_CREDENTIALS`는 애플리케이션 라이브러리와 일부 Docker 인증 도우미에 영향을 줄 수 있습니다. 로컬 [애플리케이션 기본 자격 증명(ADC)](https://docs.cloud.google.com/docs/authentication/troubleshoot-adc)과 CLI 대화형 로그인은 쓰임새가 다릅니다. ADC를 새로 발급했다는 사실만으로 CLI가 어떤 계정을 사용했는지 알 수 없습니다.

## Cloud Run이 자격 증명을 거부할 때

기존 서비스라면 코드를 당기거나 빌드하거나 배포하지 않고 조회만 다시 시도합니다. 이 단계에서는 Cloud Run API에 접속합니다.

```bash
./mms-cloudrun.sh status
```

토큰 형식 거부는 해당 요청에서 API가 자격 증명을 받아들이지 않았다는 뜻입니다. 누가 지정했는지, 다른 자격 증명이 만료됐는지, 이전 문제를 해결한 조치가 무엇이었는지까지 알 수는 없습니다. [Google Cloud 액세스 토큰과 ID 토큰](https://docs.cloud.google.com/docs/authentication/token-types)은 목적이 다릅니다. 게임의 브라우저 로그인용 인증 정보는 Cloud Run 관리 API 호출용으로 사용할 수 없습니다.

| 확인한 내용 | 의도한 계정으로 복구하는 방법 |
| --- | --- |
| 예상하지 않은 셸 설정 | 개인 대화형 셸이라면 더 이상 사용하지 않는 것으로 확인한 변수만 제거합니다. 예를 들어 `unset CLOUDSDK_AUTH_ACCESS_TOKEN`입니다. 변수를 지정한 셸 시작 파일이나 실행 프로그램도 확인합니다. |
| 예상하지 않은 저장 속성 | 먼저 선택한 구성을 확인합니다. 본인이 쓰던 오래된 파일 설정이라면 `gcloud config unset auth/access_token_file`로 그 속성을 제거할 수 있습니다. [속성 해제](https://docs.cloud.google.com/sdk/gcloud/reference/config/unset)는 구성을 변경합니다. 참조하던 파일은 남습니다. |
| 조직 관리 로그인, 외부 계정 연동, Cloud Shell 또는 의도한 서비스 계정 가장 | 정해진 인증 경로를 유지합니다. 원래 절차로 세션을 갱신하세요. 관리 주체와 함께 대상 계정, 세션이나 토큰 공급원 만료 여부를 확인합니다. |
| 별도 설정을 사용하지 않는 일반 대화형 개발 환경 | 의도한 계정으로 CLI를 다시 인증하고 아래의 조회만 재시도합니다. 첫 명령은 로컬 자격 증명을 갱신합니다. |
| 조회 성공 후 다른 동작에서 구체적인 권한 오류 | 실패한 단계로 이동합니다. 권한을 요청하기 전에 리소스와 요청 주체를 확인합니다. |

```bash
gcloud auth login
./mms-cloudrun.sh status
```

설정을 여러 개 바꾸고 한 번만 재시도하면 성공 원인을 한 가지로 좁히기 어렵습니다. 하나를 바꾸고 같은 조회를 반복해 결과를 기록하세요. 진단을 위해 모든 계정의 인증을 철회하거나 서비스 계정 키를 만들 필요는 없습니다.

## Docker에서 이미지를 읽거나 푸시할 수 없을 때

### 클라이언트와 엔진 확인

`update-deploy-local`을 실행하는 OS 사용자로 실행하세요. 신뢰할 수 있는 로컬 Docker 컨텍스트를 사용하세요. 버전 조회는 선택한 데몬에 접속합니다.

```bash
docker context show
docker version --format '{{.Server.Version}}'
docker buildx version
```

[스크립트](../../mms-cloudrun.sh)는 먼저 호출자의 Docker 클라이언트를 사용합니다. Linux에서 기본 소켓에 대한 접근 거부 문구가 있고 `DOCKER_HOST`가 비어 있으며 현재 컨텍스트가 `default`이고 소켓 그룹이 `docker`일 때만 예외 처리를 합니다. 해당 작업 동안 같은 사용자가 Docker 그룹으로 실행합니다. 권한 요청이 예상한 동작인지 확인하세요. 레지스트리 문제를 진단하기 위해 시스템 전체 권한을 바꾸지 마세요.

예외 처리 시 `HOME`과 `PATH`를 넘기고, `DOCKER_CONFIG`, `CLOUDSDK_CONFIG`, `CLOUDSDK_ACTIVE_CONFIG_NAME`, `CLOUDSDK_CORE_ACCOUNT`, `BUILDX_CONFIG`와 `BUILDX_BUILDER` 중 값이 비어 있지 않은 변수도 명시적으로 전달합니다. 그 밖의 변수는 로컬 sudo 정책의 영향을 받을 수 있습니다. 스크립트 전체를 root로 실행하면 두 자격 증명 구성이 모두 달라질 수 있습니다. [Google의 Docker 인증 안내](https://docs.cloud.google.com/artifact-registry/docs/docker/authentication)를 참고하세요.

### 해당 호스트의 설정만 검사

Bash와 `jq`로 별도의 `--config` 플래그 없이 쓰는 [Docker 클라이언트 설정](https://docs.docker.com/reference/cli/docker/)을 읽습니다. 기본 리전의 키는 `asia-northeast3-docker.pkg.dev`입니다. 스킴, 프로젝트, 저장소, 태그를 포함하지 않습니다.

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

- `usesGcloud: true`면 해당 호스트가 gcloud 인증 도우미와 연결됩니다. CLI 계정을 확인하고 Docker와 gcloud를 [같은 PATH](https://docs.cloud.google.com/sdk/gcloud/reference/auth/configure-docker)에서 찾을 수 있는지 봅니다. 이 설정만으로 토큰 유효성이나 쓰기 권한은 확인할 수 없습니다.
- `hasHelper`가 참이고 `usesGcloud`가 거짓이면 다른 도우미를 의도적으로 설정했을 수 있습니다. 그 도우미가 어떤 계정을 쓰는지 확인하세요. 호스트별 도우미는 같은 호스트의 `auths` 항목보다 우선합니다. 기본 저장소나 인증 항목도 함께 존재할 수 있습니다.
- 호스트가 빠져 있고 대화형 gcloud 인증 도우미를 사용하기로 했다면 다음 명령으로 로컬 Docker 도우미 구성을 갱신합니다. 제안한 변경을 검토한 후 호스트 설정 검사를 다시 실행합니다. 이 명령은 IAM 권한을 부여하지 않습니다.

```bash
gcloud auth configure-docker "${REGION:-asia-northeast3}-docker.pkg.dev"
```

### 레지스트리 읽기와 쓰기 구분

다음 **원격 조회**를 하려면 스크립트의 대상과 일치하는 `PROJECT_ID`를 명시하세요. `REGION`과 `SERVICE`도 맞추세요. 사용하려는 기존 저장소에만 실행하세요. 빌드 없이 스크립트의 [이미지 매니페스트 검사](https://docs.docker.com/reference/cli/docker/buildx/imagetools/inspect/)를 재현합니다.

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

1. [저장소 조회](https://docs.cloud.google.com/sdk/gcloud/reference/artifacts/repositories/describe)가 실패하면 CLI 계정, 저장소 이름과 위치를 확인하세요. 스크립트는 Docker 저장소를 기대합니다. CLI의 저장소 조회와 Docker의 매니페스트 조회는 별개의 클라이언트를 사용합니다.
2. 이 검사에서는 매니페스트 조회 오류가 나면 모두 중단합니다. 배포 스크립트는 첫 푸시를 위해 이미지나 태그가 없다는 특정 오류를 허용합니다. 태그가 없다는 사실만으로 저장소의 존재나 쓰기 가능 여부를 확인할 수 없습니다.
3. 읽기는 성공하지만 푸시가 거부되면 Docker가 사용하는 계정이 정확한 저장소에서 [Artifact Registry Writer](https://docs.cloud.google.com/artifact-registry/docs/docker/pushing-and-pulling) 권한을 가졌는지 확인합니다. 여기서는 쓰기를 시험하지 않습니다. 실제 푸시는 나중에 배포가 실패해도 `latest` 태그를 바꿀 수 있습니다.

## 어떤 계정에 권한이 필요한가

| 주체 | 이 프로젝트에서 쓰는 곳 | 확인할 사항 |
| --- | --- | --- |
| 우선 적용 설정까지 반영한 CLI 호출 계정 | `status`, 배포, 이미지 버전 조회와 Cloud Build 제출 | 실행 경로에 따라 [소스 배포](https://docs.cloud.google.com/run/docs/deploying-source-code) 또는 [이미지 배포](https://docs.cloud.google.com/run/docs/deploying)에 필요한 권한을 봅니다. 계정을 연결할 때는 그 계정을 사용할 권한도 필요합니다. |
| Docker에서 실제로 쓰는 계정 | 로컬 Buildx 조회와 푸시 | 저장소 위치와 푸시할 계정의 권한을 확인합니다. 인증 도우미는 요청 주체를 지정하는 역할을 합니다. |
| `mms-build` | 소스 배포와 제출한 클라우드 빌드 | 스크립트에서 이 [빌드 계정](https://docs.cloud.google.com/run/docs/configuring/services/build-service-account)을 지정하며 초기 설정 시 `roles/run.builder`를 부여합니다. 로컬 Buildx는 Docker 클라이언트를 사용합니다. |
| `mms-run` | [서비스 실행 계정](https://docs.cloud.google.com/run/docs/configuring/services/service-identity) | 스크립트가 `roles/datastore.user`에 대상 DB로 제한하는 조건을 붙입니다. 별도 초대 명령에서 해당 보안 비밀에 접근할 권한을 부여합니다. 실제 리비전과 DB를 확인합니다. |
| `MMS_ADMIN_ID`로 지정한 게임 회원 | 채팅 검토, 선물과 공지 | 애플리케이션이 확인하는 역할입니다. 배포와 저장소 접근에는 각각 별도 계정 권한이 필요합니다. |

`fix-iam`은 서비스 계정을 만들고 프로젝트에 권한 바인딩을 추가할 수 있습니다. CLI 계정을 정하거나 실행자에게 레지스트리 푸시 권한을 주지는 않습니다. `setup`은 리소스를 만들고 API도 켤 수 있습니다. 두 명령은 변경 작업으로 계획하세요.

## 실패한 단계에서 이어서 확인하기

배포를 재시도하기 전에 [어떤 변경이 이미 반영됐을지](commands.kr.md#실패-시-남는-변경) 확인합니다. Git 커밋, 예상 이미지 다이제스트, 실패한 명령 이름, 민감한 값을 가린 오류 코드, 리전과 시각을 기록하세요. 업로드가 끝났다면 `update-image` 실행 전 최신 이미지가 무엇인지 확인합니다. Git과 이미지는 서로 다른 시점에 바뀔 수 있습니다. 준비된 리비전도 트래픽이 0일 수 있습니다.

승인된 배포 후 다음 조회로 트래픽과 기본 주소를 확인합니다. 연결한 호스트도 있다면 `./mms-cloudrun.sh check-domain`을 추가로 실행합니다. 이 명령은 먼저 대상 서비스로 연결되는지 확인합니다.

```bash
./mms-cloudrun.sh status
./mms-cloudrun.sh check
```

스크립트는 HTTP 200 세 번과 비로그인 `/api/profile`에서 **401**을 기대합니다. 마지막 응답은 비공개 정보에 대한 접근 검사 성공입니다. 서비스 조회 중 CLI 인증에 실패하면 해당 HTTP 요청을 보내기 전에 멈춥니다. 배포 실패로 판단하기 전에 [검사 순서](commands.kr.md#http-점검)와 [클라이언트 버전](../architecture/assets.kr.md#첫-점검)을 확인하세요.
