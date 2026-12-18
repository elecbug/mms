# MultiMinesweeper

두 사람이 같은 보드에서 동시에 겨루는 지뢰찾기입니다. 로그인 없이 게스트로 플레이하거나, 계정을 만들어 승패와 최근 대전을 저장할 수 있습니다. Go 서버가 지뢰 배치, 점수, 승패를 판정하고 WebSocket으로 각 플레이어에게 보이는 정보만 전송합니다.

[Google Cloud Run 배포 가이드](docs/cloud-run.md) · 목표 주소 `https://multiminesweeper.cloud.run`

![빠른 대전, 방 만들기, 코드로 입장, 혼자 연습을 선택할 수 있는 로비](docs/lobby.jpg)

## 바로 실행하기

Go 1.26 이상을 설치한 뒤 저장소 루트에서 실행합니다. 웹 자산은 Go 바이너리에 포함됩니다. 화면을 수정한 뒤에는 서버를 다시 빌드해 주세요.

```bash
go run ./cmd/server
```

Docker Compose로 실행해도 됩니다. 기본 포트는 `127.0.0.1:8080`이고, 데이터는 `mms-data` 볼륨에 저장됩니다. `docker compose down`으로 종료해도 볼륨은 유지됩니다.

```bash
docker compose up -d --build
docker compose ps
```

