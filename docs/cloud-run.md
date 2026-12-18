# MultiMinesweeper를 Google Cloud Run에 배포하기

[README](../README.md) · [배포 스크립트](../mms-cloudrun.sh)

목표 주소는 **`https://multiminesweeper.cloud.run`**입니다. Cloud Run에는 서비스 ID `multiminesweeper`로 배포하고, 배포가 정상인지 확인한 뒤 `multiminesweeper.cloud.run`을 연결합니다. 이 주소의 사용 가능 여부는 대상 프로젝트에서 `domain-check`로 확인하세요. [Cloud Run 맞춤 URL](https://docs.cloud.google.com/run/docs/custom-urls)

| 설정 | 기본값 |
| --- | --- |
| `REGION` | `asia-northeast3` (서울) |
| `SERVICE` | `multiminesweeper` |
| `MMS_DOMAIN` | `multiminesweeper.cloud.run` |
| `MMS_FIRESTORE_DATABASE` | `mms-game` (Firestore Native 전용 데이터베이스) |
| 빌드 계정, 실행 계정 | `mms-build`, `mms-run` |

## 1. 대상 확인과 준비

Google Cloud Shell에서 결제가 연결된 프로젝트를 선택하고 **이 저장소의 루트**에서 실행하세요. 기존 `.PROJECT_ID`가 있다면 먼저 내용을 확인하세요. 환경 변수 `PROJECT_ID`가 파일보다 우선합니다. 기본값을 바꾼다면 준비 단계부터 다음 배포까지 같은 값을 사용하세요.

```bash
gcloud config get-value project > .PROJECT_ID
./mms-cloudrun.sh project
./mms-cloudrun.sh billing
./mms-cloudrun.sh files
```

대상 프로젝트와 결제 상태, 소스 업로드 목록을 확인한 뒤 아래 명령을 실행합니다. `setup`은 API 활성화, 서비스 계정과 데이터베이스 생성, IAM 변경 및 TTL 설정 권한이 필요합니다. 프로젝트에 리소스가 생성되고 사용료가 발생할 수 있습니다.

```bash
./mms-cloudrun.sh setup
```

- `mms-build`에 `roles/run.builder`를 부여합니다. `mms-run`에는 선택한 데이터베이스에 한해 `roles/datastore.user`를 부여합니다. 실행 계정의 기본 사용자 인증 정보를 사용하므로 서비스 계정 키 파일을 올리지 마세요. 브라우저가 Firestore를 직접 읽고 쓰는 권한은 필요 없습니다. [Firestore 데이터베이스 관리](https://firebase.google.com/docs/firestore/manage-databases) · [Firestore IAM](https://docs.cloud.google.com/firestore/native/docs/security/iam)
- `mms_sessions`, `mms_attempts`, `mms_nonces`, `mms_rooms`, `mms_queue`의 `expiresAt`에 TTL을 설정합니다. 만료된 문서는 삭제 전에도 앱에서 거부합니다. 계정과 전적은 별도 컬렉션에 보관합니다. [Firestore TTL](https://firebase.google.com/docs/firestore/ttl)
- 배포자에게는 Cloud Run 소스 배포 권한, Service Usage Consumer 역할, 두 서비스 계정을 사용할 권한이 필요합니다. 공개 서비스를 만들기 위해 호출자 IAM 검사를 해제할 권한과 이를 허용하는 조직 정책도 필요합니다. [소스 배포 권한](https://docs.cloud.google.com/run/docs/deploying-source-code) · [공개 접속](https://docs.cloud.google.com/run/docs/authenticating/public)

## 2. 로그인과 가입 정책 선택

첫 배포의 기본값은 자유 가입, 닉네임과 비밀번호 로그인, 게스트 플레이입니다. 스크립트는 로컬 `.env`를 읽지 않습니다. 아래 설정은 필요한 경우 배포할 셸에서 지정하세요. `closed`와 `invite`는 신규 회원 가입에 적용됩니다. 기존 회원과 게스트는 계속 플레이할 수 있습니다.

| 목적 | 배포 전에 실행할 명령 |
| --- | --- |
| 자유 가입 | `export MMS_SIGNUP_MODE=open` |
| 신규 가입 중단 | `export MMS_SIGNUP_MODE=closed` |
| 초대 가입 | `./mms-cloudrun.sh invite` 실행 후 출력된 `export` 명령 실행 |

`invite`에 대소문자를 구분하는 영문과 숫자 8자리를 입력합니다. 입력값은 화면에 표시되지 않습니다. 명령은 Secret Manager의 `mms-invite`에 새 버전을 추가하고 실행 계정에 해당 시크릿의 읽기 권한을 부여합니다. 배포에는 `MMS_SIGNUP_MODE=invite`와 `MMS_INVITE_SECRET=mms-invite:버전번호`가 사용됩니다. 코드 교체 때도 새 버전을 선택하고 `deploy`를 실행하세요. [Cloud Run 시크릿 설정](https://docs.cloud.google.com/run/docs/configuring/services/secrets)

### Google 로그인

1. Google Auth Platform에서 동의 화면을 구성하고 **웹 애플리케이션** OAuth 클라이언트를 만드세요. [Google 웹 클라이언트 설정](https://developers.google.com/identity/gsi/web/guides/get-google-api-clientid)
2. 승인된 JavaScript 원본에 `https://multiminesweeper.cloud.run`을 등록하세요. 기본 주소에서도 시험하려면 `./mms-cloudrun.sh url`이 출력한 HTTPS 원본을 추가합니다. 로컬에서는 `http://localhost:8080`을 사용합니다. 경로나 쿼리는 붙이지 않습니다.
3. 클라이언트 ID를 설정하고 일반 `deploy`를 실행합니다. 클라이언트 보안 비밀은 필요 없습니다.

```bash
export MMS_GOOGLE_CLIENT_ID='발급받은-웹-클라이언트-ID'
```

서버는 ID 토큰의 서명, 대상, 발급자, 시간과 일회용 nonce를 확인합니다. 첫 Google 로그인에서 닉네임을 정합니다. 이미 등록된 비밀번호 계정과 자동으로 연결되지 않습니다. 설정을 끄려면 `export MMS_GOOGLE_CLIENT_ID=''` 후 다시 배포하세요. 기존 Google 회원은 이 설정이 꺼진 동안 다시 로그인할 수 없습니다. [Google ID 토큰 검증](https://developers.google.com/identity/gsi/web/guides/verify-google-id-token)

## 3. 소스 배포와 확인

```bash
./mms-cloudrun.sh deploy
./mms-cloudrun.sh status
./mms-cloudrun.sh url
./mms-cloudrun.sh check
```

`deploy`는 현재 체크아웃을 Cloud Build에서 [Dockerfile](../Dockerfile)로 빌드합니다. 로컬 DB, `.env`, `.PROJECT_ID`와 테스트 파일은 업로드에서 제외합니다. 기존 로컬 게임이나 계정이 자동으로 Firestore에 복사되지는 않습니다.

서비스에는 CPU 1개와 메모리 512 MiB, 인스턴스 0~3개, 인스턴스당 동시 요청 80개를 설정합니다. `/healthz`에서 Firestore 읽기 권한까지 확인해야 새 인스턴스가 시작됩니다. `check`는 기본 `.run.app` 주소에서 로비, 상태 점검, 세션 조회가 HTTP 200을 반환하고 로그인하지 않은 전적 조회가 401을 반환하는지 검사합니다.

## 4. multiminesweeper.cloud.run 연결

```bash
./mms-cloudrun.sh domain-check
./mms-cloudrun.sh domain
./mms-cloudrun.sh domains
./mms-cloudrun.sh check-domain
```

`domain-check`는 `--dry-run`으로 확인합니다. `domain`은 사전 검사를 다시 통과하면 실제 연결을 요청합니다. 연결이 준비된 뒤 `check-domain`은 대상 서비스가 맞는지 검사하고 공개 주소에서 HTTP 점검을 반복합니다. [도메인 연결 명령](https://docs.cloud.google.com/sdk/gcloud/reference/beta/run/domain-mappings/create)

주소가 다르면 브라우저 쿠키도 분리됩니다. 2~4개의 브라우저 프로필에서 같은 `multiminesweeper.cloud.run` 주소를 열고 회원 로그인, 방 초대, 전원 준비 후 시작, 새로고침 후 복귀, 전적 갱신을 확인하세요.

빠른 대전은 Firestore의 `mms_queue`에서 모드·인원·보드 조합별로 대기열을 분리합니다. 일반과 하드코어에 한 명씩 접속해 서로 매칭되지 않는지 확인한 뒤 같은 조건으로 정원을 채워 보세요. [100×100 보드](large-board.jpg)에서는 지도로 모서리에 이동해 깃발을 꽂고 새로고침 후 본인에게만 표시가 남아 있는지도 확인하세요.

## 업데이트와 운영

| 작업 | 명령 |
| --- | --- |
| 현재 소스만 배포하고 기존 설정 유지 | `./mms-cloudrun.sh deploy --source-only` |
| 추적하는 원격 브랜치로 갱신 후 소스만 배포 | `./mms-cloudrun.sh update-deploy` |
| 최근 리비전과 트래픽 확인 | `./mms-cloudrun.sh status` |
| 최근 로그 100개 확인 | `./mms-cloudrun.sh logs 100` |
| 빌드와 데이터베이스 역할 다시 부여 | `./mms-cloudrun.sh fix-iam` |

`update-deploy`는 추적 중인 파일에 변경이 없을 때 `git pull --ff-only`로 갱신합니다. 가입 방식, Google 클라이언트 ID, 보드와 점수 설정을 바꾸려면 셸에서 해당 변수를 지정하고 일반 `deploy`를 실행하세요. 생략한 선택 설정은 기존 서비스 값을 유지합니다. `REGION`, `SERVICE`, `MMS_FIRESTORE_DATABASE`를 별도로 지정한 경우 셸을 다시 연 뒤에도 값을 확인하세요.

Cloud Run의 WebSocket 요청 제한 시간을 60분으로 두고 컨테이너까지의 HTTP/2를 끕니다. 브라우저는 연결이 끊기면 자동으로 재접속합니다. 각 인스턴스는 Firestore 트랜잭션과 변경 구독으로 같은 방을 공유합니다. 로비에서는 WebSocket을 열지 않습니다. [Cloud Run WebSocket 운영](https://docs.cloud.google.com/run/docs/triggering/websockets)

게임방에서 연결을 유지하면 Cloud Run 사용료와 상태 동기화에 따른 Firestore 읽기·쓰기 비용이 발생할 수 있습니다. 인스턴스 수가 0이어도 이미지, 빌드, 데이터 보관 등에 비용이 들 수 있습니다. 실제 이용량에 맞춰 예산 알림과 로그를 확인하세요.
