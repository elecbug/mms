# 서버 설정, 상태 점검과 재시작

[개발](../development.kr.md) · [English](configuration.md) · **한국어** · [Compose](packaging.kr.md#로컬-컨테이너) · [배포](commands.kr.md#전체-배포) · [상태 확인 API](../api/http.kr.md#get-healthz)

설정을 읽는 프로세스부터 확인하세요. Compose의 호스트 포트, 컨테이너 안의 Go 수신 주소, 배포 스크립트가 점검하는 주소는 서로 다를 수 있습니다. 진행 중인 게임을 확인할 때는 새 서버의 기본값을 적용하기 전에 [방 스냅샷](../api/state.kr.md)을 확인하세요.

[설정 출처](#설정을-읽는-순서) · [변수](#서버-변수) · [실습](#우선순위-실습) · [상태 확인](#상태-점검) · [종료](#재시작과-복구) · [문제 해결](#증상별-점검)

## 설정을 읽는 순서

| 실행 경로 | 값 지정 방법 | 반영 시점 |
| --- | --- | --- |
| `go run ./cmd/server` 또는 빌드한 실행 파일 | 셸과 **현재 작업 디렉터리**의 선택적인 `.env` | 프로세스 시작 시 읽습니다. 환경에 이미 있는 키는 빈 값이어도 우선합니다. |
| `docker compose up` | 셸이나 Compose가 변수 치환에 쓰는 파일에서 [서비스에 명시한 값](../../docker-compose.yml)을 전달 | 변경한 설정으로 컨테이너를 다시 만듭니다. 기존 컨테이너를 재시작하면 원래 환경이 유지됩니다. |
| `./mms-cloudrun.sh deploy` | 실행하는 셸에서 변수를 내보냅니다. 스크립트는 대상 지정 파일도 읽습니다. | 새 리비전에 [지정한 설정](commands.kr.md#전체-배포)이 적용됩니다. 실제로 요청을 받는 리비전을 확인하세요. |
| 기존 서비스의 소스 또는 이미지 갱신 | 기존 서비스 설정 | `deploy --source-only`와 최신 코드를 받아 배포하는 세 명령은 애플리케이션 환경 설정 변경을 생략합니다. |

[시작 코드](../../cmd/server/main.go)는 로컬 파일을 읽기 전에 `K_SERVICE`를 확인합니다. 값이 없거나 비어 있으면 `.env`를 찾으며 파일이 없어도 실행합니다. 파일 없음 외에 읽기나 해석에 문제가 생기면 `unable to parse local .env`를 출력하고 멈춥니다. 그다음 [설정 로더](../../cmd/server/config.go)가 환경을 읽습니다. 기본값을 지정한 변수는 빈 문자열도 미지정으로 처리합니다. `os.Getenv`로만 읽은 값은 빈 문자열로 남습니다. `0`은 비어 있지 않습니다.

로컬 `.env`에 `K_SERVICE`를 지정하면 파일을 읽은 뒤 Cloud Run 검사를 켤 수 있습니다. 이 플랫폼 변수는 로컬 설정에서 빼세요. [예시 파일](../../.env.example)은 루프백 주소를 지정합니다. 실행 파일을 다른 디렉터리에서 시작하면 읽는 파일과 상대 경로로 생성하는 DB 위치가 함께 달라질 수 있습니다.

### Compose와 Cloud Run

- Compose는 호스트의 `MMS_HOST`, `MMS_PORT`(기본 `127.0.0.1`, `8080`)를 컨테이너 8080 포트로 연결합니다. `MMS_SUBNET` 기본값은 `10.230.17.0/24`입니다. 이 값들은 Compose가 사용합니다. Go 직접 실행에는 영향을 주지 않습니다.
- 컨테이너에는 `PORT=8080`과 `MMS_DB_PATH=/app/var/mms.db`가 전달됩니다. 이름 있는 볼륨의 연결 위치는 `/app/var`입니다. 호스트의 `ADDR`, `K_SERVICE`와 목록에 없는 임의의 변수는 전달하지 않습니다. 치환식은 미지정 또는 빈 값에 기본값을 씁니다.
- 스크립트가 선택한 `PROJECT_ID`는 전체 배포에서 `GOOGLE_CLOUD_PROJECT`로 전달됩니다. 백엔드, 데이터베이스, 보안 쿠키와 `GOMEMLIMIT=384MiB`도 설정합니다. 스크립트는 버전 참조를 `MMS_INVITE_SECRET`으로 받습니다. 서버는 이 참조를 통해 전달된 `MMS_INVITE_CODE` 값을 읽습니다. 초대 코드는 명령, 로그, Git에 남기지 마세요.
- 로컬 Compose 구문은 `docker compose config --quiet`, 서비스 이름은 `docker compose config --services`로 확인합니다. 구성 전체를 출력하면 초대 코드가 포함될 수 있습니다. 실제 치환 결과를 확인할 때는 별도 프로젝트 디렉터리와 가상 값을 사용하세요.

## 서버 변수

기본값은 **변경 사항 없이 로컬에서 직접 실행한 경우**입니다. 줄표는 미지정을 뜻합니다. 저장소 클라이언트와 리스너가 직접 확인하는 값 외에는 데이터베이스를 열기 전에 검증합니다.

| 입력 | 기본값 | 허용 값과 효과 |
| --- | --- | --- |
| `K_SERVICE` | — | 비어 있지 않으면 Cloud Run 검사를 켭니다. |
| `ADDR` | `:8080` | Go 수신 주소입니다. 로컬 IPv4에만 열려면 `127.0.0.1:8080`을 지정하세요. 주소 해석과 바인딩은 서비스 시작 시 수행합니다. |
| `PORT` | — | 1–65535의 십진 정수입니다. `ADDR`를 덮어쓰고 모든 인터페이스의 `:PORT`에서 수신합니다. 클라우드 환경에서는 항상 이 형태를 쓰며 기본 포트는 8080입니다. |
| `MMS_DB_BACKEND` | `file` | `file` 또는 `firestore`입니다. 클라우드에서는 `firestore`가 필수입니다. |
| `MMS_DB_PATH` | `var/mms.db` | 파일 백엔드에만 적용됩니다. 쓰기 가능한 영속 디렉터리에 두고 한 프로세스만 파일을 여세요. |
| `GOOGLE_CLOUD_PROJECT` | — | 에뮬레이터를 포함한 Firestore 사용 시 필수입니다. |
| `MMS_FIRESTORE_DATABASE` | `mms-game` | 서버는 `(default)` 또는 영문 소문자로 시작하고 소문자나 숫자로 끝나는 4–63자의 소문자, 숫자, 하이픈 조합을 받습니다. UUID 형태의 16진수 이름은 거부합니다. 스크립트는 전용 DB 이름을 요구합니다. |
| `FIRESTORE_EMULATOR_HOST` | — | `127.0.0.1:8081` 같은 로컬 에뮬레이터 주소입니다. 클라우드에서는 비워야 합니다. 컨테이너 안의 루프백 주소는 그 컨테이너를 가리킵니다. |
| `MMS_SECURE_COOKIES` | `false` | Go `strconv.ParseBool`로 읽습니다. `true` 또는 `false`를 쓰세요. 클라우드에서는 기본값이자 필수 값이 true입니다. |
| `MMS_SIGNUP_MODE` | `open` | 소문자 `open`, `closed` 또는 `invite`입니다. 신규 가입 정책을 정합니다. |
| `MMS_INVITE_CODE` | — | 초대 모드일 때 입력과 검증이 필수입니다. 대소문자를 구분하며 ASCII 영문자와 숫자로 정확히 8자입니다. |
| `MMS_GOOGLE_CLIENT_ID` | — | Google 웹 클라이언트 ID입니다. 숫자들, 하이픈, ASCII 영문자·숫자·밑줄·하이픈 중 한 글자 이상, `.apps.googleusercontent.com` 순서입니다. 비우면 Google 기능과 신규 가입이 꺼집니다. |
| `MMS_ADMIN_ID` | — | 계정 화면의 고정 **계정 ID** 한 개입니다. 대소문자를 구분하며 ASCII 영문자·숫자·밑줄·하이픈으로 16–128자입니다. 비우면 관리자 권한이 꺼집니다. |
| `BOARD_WIDTH` | `12` | 4–100의 정수입니다. 중급 판의 방향 보정 전 가로 칸 수입니다. |
| `BOARD_HEIGHT` | `12` | 4–100의 정수입니다. 중급 판의 방향 보정 전 세로 칸 수입니다. |
| `MINE_COUNT` | `25` | 1 이상 `BOARD_WIDTH × BOARD_HEIGHT − 10` 이하 정수입니다. |
| `SCORE_RATE` | `10` | 0 초과 10000 이하입니다. 일반전의 동작 기본점수이자 하드코어의 초당 점수입니다. |
| `CELL_BONUS` | `1` | 새로 연 안전 칸마다 0 이상 10000 이하입니다. 0도 가능합니다. |
| `IDLE_AFTER` | `8` | 하드코어 자동 열기까지 1–3600초입니다. |
| `DISCONNECT_GRACE` | `30` | 연결이 끊긴 것으로 기록된 뒤 복귀할 수 있는 1–600초입니다. |

### 여러 설정이 함께 작용하는 경우

**수신 주소와 쿠키.** 보안 쿠키가 켜지면 서버는 `Strict-Transport-Security: max-age=31536000`, `__Host-` 접두사가 붙은 쿠키, HTTPS 출처 검사를 사용합니다. 출처 검사에는 요청 호스트와 기본값이 아닌 포트가 포함됩니다. 프록시에서 브라우저가 사용한 호스트를 전달하세요. [동일 출처 검사](../api/http.kr.md#동일-출처-검사)를 참고하세요. 보안 쿠키 옵션만으로 Go 리스너가 TLS 연결을 처리하지는 않습니다.

**저장소.** [파일 어댑터](../../internal/storage/file.go)가 요청하는 권한은 새 상위 디렉터리에 `0700`, 새 파일에 `0600`입니다. 열 때 파일 잠금을 약 2초까지 기다립니다. 다른 포트에서 실행한 서버도 같은 파일을 열려고 하면 실패할 수 있습니다. [Firestore](../../internal/storage/firestore.go)는 선택한 프로젝트와 데이터베이스의 클라이언트를 만듭니다. 첫 읽기에 성공하기 전에 클라이언트가 만들어질 수 있습니다. 로컬 에뮬레이터만 사용하는 실험에서는 백엔드, 프로젝트와 에뮬레이터 주소를 모두 지정하세요.

**계정.** `open`도 Google 가입이 필요합니다. 형식이 맞는 ID가 [시작 검사](../../internal/account/account.go)를 통과하더라도 웹 출처가 Google에 등록되지 않았을 수 있습니다. [로그인 설정](../cloud-run.kr.md#google-로그인)과 실제 `googleClientId` 필드를 확인하세요. 클라이언트를 끄기 전에는 로컬 비밀번호를 설정한 적이 없는 회원에게 미치는 영향을 확인하세요. 지정한 고정 ID와 일치하는 회원에게만 관리자 권한이 적용됩니다. 표시 이름, Google 주소, 초대 코드는 용도가 다릅니다.

**게임 규칙.** 크기는 `gameMode`와 관계없이 `level: "normal"`에 적용됩니다. 4 × 4는 최대 6개, 12 × 12는 최대 134개까지 지뢰를 둘 수 있습니다. 배포 시 두 변 길이와 지뢰 수를 함께 지정하세요. 점수와 시간 설정은 모든 크기에 적용됩니다. 소수는 일반 십진수로, 초 단위 시간은 `4.25`처럼 단위 없이 입력하세요. Go에서 읽을 수 있는 지수 표기도 배포 스크립트에서 거부됩니다. [판 방향](../architecture/board.kr.md)과 [점수 계산](../architecture/scoring.kr.md)을 참고하세요.

## 우선순위 실습

유닉스 계열 환경에서 Go와 Python 3, 프로젝트에 필요한 Go 의존성을 준비하고 저장소 루트에서 실행합니다. 임시 디렉터리에 빌드하고 별도 환경으로 로컬 파일 서버를 실행한 뒤 두 경로를 읽습니다. 자식 프로세스는 예제 설정과 임시 DB만 사용합니다. 확인이 끝나면 SIGTERM을 보냅니다. 선택한 루프백 포트를 다른 프로세스가 먼저 차지한 경우 다시 실행하세요.

```bash
python3 - <<'PY'
import json
import pathlib
import socket
import subprocess
import tempfile
import time
import urllib.error
import urllib.request

with tempfile.TemporaryDirectory() as tmp:
    directory = pathlib.Path(tmp)
    binary = directory / "mms"
    subprocess.run(["go", "build", "-mod=readonly", "-o", binary, "./cmd/server"], check=True)
    (directory / ".env").write_text(
        "BOARD_WIDTH=20\nBOARD_HEIGHT=9\nMINE_COUNT=12\n"
        "SCORE_RATE=55\nCELL_BONUS=1000\nMMS_SIGNUP_MODE=closed\n",
        encoding="utf-8",
    )
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        addr = "127.0.0.1:%d" % sock.getsockname()[1]
    environment = {"ADDR": addr, "BOARD_WIDTH": "24", "CELL_BONUS": "0", "SCORE_RATE": ""}
    server = subprocess.Popen([binary], cwd=directory, env=environment)
    client = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    try:
        for _ in range(100):
            if server.poll() is not None:
                raise SystemExit("Server exited before the readiness check")
            try:
                with client.open("http://" + addr + "/healthz", timeout=7) as response:
                    if response.read() == b"ok\n":
                        break
            except urllib.error.URLError:
                pass
            time.sleep(0.05)
        else:
            raise SystemExit("Server did not become ready")
        with client.open("http://" + addr + "/api/auth/session", timeout=7) as response:
            data = json.load(response)
        view = [data["levels"]["normal"], data["scoreRate"], data["cellBonus"], data["signupMode"]]
        print(view)
        assert view == [{"width": 9, "height": 24, "mines": 12}, 10, 0, "closed"]
    finally:
        server.terminate()
        server.wait(timeout=12)
PY
```

부모가 너비 24를, 파일이 높이 9를 지정해 방향 보정 후 9 × 24로 나타납니다. 빈 점수 설정이 파일의 55를 가려 기본값 10을 씁니다. 0은 파일의 1000을 덮어씁니다. 가입 닫힘은 파일에서 읽습니다. `GET /api/auth/session`은 게스트를 만들지 않고 이 공개 설정을 보여 줍니다. 사용자 지정 판을 확인할 때는 실제 `levels.normal`과 `normalScoring` 객체를 보세요.

## 상태 점검

| 관찰 | 확인한 내용 | 다음 점검 |
| --- | --- | --- |
| `MMS listening on …` | 저장소를 열고 수신용 고루틴을 실행했습니다. | 직후 바인딩 오류가 있는지 확인하고 HTTP 요청을 보냅니다. |
| `GET /livez` → 200 | HTTP로 `ok`를 응답할 수 있습니다. | 같은 출처의 `/healthz`를 요청합니다. |
| `GET /healthz` → 200 | 제한 시간 내 저장소 읽기가 성공했고 검사 시점에 종료를 감지하지 않았습니다. `mms_health/check`가 없어도 됩니다. | 세션 설정과 문제가 발생한 기능을 확인합니다. 이 요청은 쓰기와 Google 인증을 검사하지 않습니다. |
| `GET /healthz` → 503 | 읽기에 실패했거나 핸들러가 종료를 감지했습니다. | 프로세스 상태, 저장소 대상, 자격 증명, 연결과 응답 시간을 확인합니다. |
| 비로그인 `GET /api/auth/session` → 200 | 공개 설정을 응답할 수 있습니다. | 저장소도 따로 확인합니다. 저장소 장애 중에도 비로그인 조회는 성공할 수 있습니다. |

[상태 검사](../../internal/transport/http.go)의 제한 시간은 5초입니다. 연결할 수 없는 로컬 에뮬레이터를 가리킨 실험에서는 프로세스 확인과 비로그인 세션 조회가 200을 반환했지만 준비 상태 조회는 약 5초 뒤 503을 반환했습니다. 자동 점검에서도 두 상황을 구분하세요.

- Compose는 `/healthz`를 30초 간격, 제한 시간 7초, 시작 유예 10초, 재시도 3회로 검사합니다.
- 전체 배포는 `/healthz`에 HTTP 시작 프로브를 지정합니다. 제한 시간 7초, 간격 10초, 실패 임계값 10회입니다. 기본 주소와 연결한 도메인에서는 [배포 후 별도 검사](commands.kr.md#http-점검)도 실행하세요.

## 재시작과 복구

[HTTP 서버](../../cmd/server/main.go)는 헤더 읽기 5초, 요청 읽기 15초, 쓰기 20초, 유휴 75초와 32 KiB의 `MaxHeaderBytes`를 설정합니다. 각 핸들러에도 동작별 제한 시간이 있습니다. 장시간 연결은 별도 방식으로 관리합니다.

| 채널 | 서비스 중 | 종료 중 |
| --- | --- | --- |
| [NDJSON](../api/streams.kr.md) | Cloud Run에서는 구독을 30초로 제한합니다. 일반 쓰기 만료 시각을 해제합니다. 데이터 또는 15초 주기의 빈 줄을 쓸 때 5초 제한을 둡니다. | 서버가 감시를 취소합니다. EOF 또는 통신 실패 후 적절한 구독을 다시 열고 첫 상태를 읽습니다. |
| [WebSocket](../api/websocket.kr.md) | 업그레이드 5초, 첫 메시지 10초, 제어 ping 간격 20초입니다. 제어 pong을 받을 때 50초의 읽기 기한을 갱신합니다. | 서버는 1초 제한으로 1012 `restart` 제어 프레임 전송을 시도하고 소켓을 닫습니다. 클라이언트가 연결 끊김만 감지할 수도 있습니다. |
| [방의 자리](../architecture/rooms.kr.md#연결-끊김과-퇴장) | 대기 또는 플레이 중 연결된 자리의 60초 임대를 갱신합니다. | 종료 시 연결 ID를 확인하고 소켓과 독립적으로 자리를 정리합니다. 다른 게임 작업과 같은 8초 제한을 적용합니다. 정리하지 못하면 다음 갱신에서 임대 만료를 반영할 수 있습니다. |

1. SIGINT 또는 SIGTERM을 받으면 HTTP 종료와 전송 계층의 연결 정리가 8초를 공유합니다. 전송 계층은 업그레이드된 연결도 명시적으로 기다립니다. Compose의 중지 유예는 12초입니다. 서비스 함수가 반환할 때 DB를 닫습니다.
2. 끊긴 요청도 이미 반영됐을 수 있습니다. 변경을 다시 보내기 전에 현재 상태를 읽으세요. [구매](../api/inventory.kr.md#post-apishopbuy) 후에는 프로필을 확인합니다. [코인 선물](../api/inventory.kr.md#post-apiauthgift-coins)을 영수증 유효 기간 안에 재시도할 때는 원래 요청 ID를 유지합니다. 쌓여 있던 게임 동작을 재전송하지 마세요.
3. 현재 세션으로 다시 연결합니다. `type: "join"`, `mode: "resume"`, `room`에 저장한 코드, 최신 `sessionMarker`를 보냅니다. `welcome`과 첫 전체 `state`를 기다립니다. 이후 방 식별자가 필요한 동작은 `roomId`를 씁니다. 더 이상 복구할 수 없는 세션이나 자리 오류가 오면 중단합니다.
4. 같은 저장소를 유지하세요. 실제 브라우저로 공개 대기방과 공지 구독을 열어 둔 로컬 실험에서 bbolt와 Firestore 에뮬레이터 각각 SIGINT, SIGTERM 후 원래 자리에 복귀했습니다. 재시작이 제때 끝나고 자리와 세션이 유효한 상황입니다. 프로세스 강제 종료, 만료, 명시적 퇴장은 [각각 복구 규칙이 다릅니다](../architecture/rooms.kr.md#복구-가능한-상태).

## 증상별 점검

| 증상 | 먼저 확인할 내용 |
| --- | --- |
| 수신을 시작하지 않고 DB 파일도 없음 | 첫 설정 오류, 작업 디렉터리, 환경 변수 순서로 읽은 뒤 저장소 권한을 확인합니다. |
| 재시작 뒤 로컬 데이터가 비어 보임 | 실제 파일 경로나 Compose 프로젝트와 볼륨, Firestore 프로젝트와 DB를 비교합니다. 확인 중 원본 저장소를 보존하세요. |
| 스크립트는 판을 허용했지만 리비전이 실패함 | 이전 리비전에서 유지한 설정까지 포함해 두 변의 길이와 지뢰 수를 함께 확인합니다. |
| 페이지는 열리지만 POST 또는 WebSocket이 실패함 | 호스트, 스킴, 포트, 쿠키 이름, 최신 세션 표시값과 [응답 형식](../api/errors.kr.md)을 확인합니다. |
| `open`인데 가입할 수 없음 | `googleClientId`, 허용된 브라우저 출처와 [계정 처리 순서](../architecture/accounts.kr.md)를 확인합니다. |
| 페이지는 열리지만 저장한 대전이 로비와 다름 | 저장한 라운드의 크기와 점수 규칙을 확인한 뒤 요청을 받는 각 리비전의 [웹 묶음 버전](../architecture/assets.kr.md)을 확인합니다. |

### 관련 테스트

서버를 끄지 않고 장시간 연결을 유지하는 동작은 [게임과 로비의 장시간 연결 검증](connections.kr.md)을 참고하세요.

저장소 루트에서 실행하세요. 전송 계층 테스트에는 루프백 수신 권한이 필요합니다.

```bash
go test -count=1 ./cmd/server -run '^Test(Config|InvalidConfig)$'
go test -count=1 ./internal/transport -run '^Test(DeadlineAndShutdown|TLSProxyLoginAndSocket|OriginAndCloudCookie)$'
```

[설정 테스트](../../cmd/server/config_test.go), [출처와 쿠키 테스트](../../internal/transport/http_test.go), [소켓 종료 테스트](../../internal/transport/ws_test.go)를 참고하세요.