[로컬 로비](http://localhost:8080)에서 **혼자 연습**을 누르면 바로 시작합니다. 한 컴퓨터에서 대전하려면 일반 창과 시크릿 창처럼 쿠키가 분리된 두 브라우저를 사용하세요. 한쪽에서 방을 만들고 상대에게 링크나 방 코드 6자리를 전달한 뒤, 두 사람 모두 **준비 완료**를 누르면 시작합니다. **빠른 대전**은 중급 보드의 대기자와 연결합니다.

## 게임 규칙

같은 대전의 [데스크톱 화면](docs/match.jpg)과 [상대방의 모바일 화면](docs/match-mobile.jpg)을 비교해 보세요. 열린 칸과 점수는 같고, 깃발은 표시한 사람에게만 보입니다.

- 초급은 8×8에 지뢰 10개, 중급은 12×12에 25개, 고급은 16×16에 45개입니다. 가운데 3×3은 안전한 상태로 열립니다.
- 숫자는 인접한 8칸의 지뢰 개수입니다. 빈 칸을 열면 이어진 빈 칸과 경계 숫자가 함께 열립니다. 자신의 깃발은 자동 확장을 막습니다.
- 깃발과 물음표는 본인에게만 보입니다. 숫자와 주변 깃발 수가 같을 때 숫자를 누르면 깃발이 없는 이웃을 한 번에 엽니다. 잘못된 깃발 때문에 지뢰를 열 수도 있습니다.
- 대전에서는 초당 10점이 쌓입니다. 안전한 칸을 열면 `누적 점수 × 연속 배율 + 새로 열린 칸 수 × 칸 보너스`를 얻습니다. 첫 배율은 1배이며, 연속으로 성공하면 0.1씩 올라 최대 1.5배가 됩니다. 상대가 열면 내 연속 기록이 끊깁니다.
- 8초간 아무도 안전한 칸을 열지 않으면 서버가 안전한 칸 하나를 열고 누적 점수와 양쪽 콤보를 초기화합니다. 연습에는 자동 공개와 시간에 따른 점수가 없습니다.
- 모든 안전한 칸을 열면 고득점자가 이기고 동점이면 비깁니다. 지뢰를 열거나 대전 중 기권하면 즉시 패배합니다. 연결이 끊기면 같은 탭에서 자동 재접속하며 기본 유예 시간은 30초입니다. 종료 후 두 사람 모두 다시 대전을 선택하면 새 판이 시작됩니다.

| 동작 | 마우스와 터치 | 키보드 |
| --- | --- | --- |
| 이동 및 선택 | 칸 클릭 또는 터치 | Tab으로 보드 진입, 방향키로 이동, Enter 또는 Space로 선택 |
| 표시 순환 | 우클릭으로 깃발 → 물음표 → 지우기 | F |
| 도구 선택 | 보드 아래의 열기, 깃발, 물음표, 주변 열기 | 숫자 1~4 |
| 보드 확대 | 오른쪽 위 확대 버튼을 누른 뒤 스크롤 또는 드래그 | Tab으로 확대 버튼 선택 |

## 계정과 데이터

- **로그인 → 새 계정 만들기**에서 닉네임과 비밀번호로 가입합니다. 닉네임은 한글 완성형, 영문, 숫자, `_`, `-`를 조합한 2~16자입니다. 영문 대소문자는 구분하지 않습니다. 비밀번호는 10~128자입니다.
- **내 전적**에서 승패, 무승부, 승률, 최고 점수와 최근 10경기를 확인합니다. 게스트 본인의 기록, 연습, 양쪽 모두 연결이 끊겨 중단된 경기는 전적에 남기지 않습니다. 상대의 최근 기록에는 내 닉네임이 남을 수 있습니다.
- 로비에서 비밀번호 변경이나 탈퇴를 하면 모든 기기에서 로그아웃됩니다. 현재 비밀번호나 같은 Google 계정으로 본인 확인이 필요합니다. 비밀번호를 잊었을 때 이메일로 재설정하는 기능은 없습니다.
- 비밀번호는 계정별 무작위 솔트를 사용한 Argon2id로 검증합니다. 서버는 세션 토큰의 해시만 보관하며 토큰은 HttpOnly 쿠키에 넣습니다. 로그인 세션은 30일, 게스트 세션과 마지막 활동 후 방 유지 기간은 각각 24시간입니다.
- Google 로그인은 [웹 클라이언트 ID를 설정](docs/cloud-run.md#google-로그인)하면 사용할 수 있습니다. Google 이메일과 프로필 사진은 저장하지 않습니다.

## 로컬 설정

기본값으로 실행할 때는 설정 파일이 필요 없습니다. 값을 바꾸려면 [`.env.example`](.env.example)을 `.env`로 복사해 수정하세요. 직접 실행할 때 기존 환경 변수가 `.env`보다 우선합니다.

| 변수 | 기본값 | 용도 |
| --- | --- | --- |
| `ADDR`, `PORT` | `:8080`, 미설정 | Go 수신 주소. `PORT`가 있으면 해당 포트를 모든 인터페이스에서 사용 |
| `MMS_HOST`, `MMS_PORT`, `MMS_SUBNET` | `127.0.0.1`, `8080`, `10.230.17.0/24` | Compose 호스트 바인딩 및 네트워크 |
| `MMS_DB_BACKEND`, `MMS_DB_PATH` | `file`, `var/mms.db` | 단일 서버용 bbolt 파일. Compose 내부 경로는 `/app/var/mms.db` |
| `GOOGLE_CLOUD_PROJECT`, `MMS_FIRESTORE_DATABASE` | 미설정, `mms-game` | `MMS_DB_BACKEND=firestore`일 때 사용할 프로젝트와 데이터베이스 |
| `MMS_SECURE_COOKIES` | 로컬 `false`, Cloud Run `true` | HTTPS 사용 시 활성화 |
| `MMS_SIGNUP_MODE`, `MMS_INVITE_CODE` | `open`, 미설정 | `open`, `closed` 또는 `invite`. 가입 초대 코드는 대소문자를 구분하는 영문과 숫자 8자리 |
| `MMS_GOOGLE_CLIENT_ID` | 미설정 | Google 로그인 버튼 활성화 |
| `BOARD_WIDTH`, `BOARD_HEIGHT`, `MINE_COUNT` | `12`, `12`, `25` | 중급 보드. 각 변은 4~30칸, 지뢰는 1개 이상, 안전한 칸은 10개 이상 |
| `SCORE_RATE`, `CELL_BONUS` | `10`, `1` | 초당 누적 점수와 칸 보너스. 각각 양수와 0 이상, 상한 10,000 |
| `IDLE_AFTER`, `DISCONNECT_GRACE` | `8`, `30` | 자동 공개와 재접속 유예 시간. 각각 1~3,600초와 1~600초 |

## 개발과 검증

```bash
make test                 # Go 테스트와 배포 스크립트의 오프라인 테스트
make check                # go vet, race 검사, 배포 스크립트 및 diff 점검
```

브라우저 테스트에는 Node.js와 Playwright의 Chromium이 필요합니다. 다음 명령은 테스트 도구를 임시 디렉터리에 설치하고 axe-core 접근성 검사도 함께 실행합니다.

```bash
tools_dir="$(mktemp -d)"
npm install --prefix "$tools_dir" --no-save playwright@1.64.1 axe-core@4.14.1
"$tools_dir/node_modules/.bin/playwright" install chromium
export NODE_PATH="$tools_dir/node_modules"
MMS_A11Y=1 make browser-test
```

Firestore 에뮬레이터가 실행 중이면 다음처럼 테스트합니다. 서버 두 개가 같은 테스트용 프로젝트에서 대전 상태를 공유하는지 확인합니다. 에뮬레이터 주소를 지정하지 않으면 로컬 파일을 사용하는 테스트만 실행합니다.

```bash
FIRESTORE_EMULATOR_HOST=127.0.0.1:8081 make check
FIRESTORE_EMULATOR_HOST=127.0.0.1:8081 make browser-test
```

### 코드 구성

- `cmd/server`에서 환경 변수를 검사하고 서버 시작과 종료를 처리합니다.
- `internal/account`와 `internal/storage`에서 계정, 전적, 세션, 트랜잭션과 변경 구독을 처리합니다.
- `internal/game`이 방, 매칭, 보드, 점수와 각 사용자에게 전송할 상태를 관리합니다.
- `internal/transport`가 HTTP와 WebSocket 요청을 처리합니다. `GET /livez`는 프로세스, `GET /healthz`는 저장소 연결까지 확인합니다.
- `web`은 별도 프런트엔드 빌드가 필요 없는 HTML, CSS, JavaScript와 이미지입니다. [Galmuri11 Bold](https://github.com/quiple/galmuri)는 [SIL Open Font License](web/assets/LICENSE.txt)를 따릅니다.

이전 프로토타입의 `/ws?room=...&token=...` 형식은 지원하지 않습니다. 브라우저는 게스트 또는 회원 쿠키로 `/ws`에 연결한 뒤 첫 메시지로 `{"type":"join","mode":"quick"}` 등을 보냅니다. 초대 링크에는 `?room=`과 방 코드만 들어갑니다. 방 코드는 기존 플레이어의 자리를 넘겨받을 수 있는 인증 수단으로 쓰이지 않습니다.
