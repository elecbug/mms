# 테스트 선택과 재현

[전체 문서](README.kr.md) · [English](testing.md) · **한국어** · [개발](development.kr.md) · [테스트 명령](../Makefile)

신뢰하는 작업 사본의 루트에서 실행하세요. 실패를 조사할 때는 아래에서 관련 예제 하나를 골라 새 파일에서 재현한 뒤 공유 저장소에 연결한 클라이언트 두 개로 같은 동작을 반복해 보세요. 어떤 저장소에서 어떤 검사가 처음 실패했는지 기록합니다.

[변경별 선택](#변경별-선택) · [테스트 명령](#테스트-명령) · [Firestore](#로컬-firestore-에뮬레이터) · [생략된 테스트](#실제로-실행한-테스트) · [브라우저](#브라우저-테스트-환경) · [실패 조사](#처음-실패한-지점)

## 변경별 선택

각 링크에서 개별 명령이나 직접 확인할 항목을 찾을 수 있습니다. Go와 배포 스크립트 변경은 마지막에 `make check`로 검사하세요. 브라우저, 문서, 장시간 연결 검사는 따로 실행합니다.

| 변경 사항 | 먼저 확인할 것 | 함께 확인할 것 |
| --- | --- | --- |
| 환경 변수, 쿠키, 서버 시작과 종료 | [설정 테스트](operations/configuration.kr.md#관련-테스트) | [재시작과 복구](operations/configuration.kr.md#재시작과-복구), [Chromium 재접속](#브라우저-테스트-환경) |
| 로그인, Google 연동, 비밀번호 초기화 | 두 탭과 서로 독립된 기기의 [계정 검사](architecture/accounts.kr.md#검증) | [API 실습](api/integration.kr.md), [동시 변경](#공유-저장소-검사) |
| 엔드포인트, 응답 필드, 이벤트, 소켓 메시지 | [스키마 검증](api/contracts.kr.md#검사-실행) | 저장소별로 [실제 요청과 수신 코드 재생](api/integration.kr.md) |
| 메시지 보관, 신고, 이용 제한 | [채팅과 제재](architecture/moderation.kr.md#검증) | [브라우저 테스트](#브라우저-테스트-환경)에서 신고자, 대상자, 관리자 화면 확인 |
| 로비 숫자, 공지, 팝업 | [접속 인원](architecture/presence.kr.md#검증), [알림 사례](architecture/notifications.kr.md#검증) | [1분 구독 검사](operations/connections.kr.md#임시-파일로-1분) 후 마감 문제라면 더 긴 시간으로 반복 |
| 매칭, 준비 투표, 방장 변경, AI | [방](architecture/rooms.kr.md#검증), [AI 판단](architecture/bots.kr.md#검증) | [여러 서버가 참여하는 경우](#공유-저장소-검사)와 동시 준비 |
| 칸 누르기, 지뢰, 보드 변경, 효과 | [보드 예제](architecture/board.kr.md#검증), [제스처와 확대](architecture/controls.kr.md#검증) | [사용자별 상태](api/state.kr.md), 큰 보드의 차이 전송과 재접속 후 개인 표시 |
| 점수, 전적, 코인, 업적 | [점수 예제](architecture/scoring.kr.md#검증), [진행도 예제](architecture/progress.kr.md#검증) | 같은 계정의 중복 수령, 과거 전적, 잔액 상한에 가까운 지갑 |
| 코디, 언어, 소리, 정적 자산 | [고양이 레이어](architecture/avatars.kr.md#검증), [기기별 설정](architecture/preferences.kr.md#브라우저-테스트), [소리](architecture/audio.kr.md#검증) | [웹 자산 버전](architecture/assets.kr.md#릴리스-검사), 모바일 입력과 키보드 이동 |
| 저장 데이터와 만료 | [파일과 Firestore 검사](architecture/storage.kr.md#검증) | 과거 형식, 중복 요청, 동시 작업과 [공유 저장소](#공유-저장소-검사) |
| 컨테이너 입력이나 배포 스크립트 | [업로드 미리 보기](operations/packaging.kr.md), `bash tests/cloudrun.sh` | 권한이 있는 환경에서 [배포 검증](operations/rollout.kr.md) |
| 문서나 그림 | [언어, 링크와 예제 검사](api/contracts.kr.md#검사-실행) | 그림을 포함한 [오프라인 문서](manual.kr.md)에서 좁은 화면과 두 언어 확인 |

## 테스트 명령

[go.mod](../go.mod)에 따라 Go 1.26 이상과 Bash, Make, Git을 사용하세요. `-race`를 실행하려면 경쟁 상태 검출을 지원하는 Go 환경과 C 컴파일러를 준비합니다. 일부 테스트는 임시 루프백 서버를 엽니다. 로컬 소켓이 제한된 작업 공간에서는 파일 저장소를 사용해도 실패할 수 있습니다.

| 명령 | 실행 내용 | 추가 요구 사항과 범위 |
| --- | --- | --- |
| `make test` | `go test ./...`와 [배포 스크립트 검사](../tests/cloudrun.sh) | Go는 캐시된 결과를 쓸 수 있습니다. 셸 테스트는 CLI 호출을 로컬에서 모의 실행합니다. |
| `make check` | `go vet`, 캐시를 쓰지 않는 `-race` 검사, 셸 문법과 동작, `git diff --check` | 스테이징된 변경에는 `git diff --cached --check`도 실행하고 새 파일은 `git status --short`로 확인하세요. |
| `make browser-test` | 실제 게임 UI, 임시 Go 서버, Playwright와 Chromium | [브라우저 도구 설치](development.kr.md#개발과-검증) 후 `MMS_A11Y=1`로 axe-core를 추가할 수 있습니다. |
| `make docs-check` | 로컬 명세, Markdown 예제와 링크, 코드에서 가져온 표, 테스트 선택 명령, 번역, [요청 시간 중복](operations/costs.kr.md#로컬에서-겹치는-시간-계산) | [Python 패키지](api/contracts.kr.md#검사-실행), Node.js와 Bash가 필요합니다. 릴리스 검사에서는 선택 사항인 OpenAPI 검증기를 명시적으로 요구하세요. |
| `make docs-examples` | 문서의 시작 배치, 주변 열기, AI, 점수와 회원 진행도 예제 | Go와 Node.js가 필요합니다. 현재 작업 사본의 계산기 코드를 실행합니다. |
| `make docs-protocol` | 임시 서버에서 [모든 HTTP 동작, 구독과 게임 메시지 종류](api/integration.kr.md) | Go, Python 스키마 패키지와 Node.js가 필요합니다. Chromium 없이 JavaScript 예제를 실행합니다. |
| `make docs-browser-test` | 로컬 미리 보기 서버에서 점수와 고양이 도구를 브라우저로 검사 | Python 3와 브라우저 도구가 필요합니다. 전용 포트에서 미리 보기를 자동 실행합니다. |
| `make docs-manual-test` | 오프라인 문서 생성과 열람 기능 확인 | Python과 markdown-it-py, 브라우저 도구가 필요합니다. `MMS_DIAGRAMS=1`에는 [Mermaid](manual.kr.md#문서-모음-만들기)도 준비합니다. |
| `python3 tests/source_upload.py --build` | [소스 업로드 목록](../tests/source_upload.py)과 해당 파일로 구성한 새 디렉터리에서의 Go 빌드 | 로컬 gcloud CLI, Go와 Git이 필요합니다. Docker 이미지 빌드와 배포는 실행하지 않습니다. |
| `python3 tests/file_recovery.py` | [별도 파일 복구](operations/recovery.kr.md#파일-복구-실습)와 독립된 쓰기 확인 | Python 3.10 이상, 로컬 캐시의 Go 모듈, 유닉스 신호와 루프백이 필요합니다. DB 경로를 입력받지 않습니다. |

선택 사항인 [Python](api/contracts.kr.md#검사-실행)과 [브라우저 의존성](development.kr.md#개발과-검증)을 준비했다면 서브셸에서 **파일 저장소**를 기준으로 검사할 수 있습니다. 도구를 임시 디렉터리에 설치했다면 `NODE_PATH`와 `PYTHONPATH`를 유지하세요. 아래 명령은 첫 실패에서 멈춥니다.

```bash
(
  set -e
  unset FIRESTORE_EMULATOR_HOST MMS_BROWSER_FIXTURE MMS_DOC_DURATION
  make check
  python3 tests/docs.py --require-openapi
  make docs-examples
  make docs-protocol
  MMS_A11Y=1 make docs-browser-test
  MMS_A11Y=1 make docs-manual-test
  MMS_A11Y=1 make browser-test
)
```

추가 예제 테스트에는 `-tags=mmsdocs`를 사용합니다. `make docs-examples`는 게임과 계정 패키지를 실행합니다. 전송 계층은 [프로토콜 확인](api/integration.kr.md)과 [실시간 연결 유지](operations/connections.kr.md)를 별도로 실행합니다. 장시간 검사에는 실행 시간과 Go 제한 시간을 지정하세요. 일반 테스트에서는 이 예제들을 실행하지 않습니다.

## 로컬 Firestore 에뮬레이터

일회용 에뮬레이터와 가상 데이터를 사용하세요. Java 21 이상과 gcloud CLI의 Firestore 에뮬레이터 구성요소를 준비합니다. 최신 요구 사항은 [설치 가이드](https://docs.cloud.google.com/firestore/native/docs/emulator)를 참고하세요. 패키지 관리자로 SDK를 설치했다면 해당 배포판의 [구성요소 설치 방법](https://docs.cloud.google.com/sdk/docs/components)을 확인하세요.

**터미널 A**에서 비어 있는 루프백 포트를 지정하고 프로세스를 계속 실행합니다. 이 [CLI 명령](https://docs.cloud.google.com/sdk/gcloud/reference/emulators/firestore/start)은 8081을 선택해 로컬 게임에서 8080을 쓸 수 있게 합니다.

```bash
gcloud emulators firestore start --host-port=127.0.0.1:8081
```

**터미널 B**의 프로젝트 루트에서 터미널 A의 실제 호스트와 포트를 지정하세요. `http://`는 붙이지 않습니다. 테스트는 자체 프로세스 환경을 읽습니다. 게임 서버의 `.env`에만 넣으면 이 경로들이 실행되지 않습니다.

```bash
export FIRESTORE_EMULATOR_HOST=127.0.0.1:8081
```

### 공유 저장소 검사

아래 네 명령으로 범위를 좁혀 검사합니다. 테스트 14개는 `-v` 출력에 `/file`과 `/firestore`가 모두 나타납니다. `TestFirestoreSharedGame`은 별도의 최상위 테스트입니다. Firestore 경로 15개가 모두 `PASS`인지 확인합니다. 하위 검사가 생략되어도 상위 검사는 통과할 수 있습니다.

```bash
go test -count=1 -race -v ./internal/storage -run '^Test(BatchRead|ListPrefix)$'
go test -count=1 -race -v ./internal/account -run '^Test(ConcurrentGoogleBindingAndReset|StatsBackfillAndRetention)$'
go test -count=1 -race -v ./internal/game -run '^Test(BotMatchAcrossServers|OpenMatch|FirestoreSharedGame|IndependentQueues|ConcurrentMatchmaking|ConcurrentRoomDeparture|ActionReads|ScheduledRoomTick|MatchSearchReads|SharedRoomWatch)$'
go test -count=1 -race -v ./internal/transport -run '^TestNotificationSnapshots$'
```

| 테스트 그룹 | 공유 저장소에서 확인하는 내용 |
| --- | --- |
| [BatchRead, ListPrefix](../internal/storage/storage_test.go) | 트랜잭션 안팎의 묶음 조회와 접두사로 문서를 찾는 기능을 확인합니다. |
| [ConcurrentGoogleBindingAndReset](../internal/account/google_test.go) | 계정 연동과 복구가 겹칠 때 트랜잭션을 확인합니다. |
| [StatsBackfillAndRetention](../internal/account/stats_test.go) | 과거 전적을 여러 번 조회하고 최근 기록이 교체될 때 누적값을 유지합니다. |
| [BotMatchAcrossServers](../internal/game/bots_test.go) | 서로 다른 게임 매니저가 방과 AI 참여 동의, 정산을 공유합니다. |
| [OpenMatch](../internal/game/open_test.go) | 방 이동, 검색 실패 시 기존 자리 보존, 비공개 방과 꽉 찬 방 제외를 확인합니다. |
| [FirestoreSharedGame, IndependentQueues, ConcurrentMatchmaking, ConcurrentRoomDeparture](../internal/game/manager_test.go) | 서로 다른 클라이언트가 같은 경기를 확인하고 대기열을 구분하며 동시에 자리를 얻거나 반납합니다. |
| [ActionReads, ScheduledRoomTick, MatchSearchReads](../internal/game/action_reads_test.go) | 행동과 방 검색에 필요한 읽기 횟수를 셉니다. 같은 서버에서 타이머가 겹치는 경우와 접근이 취소된 기기가 경기를 진행할 수 없는지 확인합니다. |
| [SharedRoomWatch](../internal/game/watch_test.go) | 같은 서버의 참가자 네 명이 방 구독 하나를 공유하는지 확인합니다. |
| [NotificationSnapshots](../internal/transport/notifications_test.go) | 변경 없는 알림 조회, 중복 방지와 서버 간 공지 처리를 확인합니다. |

선택 도구를 설치한 후 터미널 B에서 다음 명령으로 관련 전체 검사도 실행할 수 있습니다.

```bash
(
  set -e
  make check
  make docs-examples
  make docs-protocol
  MMS_A11Y=1 make browser-test
)
```

일반 테스트에서는 파일 기반 검사도 계속 실행합니다. [회원 예제](../internal/account/progress_example_test.go)는 Firestore 하위 검사를 추가합니다. [프로토콜 검사](../internal/transport/protocol_example_test.go), 장시간 연결 실습과 브라우저 테스트는 주소에 따라 저장소 하나를 **선택**합니다. 두 저장소를 모두 확인하려면 각각 두 번 실행하세요. 에뮬레이터 프로젝트의 이름은 `demo-mms-`로 시작하며 매번 새로 만들고 데이터베이스는 `mms-game`을 씁니다. 에뮬레이터를 중지할 때까지 메모리에 기록이 남을 수 있습니다.

검사를 마치면 터미널 B에서 변수를 해제하고 터미널 A에서 Ctrl+C로 본인이 띄운 일회용 에뮬레이터를 종료하세요. 다른 검사가 공유하는 에뮬레이터는 유지하세요. 트랜잭션 시간, 색인 요구 사항과 한도는 [에뮬레이터의 제약](https://firebase.google.com/docs/emulator-suite/connect_firestore)을 참고해 해석합니다. 실제 프로젝트의 IAM 권한, TTL 설정, 처리 용량, 배포된 인증 정보는 이 검사로 확인할 수 없습니다.

```bash
unset FIRESTORE_EMULATOR_HOST
```

## 실제로 실행한 테스트

캐시된 `ok` 한 줄로는 실제 실행 여부를 놓치기 쉽습니다. 아래 선택 예제는 Go 테스트를 새로 실행하고 생략과 실패를 패키지와 이름별로 표시합니다. 상위와 하위 통계를 구분하며 테스트 명령의 종료 코드를 유지합니다. 개별 검사의 상세 출력은 숨기므로 원인 조사는 실패한 패키지에 `-v`를 붙여 실행하세요.

```bash
python3 - <<'PY'
from collections import Counter
import json
import subprocess
import sys

totals = Counter()
with subprocess.Popen(
    ["go", "test", "-race", "-count=1", "-json", "./..."],
    stdout=subprocess.PIPE, text=True
) as run:
    for line in run.stdout:
        row = json.loads(line)
        name, action = row.get("Test"), row.get("Action")
        if not name or action not in ("pass", "skip", "fail"):
            continue
        totals["subtest" if "/" in name else "test", action] += 1
        if action != "pass":
            print(action, row["Package"], name)
    status = run.wait()
for (kind, action), total in sorted(totals.items()):
    print(kind, action, total)
sys.exit(status)
PY
```

- 파일만 쓰면 위의 Firestore 경로 15개와 `TestBrowserServer`를 생략합니다. 에뮬레이터를 연결한 일반 검사에서 생략되는 항목은 브라우저 서버 하나입니다.
- `TestBrowserServer`는 브라우저 테스트가 실행하는 서버 프로세스입니다. `make browser-test`를 사용하세요. 개발 셸에서는 `MMS_BROWSER_FIXTURE`를 지정하지 않습니다.
- 테스트를 추가할 때는 `go test -list '^Test' ./internal/game` 등의 명령으로 이름과 패키지를 확인하세요. `-run`에 여러 조건이 있으면 상세 출력에 원하는 검사가 각각 표시되는지 확인하세요. `make docs-check`는 [셸 예제의 테스트 이름](api/contracts.kr.md#실패-원인-찾기)과 작업 사본을 대조합니다. 이름의 일치 여부만으로 검사가 실행됐는지는 알 수 없습니다.

## 브라우저 테스트 환경

[테스트 실행 코드](../tests/browser.cjs)가 `go test -c`로 새 바이너리를 만듭니다. [테스트 서버](../cmd/server/browser_test.go)는 루프백 주소와 생성한 프로젝트 접두사, 일회용 저장소를 확인합니다. 계정 이전을 확인할 과거 형식의 사용자도 저장합니다. Google 검증기는 [테스트 코드](../tests/identity)에 있으며 브라우저가 Google 스크립트 요청에 모의 버튼을 제공합니다. nonce, 인증 증표, 계정 변경과 세션은 실제 앱 코드가 검사합니다. 실제 제공자 설정과 동의 화면은 별도로 확인하세요.

1. 파일 모드에서 주요 플레이어 둘은 같은 프로세스로 접속합니다. 에뮬레이터 모드에서는 같은 프로젝트를 쓰는 서로 다른 서버 프로세스로 접속합니다. 가입 정책과 관리자 작업을 위해 서버를 추가로 띄우기도 합니다.
2. 1366 × 768 데스크톱과 390 × 844 터치 화면 등 별도의 브라우저 컨텍스트를 사용합니다. 화면 너비, 언어와 시간대도 바꿉니다. 주 서버는 관찰 시간을 확보하도록 `IDLE_AFTER=60`을 사용합니다. [실제 서버 기본값](operations/configuration.kr.md#서버-변수)은 8초입니다.
3. 에뮬레이터에서 여러 명이 동시에 준비를 누르면 각자 카운트다운 또는 보드가 보일 때까지 기다린 뒤 다음 검사를 합니다. 최신 상태만 받으면 중간 단계가 생략될 수 있습니다. 카운트다운이 늦었다고 판단하기 전에 **각 클라이언트**가 마지막으로 본 단계를 확인하세요.
4. 재시작 검사에서는 한 주소의 서버를 강제로 종료한 뒤 같은 주소에서 다시 시작하고 구독과 게임의 재연결을 기다립니다. 기존 초대 코드와 각자 설정한 깃발 또는 물음표가 유지되고 상대의 개인 표시는 보이지 않아야 합니다.
5. 연습과 공개 AI 대전에서 브라우저 시계를 진행하며 탭을 짧게 또는 길게 숨깁니다. 대기방과 AI 대전의 연결 유지, 숨긴 연습판의 깃발과 이벤트 보존, 백그라운드 새로고침, 탭 정지, 유휴 결과 화면의 연결 종료와 복구, 재대전, 다른 탭과의 자리 경합을 확인합니다. 화면에 보이는 연습판에서는 첫 재접속을 중단시킨 뒤 200% 확대 상태로 키보드 표시가 한 번만 적용되는지 확인합니다. 이어서 터치, 기권, 다시 시작과 나가기를 검사합니다. 다른 탭이 먼저 접속했다면 예전 탭에서 수를 보내지 않아야 합니다. 복귀 가능 여부는 서버가 결정합니다.
6. 기준판이 사라졌거나 칸 묶음이 잘못된 경우 클라이언트는 다시 연결해야 합니다. 잘못된 묶음을 받은 뒤에는 `compactCells`를 끄고 기존 배열로 전체 판을 복원합니다. 100 × 100 결과판에서 채팅과 새로고침 후 미니맵이 그대로인지 확인합니다.
7. `MMS_A11Y=1`은 유한한 애니메이션이 끝나면 이름을 붙인 화면별로 axe-core를 한 번 실행합니다. 마지막 검사 화면 수를 확인하세요. 실제 기기에서 키보드 이동, 터치와 소리도 점검하세요. Chromium 모의 환경으로는 모든 브라우저나 운영체제의 상호작용을 재현할 수 없습니다.

## 처음 실패한 지점

| 증상 | 다음 확인 사항 |
| --- | --- |
| `no tests to run` 또는 예상 밖의 `SKIP` | 선택한 패키지, 이름, 빌드 태그, 검사 시간과 내보낸 에뮬레이터 주소를 확인합니다. |
| 서버 수신 거부, 포트 바인딩 실패, 에뮬레이터 시간 초과 | 루프백 접근 권한과 포트, 터미널 A를 확인합니다. 게임 포트와 Firestore 주소는 각각 다른 프로세스에서 확인합니다. |
| `Cannot find module`, Chromium 실행 파일 누락, Python 가져오기 실패 | 현재 셸의 도구 경로를 다시 확인합니다. 임시 디렉터리를 달리해 npm 도구를 설치하고 `NODE_PATH`를 다시 내보내면 경로가 바뀝니다. |
| 파일은 통과하나 공유 환경에서 시간 초과 | 마지막 자리, 방 버전과 단계를 어느 프로세스가 봤는지 기록합니다. 최초 오류를 남기고 다른 부하 없이 개별 검사만 반복해 봅니다. |
| 앱 검사는 통과했지만 UI가 예전 상태 | [현재 웹 자산 버전](architecture/assets.kr.md#첫-점검), 화면 크기, 언어, 계정과 탭을 대조합니다. 실행 중인 서버를 다시 확인하기 전에 내장 클라이언트를 새로 빌드하세요. |
| 연결 유지 신호나 프로세스 신호로 출력이 끝남 | 종료 상태와 [마지막 퇴장 응답](operations/connections.kr.md#수치-읽기)을 기록합니다. 중간 출력만으로 정리, 만료나 재접속의 성공을 판단할 수 없습니다. |

문제를 전달할 때는 커밋, 정확한 명령, 저장소, 도구 버전, 처음 실패한 검사와 이를 재현하는 최소 절차를 적어 주세요. UI 문제에는 화면 크기, 언어, 입력 방식과 마지막으로 본 상태도 포함합니다. 테스트 계정을 사용하고 쿠키, 세션 표시값, 팝업 토큰, 초대 코드가 든 주소, 채팅 증거와 개인정보는 진단 자료에서 가리세요.
