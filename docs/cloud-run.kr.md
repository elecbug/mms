# MultiMinesweeper를 Google Cloud Run에 배포하기

[English](cloud-run.md) · **한국어**

[README](../README.kr.md) · [배포 스크립트](../mms-cloudrun.sh) · [명령어](operations/commands.kr.md) · [서버 설정과 복구](operations/configuration.kr.md) · [실패 후 복구](operations/commands.kr.md#실패-시-남는-변경)

목표 주소는 `https://multiminesweeper.cloud.run`입니다. Cloud Run에는 서비스 ID `multiminesweeper`로 배포하고, 배포가 정상인지 확인한 뒤 `multiminesweeper.cloud.run`을 연결합니다. 이 주소의 사용 가능 여부는 대상 프로젝트에서 `domain-check`로 확인하세요. [Cloud Run 맞춤 URL](https://docs.cloud.google.com/run/docs/custom-urls)

| 설정 | 기본값 |
| --- | --- |
| `REGION` | `asia-northeast3` (서울) |
| `SERVICE` | `multiminesweeper` |
| `MMS_DOMAIN` | `multiminesweeper.cloud.run` |
| `MMS_FIRESTORE_DATABASE` | `mms-game` (Firestore Native 전용 데이터베이스) |
| 빌드 계정, 실행 계정 | `mms-build`, `mms-run` |

## 1. 대상 확인과 준비

`Services.GetService`에서 `UNAUTHENTICATED` 또는 `ACCESS_TOKEN_TYPE_UNSUPPORTED`가 발생하면 초기 설정이나 IAM 변경 전에 [자격 증명 진단](operations/credentials.kr.md#cloud-run이-자격-증명을-거부할-때)을 확인하세요.

Google Cloud Shell에서 결제가 연결된 프로젝트를 선택하고 **이 저장소의 루트**에서 실행하세요. 기존 `.PROJECT_ID`가 있다면 먼저 내용을 확인하세요. 환경 변수 `PROJECT_ID`가 파일보다 우선합니다. 기본값을 바꾼다면 준비 단계부터 다음 배포까지 같은 값을 사용하세요.

```bash
gcloud config get-value project > .PROJECT_ID
./mms-cloudrun.sh project
./mms-cloudrun.sh billing
./mms-cloudrun.sh files
```

대상 프로젝트와 결제 상태, 소스 업로드 목록을 확인한 뒤 아래 명령을 실행합니다. 소스 빌드 전 [업로드 목록을 Go 빌드 입력과 대조](operations/packaging.kr.md#빠른-점검)하세요. `setup`은 API 활성화, 서비스 계정과 데이터베이스 생성, IAM 변경 및 TTL 설정 권한이 필요합니다. 프로젝트에 리소스가 생성되고 사용료가 발생할 수 있습니다.

```bash
./mms-cloudrun.sh setup
```

- `mms-build`에 `roles/run.builder`를 부여합니다. `mms-run`에는 선택한 데이터베이스에 한해 `roles/datastore.user`를 부여합니다. 실행 계정의 기본 사용자 인증 정보를 사용하므로 서비스 계정 키 파일을 올리지 마세요. 브라우저가 Firestore를 직접 읽고 쓰는 권한은 필요 없습니다. [Firestore 데이터베이스 관리](https://firebase.google.com/docs/firestore/manage-databases) · [Firestore IAM](https://docs.cloud.google.com/firestore/native/docs/security/iam)
- `mms_sessions`, `mms_attempts`, `mms_nonces`, `mms_rooms`, `mms_queue`, `mms_presence`, `mms_chat_blocks`, `mms_reports`, `mms_moderation`의 `expiresAt`에 TTL을 설정합니다. 만료된 문서는 삭제 전에도 앱에서 거부합니다. 계정과 전적은 별도 컬렉션에 보관합니다. [Firestore TTL](https://firebase.google.com/docs/firestore/ttl)
- 배포자에게는 Cloud Run 소스 배포 권한, Service Usage Consumer 역할, 두 서비스 계정을 사용할 권한이 필요합니다. 공개 서비스를 만들기 위해 호출자 IAM 검사를 해제할 권한과 이를 허용하는 조직 정책도 필요합니다. [소스 배포 권한](https://docs.cloud.google.com/run/docs/deploying-source-code) · [공개 접속](https://docs.cloud.google.com/run/docs/authenticating/public)

## 2. 로그인과 가입 정책 선택

신규 가입에는 **Google 웹 클라이언트 ID가 필요합니다**. 로그인할 때 새 계정이 자동으로 생성되지 않습니다. 기본 정책인 `open`에서는 로그인 창 하단의 **회원가입**을 누르고 Google 계정을 인증하면 무작위 닉네임으로 가입됩니다. `invite`는 Google 인증 후 초대 코드도 요청합니다. `closed`는 **회원가입** 버튼을 숨기고 신규 가입을 막습니다. 기존 회원은 계속 로그인할 수 있습니다. 클라이언트 ID가 없으면 게스트 플레이와 기존 비밀번호 로그인만 사용할 수 있습니다.

배포 스크립트는 로컬 `.env`를 읽지 않으므로 배포할 셸에서 값을 설정하세요.

| 목적 | 배포 전에 실행할 명령 |
| --- | --- |
| Google 인증으로 회원가입 허용 | `export MMS_SIGNUP_MODE=open` |
| 신규 가입 중단 | `export MMS_SIGNUP_MODE=closed` |
| 초대 가입 | `./mms-cloudrun.sh invite` 실행 후 출력된 `export` 명령 실행 |

`invite`에 대소문자를 구분하는 영문과 숫자 8자리를 입력합니다. 입력값은 화면에 표시되지 않습니다. 명령은 Secret Manager의 `mms-invite`에 새 버전을 추가하고 실행 계정에 해당 시크릿의 읽기 권한을 부여합니다. 배포에는 `MMS_SIGNUP_MODE=invite`와 `MMS_INVITE_SECRET=mms-invite:버전번호`가 사용됩니다. 코드 교체 때도 새 버전을 선택하고 `deploy`를 실행하세요. [Cloud Run 시크릿 설정](https://docs.cloud.google.com/run/docs/configuring/services/secrets)

### Google 로그인

1. Google Auth Platform에서 동의 화면을 구성하고 **웹 애플리케이션** OAuth 클라이언트를 만드세요. 앱이 테스트 상태라면 사용할 Google 계정을 테스트 사용자에 추가하세요. [Google 웹 클라이언트 설정](https://developers.google.com/identity/gsi/web/guides/get-google-api-clientid)
2. 승인된 JavaScript 원본에 `https://multiminesweeper.cloud.run`을 등록하세요. 기본 주소에서도 시험하려면 `./mms-cloudrun.sh url`이 출력한 HTTPS 원본을 추가합니다. 로컬에서는 `http://localhost:8080`을 사용합니다. 경로나 쿼리는 붙이지 않습니다.
3. `YOUR_WEB_CLIENT_ID`를 발급받은 웹 클라이언트 ID로 바꾸고 일반 `deploy`를 실행합니다. 클라이언트 보안 비밀은 필요 없습니다.

```bash
export MMS_GOOGLE_CLIENT_ID='YOUR_WEB_CLIENT_ID'
```

서버가 ID 토큰 서명, 발급자, 대상 클라이언트, 시간, 이메일 확인 여부 및 일회용 nonce를 검사합니다. 가입과 연결에는 Gmail 또는 Google이 관리하는 Workspace 계정이 필요합니다. Google 계정 식별자(`sub`)로 연결된 회원을 찾으며 이메일 주소로 기존 계정을 자동 연결하지 않습니다. [Google ID 토큰 검증](https://developers.google.com/identity/gsi/web/guides/verify-google-id-token)

- 가입, 연결, 로그인, 비밀번호 설정과 복구, 탈퇴 시 인증 요청은 용도와 브라우저 세션에 묶이고 10분 뒤 만료됩니다. 같은 인증 결과를 두 번 사용할 수 없습니다. `mms_google`은 Google 계정 ID와 이메일의 해시로 중복 연결을 막습니다.
- Google로만 계속 로그인하거나 **계정 관리 → 아이디·비밀번호 설정**에서 같은 Google 계정을 다시 인증해 [로그인 수단을 추가](guide.kr.md#로그인-수단-추가와-관리)할 수 있습니다. 로그인 아이디가 공개 닉네임으로 쓰입니다. 고유 **계정 ID**는 그대로이므로 `MMS_ADMIN_ID`를 바꿀 필요가 없습니다. 다른 기기에서는 로그아웃됩니다.
- 기존 아이디에 Google을 연결하려면 아이디와 비밀번호로 먼저 로그인한 뒤 **계정 관리 → Google 계정 추가**를 선택하세요. 추가할 Google 계정을 인증하고 현재 게임 비밀번호를 입력하세요. 신규 가입이 닫혀 있어도 연결할 수 있습니다.
- Google 계정을 교체하려면 비밀번호가 없는 경우 먼저 설정한 뒤 **계정 관리 → 계정 교체**를 선택하세요. 최초 연결과 교체 후 다른 기기에서는 로그아웃됩니다. 기존 비밀번호를 잊었다면 **로그인 → 비밀번호 찾기**에서 연결된 Google 계정을 다시 인증하세요. 새 비밀번호를 설정하면 모든 세션이 종료됩니다.
- [Google 로그인 버튼](screenshots/google-login.png)은 같은 출처의 `/google.html` 프레임에서만 불러옵니다. 앞단에서 보안 헤더를 추가할 경우 이 문서의 Google 스크립트, 버튼 프레임, 인라인 스타일과 `data:` 로고 표시를 가로막지 않는지 확인하세요. 다른 페이지의 정책은 유지합니다. 흰 사각형만 보이면 브라우저 콘솔에서 스타일 차단 오류를 확인하고, 인증 창에서 오류가 발생하면 OAuth 클라이언트 ID와 허용된 원본을 확인하세요. [Google 버튼 설정](https://developers.google.com/identity/gsi/web/guides/get-google-api-clientid)
- Google 인증을 끄기 전에 Google 전용 회원이 아이디와 비밀번호를 설정할 시간을 주세요. 그래야 계속 로그인할 수 있습니다. 이후 `export MMS_GOOGLE_CLIENT_ID=''`를 실행하고 다시 배포하면 신규 가입, Google 로그인·연결, 비밀번호 설정과 복구가 비활성화됩니다.

### 관리자 지정(선택)

관리자는 한 명만 지정할 수 있습니다. 로그인한 뒤 **로비 상단 닉네임 → 계정 관리 → 계정 ID**에서 변경되지 않는 게임 계정 ID를 그대로 복사하세요. ID는 `[A-Za-z0-9_-]`로 구성된 16–128자이며 대소문자를 구분합니다. 닉네임과 Google ID는 사용할 수 없습니다.

일반 `deploy`를 실행하기 전에 `export MMS_ADMIN_ID='복사한-게임-계정-ID'`로 설정하세요. 변수를 생략하면 Cloud Run의 기존 설정을 유지합니다. 권한을 해제하려면 `export MMS_ADMIN_ID=''`로 빈 값을 지정하고 다시 배포하세요. `deploy --source-only`는 항상 기존 설정을 유지합니다.

관리자는 모든 꾸미기 아이템을 착용할 수 있으며, 착용만으로 관련 업적이 달성되지는 않습니다. [고양이 꾸미기 → 선물](cosmetics.kr.md#관리자-권한과-선물)에서 관리자 배지를 제외한 모든 아이템과 코인을 선물할 수 있습니다. **메시지함 → 메시지 보내기**에서 개인 메시지와 [공지](guide.kr.md#메시지함)를 보냅니다. 선물과 개인 메시지는 닉네임이나 대소문자를 구분하는 계정 ID로 수신자를 지정하세요. 기본 공지는 발송 당시 가입한 모든 회원에게, 실시간 공지는 당시 접속 중인 회원에게 보냅니다. 브라우저의 시간대를 기준으로 전달 마감 시각을 지정하면 그 전에 접속하는 회원도 실시간 공지를 받습니다. 발송 후 가입한 회원도 포함됩니다. 두 종류 모두 게스트를 포함할 수 있습니다. 관리자 권한을 해제해도 이미 보낸 항목은 유지됩니다.

## 3. 소스 배포와 확인

```bash
./mms-cloudrun.sh deploy
./mms-cloudrun.sh status
./mms-cloudrun.sh url
./mms-cloudrun.sh check
```

`deploy`는 현재 체크아웃을 Cloud Build에서 [Dockerfile](../Dockerfile)로 빌드합니다. 로컬 DB, `.env`, `.PROJECT_ID`와 테스트 파일은 업로드에서 제외합니다. 기존 로컬 게임이나 계정이 자동으로 Firestore에 복사되지는 않습니다.

로비와 Google 로그인 페이지는 HTML을 새로 받아옵니다. 시작 스크립트는 웹 파일 묶음 전체의 버전을 사용합니다. 가져오는 모듈과 스타일, 글꼴, 로비 이미지는 각 파일의 내용과 참조하는 로컬 파일을 반영한 버전을 사용합니다. 스크립트 하나를 수정해도 관련 없는 파일은 브라우저가 이전 릴리스에서 캐시한 것을 재사용합니다.

열어 둔 탭은 세션과 접속자 수를 확인할 때 새 버전도 확인합니다. 대전과 열린 창은 그대로 유지되며, 로비의 **새 버전이 있어요. 눌러서 새로고침** 버튼으로 업데이트를 적용할 수 있습니다. 이 기능을 도입하기 전에 열어 둔 탭은 한 번 새로고침하세요.

전체 배포는 `--cpu-throttling`으로 요청 기반 과금을 지정합니다. 소스 또는 이미지만 교체하면 기존 과금 방식을 유지합니다. 서비스에는 CPU 1개와 메모리 512 MiB, 인스턴스 0–3개, 인스턴스당 동시 요청 80개를 설정합니다. `/healthz`에서 Firestore 읽기 권한까지 확인해야 새 인스턴스가 시작됩니다. `check`는 기본 `.run.app` 주소에서 로비, 상태 점검, 세션 조회가 HTTP 200을 반환하고 로그인하지 않은 전적 조회가 401을 반환하는지 검사합니다.

### 접속자 수와 전적

[저장 구조와 보존 기간](architecture/storage.kr.md)에서 전체 컬렉션, 계정 문서에 보이는 정보, 개별 항목의 만료와 DB 정리 시점의 차이를 확인할 수 있습니다.

로비에는 최근 90초 안에 화면을 본 브라우저 수를 표시합니다. 화면이 보이는 탭은 약 30초 간격으로 인원수를 갱신합니다. 처음 들어오거나 화면으로 돌아올 때를 포함해 `POST /api/notifications`에 `X-MMS-Presence: 1`을 넣어 함께 요청할 수 있습니다. 알림과 함께 인원수를 받지 못하거나 응답이 늦으면 `POST /api/presence`로 [인원수를 따로 조회](api/http.kr.md#post-apipresence)합니다. 이 경로만 세면 일부 방문이 빠집니다. 같은 호스트의 여러 탭은 임시 쿠키를 공유합니다. 다른 기기나 브라우저 프로필은 별도로 집계됩니다.

인스턴스마다 요청이 있을 때 10초 간격으로 [접속 시각을 합칩니다](architecture/presence.kr.md#병합-절차). `mms_presence/online`을 읽고 만료된 항목을 제외하며, 변경이 없으면 쓰지 않습니다. 병합 도중 요청이 취소되면 다음 방문에서 바로 다시 시도할 수 있습니다. 한 문서에 임시 키의 해시와 시각을 최대 10,000개까지 보관하므로 실시간 이용자 분석에는 별도의 지표를 사용하세요.

기존 프로젝트에서 이번 변경으로 추가된 TTL 정책만 적용하려면 대상 프로젝트와 데이터베이스를 확인한 뒤 다음 명령을 실행할 수 있습니다. 앱은 TTL 삭제를 기다리지 않고 다음 병합에서 만료된 항목을 제외합니다. 그 전 캐시 응답에는 남아 있을 수 있습니다. [서버 두 대의 예제](architecture/presence.kr.md#서버-두-대와-브라우저-두-개)를 참고하세요. [Firestore TTL 설정](https://firebase.google.com/docs/firestore/ttl)

```bash
gcloud firestore fields ttls update expiresAt \
  --project="${PROJECT_ID:-$(cat .PROJECT_ID)}" \
  --database="${MMS_FIRESTORE_DATABASE:-mms-game}" \
  --collection-group=mms_presence --enable-ttl --async
```

`mms_stats`는 회원의 점수 요약, 최근 10경기, 공개 대전 연승, 코인 잔액, [보유 아이템과 저장 코디](cosmetics.kr.md)를 보관합니다. AI 대전의 누적 통계와 최근 10경기는 같은 문서의 `ai` 필드에 별도로 저장합니다. 해당 컬렉션에 문서 삭제용 TTL을 설정하지 마세요. 기존 점수는 조회 시 보관된 경기만 합산하고 다음 사람 간 대전 결과와 함께 저장하므로 별도 일괄 작업이 필요 없습니다.

### 메시지함과 공지

점검 안내의 수신 대상과 마감 시각을 정할 때는 [점검 공지 예제와 검증 절차](architecture/notifications.kr.md#점검-공지-예제)를 참고하세요.

`mms_inbox`, `mms_announcements`, `mms_announcement_removals`에는 TTL을 설정하지 마세요. 회원별 메시지함에는 메시지 본문, 아이템 키 또는 코인 수량, 발송 시각, 알림 표시 및 읽음 상태를 최근 100개까지 저장합니다. 탈퇴 시 메시지함을 삭제합니다. 코인 선물 재시도 시 중복 지급을 막기 위해 `mms_attempts`에 발송 확인 기록을 24시간 보관합니다.

실시간 공지를 보낼 때 `POST /api/auth/announcement` 요청에 `deliveryUntil`을 추가할 수 있습니다. `live: true`일 때만 사용할 수 있으며 미래 시각을 유닉스 시간(밀리초)으로 지정합니다. 생략하면 발송 당시 접속자에게만 전달합니다. 마감 시각이 되면 공지 전달과 알림 표시가 끝납니다. 이미 전달된 공지는 회원 메시지함에 최근 100개 보관 기준에 따라 남습니다.

`GET /api/announcements/latest`는 회원이 받은 공지 중 마감되지 않은 최신 공지를 반환하며 읽음 상태는 바꾸지 않습니다. 메시지함의 `LobbyPost`에는 마감 시각이 없는 최신 공지를 보관합니다. `TimedLobby`에는 마감 시각이 있는 공지를 최대 100건까지 보관해 최신 공지가 마감되면 아직 유효한 이전 공지를 로비에 다시 표시합니다.

관리자만 `GET /api/announcements`로 보관 중인 공지를 조회하고 `POST /api/announcements/delete`로 삭제할 수 있습니다. 삭제할 항목의 `announcementKey` 문자열을 `{"key":"<announcementKey>"}` 형식으로 보내세요. 메시지함의 `id`는 수신자마다 다릅니다.

[공지 서비스](../internal/account/announcements.go)는 `mms_announcements`에 다음 기록을 보관합니다.

- `history`에는 최근 기본 공지 100건을 보관합니다. 가입 시 `latest`의 최신 기본 공지 번호를 기록해 이전 공지를 제외합니다. 새 공지는 회원이 접속 중이거나 다음에 접속할 때 메시지함에 순서대로 반영합니다.
- `live_history`에는 관리자가 조회할 수 있도록 마감된 공지를 포함해 최근 실시간 공지를 최대 100건까지 보관합니다.
- `feed`에는 마감 시각이 없는 실시간 공지와 **활성 게스트 포함**을 선택한 기본 공지를 합쳐 최근 100건을 보관합니다. 마감 시각이 있는 실시간 공지와 삭제 이벤트는 각각 최대 100건까지 별도로 보관합니다. 연결을 시작할 때 기존 공지 중 마감 시각이 아직 남은 공지만 전달합니다. 서버는 마감된 공지를 다음 갱신 때 `feed`에서 삭제합니다. 회원별로 마지막 수신 번호를 기록해 여러 탭이나 인스턴스에서 중복으로 전달되지 않게 합니다.
- `removals`에는 삭제 버전과 최근 삭제한 공지 키를 최대 100개씩 묶어 보관합니다. 서버는 이전 버전에서 생성된 메시지함을 포함해 각 메시지함을 다음에 불러올 때 [삭제 내역을 반영](../internal/account/announcement_removal.go)합니다. 메시지함의 삭제 버전이 현재 묶음보다 오래됐다면 보관 중인 공지 키를 `mms_announcement_removals`의 영구 삭제 기록과 대조합니다. 이 기록에는 공지별로 삭제 여부만 남기며 본문은 저장하지 않습니다.
- `cursor_key`는 [알림 조회](api/notifications.kr.md)에 쓰는 서버 전용 임의 키입니다. 처음 필요할 때 데이터베이스마다 한 번 생성합니다. 로그와 지원용 내보내기에 포함하지 말고 백업에 대한 접근을 보호하세요. 기존 데이터베이스 권한으로 동작합니다.

아직 표시하지 못한 알림이 100개라면 해당 회원에게 새 선물과 개인 메시지를 보낼 수 없습니다. 기본 공지는 `history`에 남아 있는 동안 메시지함에 자리가 생기면 반영합니다. 화면에서 조회가 이어지는 동안 피드에 남아 있는 전달 대상 실시간 공지를 재시도합니다. 구버전에서는 스트림별로 실시간 공지 최대 200건을 임시 보관합니다. 마감 시각이 아직 남은 공지는 재접속 시 `feed`에서 다시 가져올 수 있습니다.

화면에 보이는 탭은 `POST /api/notifications`를 주기적으로 호출합니다. 회원에게는 서버가 최신 건수와 삭제 버전을 함께 보내므로 마지막 메시지 번호가 그대로여도 삭제 시 메시지함과 로비가 갱신됩니다. 탭 하나가 알림 하나를 최대 30초간 선점하고 화면에 표시한 뒤 서버에 확인을 보냅니다. 확인이 서버에 도착하기 전에 연결이 끊어지면 30초가 지난 후 다시 수신할 수 있습니다.

게스트와 비로그인 방문자는 같은 경로로 공개 피드를 확인합니다. **활성 게스트 포함**을 선택하면 접속 중인 게스트에게 공지가 공개됩니다. 마감 시각을 지정하면 그 전에 접속하거나 새로고침한 게스트에게도 공개됩니다. 삭제 또는 재접속 시에는 게스트에게 공개한 공지에 한해 삭제된 공지 키를 보냅니다. 게스트에게는 별도 메시지함이나 읽음 기록이 없습니다. 브라우저는 마감 시각이 있는 공지의 마지막 알림 번호를 저장해 중복 알림을 방지합니다.

## 4. multiminesweeper.cloud.run 연결

```bash
./mms-cloudrun.sh domain-check
./mms-cloudrun.sh domain
./mms-cloudrun.sh domains
./mms-cloudrun.sh check-domain
```

`domain-check`는 `--dry-run`으로 확인합니다. `domain`은 사전 검사를 다시 통과하면 실제 연결을 요청합니다. 연결이 준비된 뒤 `check-domain`은 대상 서비스가 맞는지 검사하고 공개 주소에서 HTTP 점검을 반복합니다. [도메인 연결 명령](https://docs.cloud.google.com/sdk/gcloud/reference/beta/run/domain-mappings/create)

주소가 다르면 브라우저 쿠키도 분리됩니다. 2–4개의 브라우저 프로필에서 같은 `multiminesweeper.cloud.run` 주소를 열고 회원 로그인, 방 초대, 전원 준비 후 시작, 새로고침 후 복귀, 전적 갱신을 확인하세요. Google 인증이 허용된 두 브라우저에서 같은 계정으로 로그인한 뒤 언어와 고양이 모습이 다른 기기에서도 새로고침 후 반영되는지 확인하세요.

브라우저 프로필을 나눠 [로비의 세 가지 메뉴](guide.kr.md#대전-찾기)를 확인하세요.

- **공개 대전 → 상대 찾기**에서 두 게스트가 각각 일반과 하드코어를 선택합니다. Firestore의 `mms_queue`는 모드·인원·보드 조합별로 대기열을 분리합니다. 서로 다른 방에서 대기하는지 확인한 뒤 한쪽에서 **열린 방 바로 입장**을 눌러 상대의 방으로 옮겨지는지 확인하세요.
- 게스트로 **비공개 대전** 초대 링크를 여세요. 로그인해야 들어갈 수 있는지, 공개 대전에서 이 방이 검색되지 않는지 확인하세요. [100×100 보드](screenshots/large-board.jpg)에서 지도로 모서리에 이동해 깃발을 꽂고 새로고침한 뒤 본인에게만 표시가 남아 있는지 확인하세요.
- 게스트가 **혼자 연습**에서 상대를 기다리지 않고 바로 시작할 수 있는지 확인하세요.

### 채팅 신고 관리

`MMS_ADMIN_ID`로 지정한 관리자는 **계정 관리 → 채팅 신고 관리**에서 [신고를 검토](guide.kr.md#관리자-신고-검토)합니다. 방 채팅, 신고 기록과 이용 제한 안내는 각각 보관 기간이 다릅니다.

| 컬렉션 | 저장 내용과 보관 기간 |
| --- | --- |
| `mms_rooms` | 방마다 채팅을 최대 30건 보관합니다. 방이 계속 열려 있어도 메시지별로 `sentAt`부터 48시간이 지나면 만료됩니다. 방 자체는 마지막 활동 후 24시간이 지나면 만료됩니다. |
| `mms_reports` | 신고는 접수 후 최대 30일간 보관합니다. 신고자가 볼 수 있던 신고 대상의 메시지만 첨부합니다. 조치 없이 종결하면 첨부한 채팅을 모두 지웁니다. 제재가 있으면 채팅 중 신고된 메시지 한 건만 남기며 제재 종료와 신고 만료 중 이른 시각에 만료됩니다. |
| `mms_moderation` | 신고 목록, 계정·게스트 세션 참조, 별도의 [이용 제한 안내](guide.kr.md#이용-제한을-받은-경우)를 저장합니다. 신고된 메시지 원문, 관리자 조치 사유와 기간은 해당 조치가 유지되는 동안 보관합니다. 영구 정지에는 만료 시각이 없습니다. |
| `mms_chat_blocks` | 회원의 차단 목록은 계속 유지됩니다. 게스트 목록은 해당 세션과 함께 만료됩니다. |

접속자가 있는 방에서는 타이머가 각 메시지의 만료 시각에 맞춰 삭제합니다. 그 외에는 조회 시 만료된 메시지를 제외하고 다음 방 갱신 때 삭제합니다. Firestore TTL에 따른 문서 삭제는 만료 시각보다 늦을 수 있습니다.

서버는 신고 보관 기간과 별개로 계정이나 게스트 세션에서 이용 제한을 확인합니다. 신고를 삭제해도 적용 중인 조치와 안내는 유지됩니다. 신고가 만료된 뒤에도 관리자는 [채팅 금지나 계정 정지를 해제](guide.kr.md#제재-해제)할 수 있습니다. 같은 신고로 적용한 마지막 조치를 해제하면 대상자 안내를 삭제하고 처리된 신고에서도 메시지 원문과 관리자 조치 사유를 지웁니다. 해제 시각은 신고의 원래 만료 시각까지 기록됩니다.

회원이 자동 닉네임을 로그인 아이디로 바꾸면 `mms_moderation/member-<계정 ID>`에 새 `mms_names` 문서의 키를 저장합니다. 이전 닉네임으로 접수된 신고도 같은 계정에 적용하기 위해서입니다. 회원이 탈퇴하면 이 참조도 삭제합니다.

새 제재는 고유 ID와 함께 대상의 닉네임을 기록합니다. 이전 버전의 제재에 닉네임이 없고 신고와 계정 참조도 남아 있지 않으면, **제재 중** 탭을 처음 열 때 서버가 `mms_names` 컬렉션을 한 번 읽어 ID로 계정 참조를 복구할 수 있습니다. 브라우저에 보내는 목록에는 인증 정보나 채팅 내용이 포함되지 않습니다.

이용 제한 안내에는 기존 `expiresAt` TTL 정책을 사용합니다. 소스만 배포하면 TTL 설정은 그대로 유지됩니다. 채팅 신고 기능 도입 전에 만든 데이터베이스에 아래 정책이 없다면 프로젝트와 데이터베이스를 확인한 뒤 한 번 설정하세요.

```bash
for group in mms_chat_blocks mms_reports mms_moderation; do
  gcloud firestore fields ttls update expiresAt \
    --project="${PROJECT_ID:-$(cat .PROJECT_ID)}" \
    --database="${MMS_FIRESTORE_DATABASE:-mms-game}" \
    --collection-group="$group" --enable-ttl --async
done
```

## 업데이트와 운영

업데이트 전에 [현재 트래픽을 받는 리비전과 다이제스트](operations/rollout.kr.md)를 기록하세요. 이 가이드에는 릴리스 실패 시 대응과 트래픽 변경 후 검증 방법도 있습니다.

데이터를 이전하기 전에 [Firestore 복구 수단](operations/recovery.kr.md#firestore-복구-수단-조회)을 조회하세요. `setup`은 예약 백업이나 시점 복구를 설정하지 않습니다.

| 작업 | 명령 |
| --- | --- |
| 현재 소스만 배포하고 기존 설정 유지 | `./mms-cloudrun.sh deploy --source-only` |
| 최신 코드를 받아 Cloud Build로 빌드하고 결과 이미지 배포 | `./mms-cloudrun.sh update-deploy` |
| 최신 코드를 받아 로컬에서 빌드하고 Artifact Registry에 푸시 후 배포 | `./mms-cloudrun.sh update-deploy-local` |
| 최신 코드를 받고 빌드 없이 Artifact Registry의 최신 이미지 배포 | `./mms-cloudrun.sh update-image` |
| 최근 리비전과 트래픽 확인 | `./mms-cloudrun.sh status` |
| 최근 로그 100개 확인 | `./mms-cloudrun.sh logs 100` |
| 빌드와 데이터베이스 역할 다시 부여 | `./mms-cloudrun.sh fix-iam` |

세 가지 업데이트 배포 명령은 이미 배포한 서비스에 사용하며 Git, Google Cloud CLI, `jq`가 필요합니다. 추적 중인 파일에 변경이 없으면 `git pull --ff-only`로 갱신한 뒤 새 스크립트를 실행합니다. 기존 서비스 설정은 유지합니다.

- **`update-image`**는 빌드를 건너뛰고 `$REGION-docker.pkg.dev/$PROJECT_ID/cloud-run-source-deploy/$SERVICE`에서 생성 시각이 가장 최근인 [이미지 버전](https://docs.cloud.google.com/sdk/gcloud/reference/artifacts/versions/list)을 배포합니다. 방금 받은 커밋이 이미지에는 아직 반영되지 않았을 수 있습니다. 다른 곳에서 빌드를 마친 이미지가 레지스트리에 있을 때 사용하세요.
- **`update-deploy`**는 갱신 전후의 Git 커밋이 같으면 빌드 전에 경고합니다. 기존 빌드 계정과 Dockerfile로 [Cloud Build](../mms-cloudbuild.yaml)를 실행한 뒤 해당 빌드가 반환한 이미지 다이제스트를 배포합니다. 소스 업로드용 리전 버킷이 생성될 수 있으며 빌드 로그는 Cloud Logging에 저장됩니다.
- **`update-deploy-local`**도 Git 커밋이 같으면 경고합니다. 로컬 Docker Buildx로 빌드해 해당 서비스의 `:latest` 태그로 푸시하고, [Buildx가 반환한 다이제스트](https://docs.docker.com/reference/cli/docker/buildx/build/#metadata-file)로 로컬에서 `gcloud run deploy`를 실행합니다. 빌드나 푸시가 실패하면 배포를 중단합니다.

세 명령 모두 배포 직전에 대상 이미지와 현재 트래픽을 받는 [각 리비전](https://docs.cloud.google.com/run/docs/reference/rest/v1/namespaces.revisions)의 SHA-256 다이제스트를 비교합니다. 하나라도 같으면 **경고를 출력하고 배포를 계속합니다**. 대상 이미지나 현재 리비전을 확인할 수 없으면 배포 전에 중단합니다. 특정 리비전에 트래픽을 고정했다면 배포 후 `status`로 트래픽을 확인하세요.

가입 방식, Google 클라이언트 ID, 보드와 점수 설정을 바꾸려면 셸에서 해당 변수를 지정하고 일반 `deploy`를 실행하세요. 생략한 선택 설정은 기존 서비스 값을 유지합니다. `REGION`, `SERVICE`, `MMS_FIRESTORE_DATABASE`를 별도로 지정한 경우 셸을 다시 연 뒤에도 값을 확인하세요.

### 로컬 터미널에서 빌드하고 배포하기

로컬 Docker 엔진을 실행하고 `linux/amd64` 빌드를 지원하는 Buildx 빌더를 사용하세요. 계정에 Cloud Run 배포 권한과 기존 저장소의 [Artifact Registry Writer](https://cloud.google.com/artifact-registry/docs/docker/pushing-and-pulling) 권한이 필요합니다. [Docker 인증](https://cloud.google.com/artifact-registry/docs/docker/authentication)은 레지스트리 호스트별로 한 번 설정하세요. 기본 리전에서는 저장소 루트에서 다음 명령을 실행합니다.

```bash
gcloud auth login
gcloud auth configure-docker asia-northeast3-docker.pkg.dev
./mms-cloudrun.sh project
./mms-cloudrun.sh update-deploy-local
```

Docker 인증을 설정한 사용자로 스크립트를 실행하세요. Linux에서 [`sudo docker`는 기본적으로 root의 인증 설정을 읽기 때문에](https://docs.cloud.google.com/artifact-registry/docs/docker/authentication#method-gcloud) `failed to fetch anonymous token: 403 Forbidden` 오류가 발생할 수 있습니다. 기본 로컬 소켓의 소유 그룹이 `docker`이고 접근 권한이 부족하면 스크립트가 sudo 암호를 요청할 수 있습니다. 이때 현재 사용자로 Docker를 실행하면서 이번 작업에만 `docker` 그룹 권한을 적용합니다. 계정의 그룹 소속과 Docker 설정은 변경하지 않습니다.

빌드 전에 Buildx로 서비스의 `:latest` 이미지에 접근할 수 있는지 확인합니다. 최초 푸시라 태그가 아직 없으면 계속 진행합니다. 인증에 실패하면 자격 증명을 바꾸기 전에 [실제 CLI 계정과 레지스트리 인증 도우미](operations/credentials.kr.md)를 확인하세요. 다시 로그인해도 우선 적용 설정이 남을 수 있습니다. 조회에 성공해도 푸시가 거부된다면 해당 계정의 저장소 쓰기 권한을 확인하세요.

`project`와 `update-deploy-local`은 `PROJECT_ID` 환경 변수, `.PROJECT_ID`, `.image` 순서로 프로젝트를 확인합니다. `.image`를 사용한다면 `asia-northeast3-docker.pkg.dev/YOUR_PROJECT_ID/cloud-run-source-deploy/multiminesweeper:latest`처럼 리전과 서비스가 일치하는 주소를 한 줄로 입력하세요. 이 파일들과 `.env`는 [Docker 빌드 대상](../.dockerignore)에서 제외됩니다.

### 런타임과 비용

Cloud Run의 WebSocket 요청 제한 시간을 60분으로 두고 컨테이너까지의 HTTP/2를 끕니다. 브라우저는 연결이 끊기면 자동으로 재접속합니다. 각 인스턴스는 Firestore 트랜잭션과 변경 구독으로 같은 방을 공유합니다. 로비에서는 WebSocket을 열지 않습니다. [Cloud Run WebSocket 운영](https://docs.cloud.google.com/run/docs/triggering/websockets)

브라우저는 사용 중에 4초마다, 2분간 입력이 없으면 15초마다 알림을 확인합니다. 한 건을 확인하면 응답이 끝납니다. 화면이 숨겨지면 조회를 멈춥니다. Cloud Run에서 구버전의 세 `/events` 구독은 서버가 시작 30초 뒤에 종료합니다. 기존 탭은 로비에서 새로고침합니다. [요청 시간과 비용 진단](operations/costs.kr.md)에서 배포 후 확인 항목을 볼 수 있습니다.

게임방에서 연결을 유지하면 Cloud Run 사용료와 상태 동기화에 따른 Firestore 읽기·쓰기 비용이 발생할 수 있습니다. 인스턴스 수가 0이어도 이미지, 빌드, 데이터 보관 등에 비용이 들 수 있습니다. 실제 이용량에 맞춰 예산 알림과 로그를 확인하세요.
