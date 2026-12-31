# 개발과 아키텍처

[README](../README.kr.md) · [전체 문서](README.kr.md) · [English](development.md) · **한국어**

[코드 구성](#코드-구성) · [API 명세](api/README.kr.md) · [WebSocket 메시지](#websocket-메시지) · [로컬 설정](#로컬-설정) · [테스트](#개발과-검증) · [Cloud Run](cloud-run.kr.md)

Go 서버가 지뢰 배치, 점수와 승패를 판정하고 WebSocket으로 각 플레이어에게 보이는 정보만 전송합니다. 기본 설정에서는 계정과 방 상태를 로컬 bbolt 파일에 저장합니다. Cloud Run에서는 여러 인스턴스가 Firestore 트랜잭션과 변경 구독을 통해 상태를 공유합니다.

[바로 실행하기](../README.kr.md#바로-실행하기)를 따라 서버를 시작하세요. 웹 클라이언트가 Go 바이너리에 포함되므로 HTML, JavaScript, CSS나 이미지를 수정하면 `go run ./cmd/server`를 다시 실행하거나 컨테이너를 다시 빌드하세요. [웹 자산 처리 코드](../web/assets.go)는 파일 내용에 따라 묶음의 URL을 바꿔 브라우저가 변경된 파일을 함께 불러오게 합니다. 변경이 보이지 않으면 [실행 중인 클라이언트와 소스를 대조](architecture/assets.kr.md#로컬-대조)하세요.

Docker Compose의 기본 주소는 `127.0.0.1:8080`이고 데이터는 `mms-data` 볼륨에 저장됩니다. `docker compose down`으로 종료해도 볼륨은 유지됩니다. 한 컴퓨터에서 여러 명으로 테스트하려면 참가자마다 쿠키가 분리된 브라우저 프로필을 사용하세요.

## 코드 구성

[아키텍처 안내](architecture/README.kr.md)는 서버 시작부터 플레이와 로비 갱신까지 요청을 추적합니다. [저장소 문서](architecture/storage.kr.md)에서 로컬 파일 및 Firestore의 형식, 컬렉션, 만료와 기존 데이터 처리를 설명합니다.

- [`cmd/server`](../cmd/server)에서 환경 변수를 검사하고 서버 시작과 종료를 처리합니다.
- [`internal/account`](../internal/account)와 [`internal/storage`](../internal/storage)에서 계정, 전적, 세션, 트랜잭션과 변경 구독을 처리합니다.
- [`internal/game`](../internal/game)이 방, 매칭, 보드, 점수와 각 사용자에게 전송할 상태를 관리합니다.
- [`internal/transport`](../internal/transport)가 HTTP와 WebSocket 요청을 처리합니다. `GET /livez`는 프로세스, `GET /healthz`는 저장소 연결까지 확인합니다.
- [`web`](../web)은 별도 프런트엔드 빌드가 필요 없는 HTML, CSS, JavaScript와 이미지입니다. [Galmuri11 일반체와 굵은체](https://github.com/quiple/galmuri)는 [SIL Open Font License](../web/assets/LICENSE.txt)를 따릅니다.

### 브라우저 오디오

[`web/sound.js`](../web/sound.js)는 [사운드 설정](guide.kr.md#사운드-설정)과 재생을 관리합니다. 세부 설정은 `localStorage`의 `mms:audio`에 저장하고 전체 음소거는 기존 `mms:muted` 키를 그대로 사용합니다. 사용자가 처음 조작하면 소리를 재생할 수 있습니다. 문서가 숨겨지면 오디오 컨텍스트를 일시 정지합니다.

[`web/effects.js`](../web/effects.js)는 칸을 열거나 깃발을 꽂는 등의 동작에 맞춰 짧은 효과음을 재생합니다. [`web/music.js`](../web/music.js)는 게임용으로 작곡한 두 곡을 처음 재생할 때 각각 `OfflineAudioContext`로 반복 재생용 버퍼를 만듭니다. 두 모듈 모두 Web Audio API의 오실레이터로 브라우저에서 소리를 합성합니다. 외부 녹음이나 샘플 파일은 필요하지 않습니다. 개별 효과음, 곡 전환과 실패 상황은 [오디오 재생 경로와 문제 확인](architecture/audio.kr.md)을 참고하세요.

## WebSocket 메시지

클라이언트를 연동할 때는 [HTTP 세션 예제](api/http.kr.md#첫-요청)부터 시작하세요. 이후 [클라이언트와 서버 메시지](api/websocket.kr.md), [사용자별 상태](api/state.kr.md), [알림 확인](api/notifications.kr.md)을 확인합니다. [API 목록](api/README.kr.md#http-목록)에서 모든 HTTP 동작과 필요한 권한을 찾을 수 있습니다.

브라우저는 게스트 또는 회원 세션 쿠키로 `/ws`에 연결합니다. 두 세션 모두 공개 대전과 혼자 연습(`practice`)을 이용할 수 있습니다. **공개 대전 → 상대 찾기**는 기존 `quick` 모드를 사용합니다. 아래 요청은 초대형 보드에서 일반 4인전 상대를 찾습니다.

```json
{"type":"join","mode":"quick","gameMode":"normal","capacity":4,"level":"mega"}
```

**열린 방 바로 입장**은 로비에서 `{"type":"join","mode":"any"}`를, 공개 대기방에서 `{"type":"any"}`를 전송합니다. 두 요청 모두 별도 설정 없이 모든 공개 대기열을 검색합니다. 이동에 성공하면 서버가 새 방의 `welcome`과 `state`를 보냅니다. 빈자리가 없는 경우 `error` 응답의 `reason`은 `no_open_room`입니다. 최초 검색은 `code`가 `room`이고 검색 연결이 종료됩니다. 대기 중 재검색은 `code`가 `rule`이고 기존 연결을 유지합니다.

**비공개 대전**은 방 만들기(`create`), 코드나 초대 링크로 입장(`join`), 재접속(`resume`) 모두 회원 세션이 필요합니다. 게스트의 방 만들기와 코드 입장 요청은 서버가 방 코드를 조회하기 전에 거절합니다.

웹 클라이언트는 세션 조회 응답의 `X-MMS-Session` 값을 계정 요청 헤더와 WebSocket 입장 메시지의 `sessionMarker`에 담아 보냅니다. 서버는 이 값으로 다른 탭에서 계정이 바뀌기 전에 작성한 요청을 구분해 거절합니다. 인증에는 여전히 세션 쿠키가 필요합니다. 채팅과 방 설정, 준비 요청에는 최신 `roomId`, `phase`, `round`를 함께 보냅니다. `returnedBy`가 있으면 채팅에 `roster`를 포함해 이전 참가자에게 보낸 메시지가 새 상대에게 전달되지 않게 합니다.

대기 중 `ready` 요청에는 현재 `settingsVersion`을 포함합니다. `hostId`인 플레이어는 `settings` 요청에 같은 버전과 `roster`, 새 `settings` 객체(`gameMode`, `capacity`, `level`)를 보냅니다. 서버는 카운트다운 동안 `phase`를 `waiting`으로 유지하고 `countdownMsLeft`로 남은 시간을 알립니다. 대전이 끝나면 `returnWaiting`에 결과 화면의 `roomId`, `phase`, `round`를 함께 전송합니다.

[AI와 시작](guide.kr.md#ai와-시작)을 선택하면 각 참가자는 `startAI` 요청에 최신 `roomId`, `phase`, `round`, `roster`와 빈자리 수(`botCount`), 합의한 난이도(`botLevel`)를 보냅니다. `botLevel`은 자동 선택(1–5단계)이면 `0`, 직접 선택하면 `1`부터 `10`까지의 정수입니다.

세션 응답의 `botLevels`에는 1단계부터 순서대로 기본 행동 간격(`paceMs`, 밀리초), 실수 확률(`mistake`, 백분율), 1위 보상(`firstCoins`), 4인전 2위 보상(`secondCoins`)이 들어 있습니다. 상점의 [대전 코인](guide.kr.md#대전-코인) 안내와 서버의 대전 정산은 같은 단계별 보상표를 사용합니다.

초대 링크에는 `?room=`과 방 코드만 들어갑니다. 기존 플레이어의 자리로 돌아가려면 본인의 세션이 필요합니다. 브라우저는 모든 크기의 판에 `boardDeltas: true`를 요청합니다. 서버는 처음 연결하거나 새 판을 시작할 때 전체 공개 상태를 보내고, 경기 중에는 `delta: true`로 바뀐 칸과 표시만 보냅니다. 첫 결과판에는 모든 지뢰가 포함됩니다. `resultDeltas: true`를 요청하면 이후 같은 결과의 갱신은 기존 판을 유지하고 빈 칸 배열을 보낼 수 있습니다. 브라우저는 큰 보드에서 화면 주변의 칸만 렌더링하고, 내게 보이는 정보로 미니맵을 그립니다.

안전한 칸을 열거나 주변 열기에 성공하면 `players[].lastOpen`에 처음 누른 칸의 `index`와 갱신 순번 `seq`가 기록됩니다. `index`는 맨 왼쪽 위를 0으로 두고 행마다 왼쪽에서 오른쪽으로 셉니다. [보드 렌더러](../web/board.js)는 새로 들어온 동작에 대해 플레이어별로 고양이 한 마리를 표시합니다. 지뢰를 밟으면 `lastOpen`은 바뀌지 않습니다. 해당 칸에 `value: -1`과 본인의 `openedBy` ID가 들어 있는 `revealed` 데이터는 지뢰를 밟은 사람에게만 전송됩니다.

## 로컬 설정

[설정 우선순위와 시작 검사](operations/configuration.kr.md)에서 Go, Compose와 Cloud Run의 차이, 임시 DB로 직접 값을 확인하는 예제, [상태 점검](operations/configuration.kr.md#상태-점검)과 [재시작 시 복구](operations/configuration.kr.md#재시작과-복구)를 확인하세요.

기본값으로 실행할 때는 `.env`가 필요 없습니다. [`.env.example`](../.env.example)에는 로컬 주소와 계정 설정 예시를 담았습니다. 아래 표에서 바꿀 값만 골라 `.env`에 추가하세요. Go로 직접 실행할 때는 기존 환경 변수가 `.env`보다 우선합니다. [Cloud Run 배포 스크립트](cloud-run.kr.md#업데이트와-운영)는 셸과 프로젝트 파일에서 설정을 읽습니다.

로컬에서 회원가입을 허용하려면 [Google 웹 클라이언트](cloud-run.kr.md#google-로그인)를 만들고 승인된 JavaScript 원본에 `http://localhost:8080`을 추가하세요. 호스트나 포트를 바꿨다면 실제 주소를 사용하세요. `.env`의 `MMS_GOOGLE_CLIENT_ID`에 클라이언트 ID를 넣고 서버를 다시 시작하세요.

| 변수 | 기본값 | 용도 |
| --- | --- | --- |
| `ADDR`, `PORT` | `:8080`, 미설정 | Go 수신 주소. `PORT`가 있으면 해당 포트를 모든 인터페이스에서 사용 |
| `MMS_HOST`, `MMS_PORT`, `MMS_SUBNET` | `127.0.0.1`, `8080`, `10.230.17.0/24` | Compose 호스트 바인딩 및 네트워크 |
| `MMS_DB_BACKEND`, `MMS_DB_PATH` | `file`, `var/mms.db` | 단일 서버용 bbolt 파일. Compose 내부 경로는 `/app/var/mms.db` |
| `GOOGLE_CLOUD_PROJECT`, `MMS_FIRESTORE_DATABASE` | 미설정, `mms-game` | `MMS_DB_BACKEND=firestore`일 때 사용할 프로젝트와 데이터베이스 |
| `FIRESTORE_EMULATOR_HOST` | 미설정 | 로컬 Firestore 에뮬레이터 주소(예시 `127.0.0.1:8081`). Cloud Run에서는 설정하지 않습니다. |
| `MMS_SECURE_COOKIES` | 로컬 `false`, Cloud Run `true` | HTTPS 사용 시 활성화 |
| `MMS_SIGNUP_MODE`, `MMS_INVITE_CODE` | `open`, 미설정 | `open`, `closed` 또는 `invite`. 가입 초대 코드는 대소문자를 구분하는 영문과 숫자 8자리 |
| `MMS_GOOGLE_CLIENT_ID` | 미설정 | 신규 가입, Google 로그인, 계정 연결·교체, 비밀번호 설정과 재설정에 필요 |
| `MMS_ADMIN_ID` | 미설정 | 선물, 개인 메시지, 공지를 보낼 관리자 한 명의 게임 계정 ID입니다. 대소문자를 구분하며 빈 값으로 지정하면 권한을 해제합니다. |
| `BOARD_WIDTH`, `BOARD_HEIGHT`, `MINE_COUNT` | `12`, `12`, `25` | 중급 보드. 각 변은 4–100칸, 지뢰는 1개 이상, 안전한 칸은 10개 이상입니다. 더 긴 변이 세로가 됩니다. |
| `SCORE_RATE` | `10` | 일반 대전에서 안전한 칸을 한 번 열 때의 기본 점수와 하드코어의 초당 대기 보너스. 0 초과 10,000 이하 |
| `CELL_BONUS` | `1` | 모든 모드에서 새로 열린 안전한 칸 하나당 얻는 점수. 0 이상 10,000 이하 |
| `IDLE_AFTER`, `DISCONNECT_GRACE` | `8`, `30` | 하드코어 자동 공개와 공통 재접속 유예 시간. 각각 1–3,600초와 1–600초 |

[일반 대전](guide.kr.md#대전-점수)에서는 최대 8초 동안 매초 `SCORE_RATE`의 5%가 공용 대기 보너스로 쌓입니다. 콤보 배율은 한 번 열 때 받는 기본 점수에만 적용됩니다. 혼자 연습에서는 안전한 칸마다 `CELL_BONUS`만 받습니다.

서버는 매 경기 시작 시 [점수 계산법](../internal/game/scoring.go)을 정합니다. 저장된 경기를 이어 할 때는 그 경기의 기존 규칙을 유지합니다. [점수 예제](architecture/scoring.kr.md)에서 마지막으로 안전한 칸이 열린 뒤 흐른 시간과 상한이 있는 보너스를 구분합니다.

## 개발과 검증

[변경한 기능에 맞춰 검사를 선택](testing.kr.md#변경별-선택)하고 [일회용 Firestore 에뮬레이터를 실행](testing.kr.md#로컬-firestore-에뮬레이터)하거나 [실제로 실행한 테스트](testing.kr.md#실제로-실행한-테스트)를 확인하세요.

[장시간 연결 실습](operations/connections.kr.md)은 원래 대기방과 두 로비 구독을 유지한 채 실제 팝업 선점과 공지 마감을 확인합니다. 1분 예제부터 시작할 수 있습니다.

HTTP, NDJSON, WebSocket을 변경할 때는 [API 스키마 사용법](api/contracts.kr.md)을 참고하세요. 문서 검사 도구를 별도로 설치하고 `make docs-check`를 실행하면 코드, 명세, 예제와 양쪽 언어 문서를 대조합니다.

`make docs-protocol`로 [명세의 모든 HTTP 동작과 구독, 게임 메시지](api/integration.kr.md)를 로컬 테스트 서버에 대조합니다. 스키마 도구, Go와 Node.js가 필요합니다.

Go와 Node.js가 있으면 `make docs-examples`를 실행해 [오프라인 계산기](tools/score.html?lang=ko)를 실제 게임 규칙과 대조하고 [AI 추론 예제](architecture/bots.kr.md#검증)와 [판 생성과 지뢰 공개 범위](architecture/board.kr.md#검증)를 검사할 수 있습니다. [전적, 코인과 두 기기의 업적 수령 예제](architecture/progress.kr.md#검증)도 실행합니다. 이 선택 명령은 작업 사본의 JavaScript를 실행하므로 신뢰할 수 있는 소스에서 실행하세요.

Python 3로 `make docs-preview`를 실행하면 점수 계산기와 [고양이 레이어 비교 실습](architecture/avatars.kr.md#레이어-비교)을 로컬에서 열 수 있습니다. 두 도구 모두 계정과 게임 서버 없이 사용할 수 있습니다.

`make docs-manual`로 [검색 가능한 오프라인 문서 모음](manual.kr.md)을 만듭니다. 만들어지는 페이지는 `make docs-manual-test`로 검사합니다. 두 명령과 선택 사항인 그림 생성 도구는 서버 빌드와 별도로 실행합니다.

`make test`는 Go 테스트와 배포 스크립트의 오프라인 테스트를 실행합니다. `make check`로 캐시 없이 다시 실행하면 `go vet`, 경쟁 상태 탐지, 셸 문법과 동작 검사, `git diff --check`도 포함합니다.

```bash
make test
make check
```

브라우저 테스트에는 Node.js와 Playwright의 Chromium이 필요합니다. 다음 명령은 테스트 도구를 임시 디렉터리에 설치하고 axe-core 접근성 검사도 함께 실행합니다.

브라우저 테스트는 `go test -c`로 빌드한 로컬 전용 서버와 모의 Google 인증을 사용합니다. 테스트용 인증 코드는 배포 바이너리에 포함되지 않습니다. 실제 OAuth 동의 화면과 허용 원본은 별도로 확인하세요.

```bash
tools_dir="$(mktemp -d)"
npm install --prefix "$tools_dir" --no-save playwright@1.64.1 axe-core@4.14.1
"$tools_dir/node_modules/.bin/playwright" install chromium
export NODE_PATH="$tools_dir/node_modules"
MMS_A11Y=1 make browser-test
```

Python 3와 같은 브라우저 의존성이 있으면 `MMS_A11Y=1 make docs-browser-test`로 문서 도구를 검사할 수 있습니다. [이 테스트](../tests/docs-browser.cjs)는 미리 보기를 자동으로 시작하고 종료합니다. 네 가지 너비에서 한국어와 영어 화면, 키보드 조작을 검사하고 [고양이 그림 실습](architecture/avatars.kr.md#레이어-비교)의 픽셀 수를 렌더러와 대조합니다. `MMS_A11Y=1`을 빼면 axe-core 검사를 생략합니다.

Firestore 에뮬레이터가 실행 중이면 다음처럼 테스트합니다. 서버 두 개가 같은 테스트용 프로젝트에서 대전 상태를 공유하는지 확인합니다. 에뮬레이터 주소를 지정하지 않으면 로컬 파일을 사용하는 테스트만 실행합니다.

```bash
FIRESTORE_EMULATOR_HOST=127.0.0.1:8081 make check
FIRESTORE_EMULATOR_HOST=127.0.0.1:8081 make browser-test
```
