# 아키텍처와 데이터 흐름

[README](../../README.kr.md) · [전체 문서](../README.kr.md) · [English](README.md) · **한국어** · [개발](../development.kr.md) · [API 명세](../api/README.kr.md) · [Cloud Run](../cloud-run.kr.md)

MultiMinesweeper는 브라우저 클라이언트를 내장한 Go HTTP 서버를 실행합니다. 각 브라우저가 동작을 보내면 서버가 최신 세션과 방 상태를 기준으로 요청을 검증하고, 변경을 커밋한 뒤 각 수신자에게 필요한 내용을 보냅니다. 로컬에서는 bbolt를 사용합니다. 여러 서버 프로세스가 데이터를 공유할 때는 Firestore를 사용합니다.

[요청 추적](#요청-추적) · [소스 위치](#소스-위치) · [상태별 수명](#상태별-수명) · [장애 처리](#장애-처리) · [변경 점검표](#변경-점검표)

## 목적별 문서

| 작업 | 구현 | 외부 동작 |
| --- | --- | --- |
| 시작, 상태 검사와 재시작 추적 | [서버 설정과 복구](../operations/configuration.kr.md) | [준비 상태](../api/http.kr.md#get-healthz), [자리 복구](rooms.kr.md#복구-가능한-상태) |
| 저장 위치, 내용과 보존 기간 확인 | [저장 구조와 보존 기간](storage.kr.md) | [계정과 세션 데이터](../api/http.kr.md#get-apiauthsession) |
| 로그인과 계정 변경 문제 확인 | [계정 식별과 세션](accounts.kr.md) | [Google 인증](../api/auth.kr.md#google-인증), [세션 표시값](../api/http.kr.md#세션-표시값) |
| 기기 설정과 언어 추적 | [브라우저 설정과 번역](preferences.kr.md) | [언어](../api/auth.kr.md#post-apiauthlanguage), [기기 두 대 예제](preferences.kr.md#기기-두-대) |
| 버튼 효과음, 음악과 카운트다운 추적 | [오디오 재생 경로](audio.kr.md) | [사운드 설정](../guide.kr.md#사운드-설정), [문제 확인](audio.kr.md#문제-확인) |
| 코디를 겹쳤을 때 다른 부분이 바뀌는지 확인 | [고양이 편집기와 픽셀 그림](avatars.kr.md) | [레이어 비교 실습](avatars.kr.md#레이어-비교), [아이템 목록](../cosmetics.kr.md) |
| 요청이나 프레임을 스키마로 검증 | [명세 검사](../api/contracts.kr.md) | [HTTP 동작](../api/README.kr.md#http-목록), [게임 소켓](../api/websocket.kr.md) |
| 로비 알림 문제 확인 | [메시지함, 팝업과 공지](notifications.kr.md) | [전달과 팝업 규칙](../api/inbox.kr.md), [알림 조회](../api/notifications.kr.md), [구버전 스트림](../api/streams.kr.md) |
| 접속 인원 추정치 해석 | [접속자 집계와 병합](presence.kr.md) | [접속 확인 신호](../api/http.kr.md#post-apipresence), [로비](../guide.kr.md#로비) |
| 채팅 증거 추적과 중복 제재 처리 | [채팅과 제재](moderation.kr.md) | [신고와 제재 API](../api/moderation.kr.md), [검토 화면](../guide.kr.md#관리자-신고-검토) |
| 대기열 선택과 AI 동의, 복귀 확인 | [매칭과 방](rooms.kr.md) | [대기방 동작](../api/websocket.kr.md#대기방), [게임 가이드](../guide.kr.md#대기방과-다음-대전) |
| 점수 계산과 코인 지급 확인 | [점수와 정산](scoring.kr.md) | [오프라인 계산기](../tools/score.html?lang=ko), [프로필 필드](../api/profile.kr.md#경기-집계-기준) |
| 전적, 지급 및 두 기기의 동시 수령 추적 | [경기 기록과 업적](progress.kr.md) | [단계별 예제](progress.kr.md#한-계정과-두-기기), [아이템 API](../api/inventory.kr.md) |
| AI의 클릭이나 대기 이유 확인 | [로봇의 판단과 행동 시각](bots.kr.md) | [단계 선택](../guide.kr.md#ai와-시작), [AI 동의](../api/websocket.kr.md#startai) |
| 게임판 동기화 오류 조사 | [게임판과 공개 범위](board.kr.md), [방 저장](storage.kr.md#트랜잭션과-재시도) | [상태 복원](../api/state.kr.md#갱신-적용) |
| 터치, 키보드와 확대 동작 조사 | [게임판 조작과 렌더링](controls.kr.md) | [게임 조작법](../guide.kr.md#보드와-조작), [발자국](../api/state.kr.md#안전한-칸을-밟는-동작) |
| 배포 후 이전 UI가 보이는 원인 조사 | [웹 자산 버전과 캐시](assets.kr.md) | [로컬 대조](assets.kr.md#로컬-대조), [갱신 명령](../cloud-run.kr.md#업데이트와-운영) |
| 로컬에서 변경 사항 검증 | [로컬 설정](../development.kr.md#로컬-설정) | [테스트](../development.kr.md#개발과-검증), [게임 규칙](../guide.kr.md) |

## 요청 추적

```mermaid
flowchart TB
    Browser["브라우저 탭"] -->|HTTP| Router["Go HTTP 핸들러"]
    Browser -->|WebSocket| Socket["게임 연결"]
    Router --> Accounts["계정 서비스"]
    Router -->|채팅 제어| Rooms["방 관리자"]
    Socket --> Accounts
    Socket --> Rooms
    Rooms -->|정산| Accounts
    Accounts --> DB["파일 또는 Firestore"]
    Rooms --> DB
    DB -->|조회 또는 변경 구독| Views["수신자별 갱신"]
    Views -->|게임 상태 또는 로비 알림| Browser
```

### 서버 시작부터 로비까지

1. [main.go](../../cmd/server/main.go)가 `K_SERVICE`가 없을 때 로컬 `.env`를 읽고 [설정](../../cmd/server/config.go)을 검증합니다. 저장소 어댑터 하나를 연 뒤 [요청 핸들러](../../internal/transport/http.go)를 구성합니다.
2. 핸들러가 계정 서비스, 방 관리자, HTTP 라우터를 만듭니다. 계정의 신고 처리 옵션에 `game.PrepareChatRemoval`을 연결합니다. 이 방식으로 패키지 간 순환 의존성을 만들지 않고도 한 신고 검토에서 방과 제재 기록을 같은 트랜잭션으로 갱신할 수 있습니다.
3. 페이지 요청이 [내장 웹 자산 처리 코드](../../web/assets.go)에 도착합니다. 페이지는 내용에 따라 버전이 붙은 스크립트, 스타일과 이미지를 가리킵니다. 내장 파일을 바꾸면 서버를 다시 빌드해 실행해야 합니다.
4. [app.js](../../web/app.js)가 초대 링크와 탭의 저장된 방을 확인합니다. [account.js](../../web/account.js)가 세션을 불러옵니다. 세션 응답에는 현재 사용자, 로그인 설정, 판 크기, 점수 규칙, AI 단계와 상점 정보가 있습니다. [ui.js](../../web/ui.js)가 브라우저 세션 표시값을 관리합니다.
5. 로비는 [활동 신호](../../web/presence.js)와 현재 사용자에게 맞는 알림 조회를 시작할 수 있습니다. 로그인하지 않은 방문자도 게스트 생성 전에 로비를 볼 수 있습니다. 초대 링크로 진입하면 저장한 방의 자동 복구보다 초대장을 우선합니다.

### 플레이어 동작부터 다음 화면까지

1. 세션을 준비하면 브라우저가 같은 출처의 `/ws`를 열고 `join` 메시지를 보냅니다. [ws.go](../../internal/transport/ws.go)가 연결 수립과 첫 메시지를 검사합니다. [방 관리자](../../internal/game/manager.go)가 트랜잭션으로 좌석을 확보합니다.
2. 브라우저가 `welcome`에서 확정된 방 코드를 저장하고 전체 `state`를 기다립니다. 이후 동작은 현재 방과 라운드 등을 함께 보내며 필요한 경우 참가자 구성과 설정 버전도 포함합니다. [서버](../../internal/game/room.go)가 연결 정보를 이용해 좌석을 판정합니다.
3. 상태 갱신 시 세션이나 채팅 권한을 다시 검사하고, 방을 읽은 뒤 경과 시간에 따른 상태 전환을 적용합니다. 그 결과를 기준으로 요청을 검사하고 커밋합니다. 라운드가 끝나면 여러 프로필을 한꺼번에 갱신할 수 있습니다.
4. 방 구독을 통해 플레이어별 [스냅샷](../../internal/game/snapshot.go)을 구성합니다. 전송 계층은 바뀐 칸과 표시만 보내거나 그대로인 채팅을 생략할 수 있습니다. 여러 커밋이 알림 하나로 합쳐질 수 있습니다.
5. [game.js](../../web/game.js)와 [board.js](../../web/board.js)가 현재 화면을 갱신합니다. 연결이 끊긴 탭은 복구 가능한 좌석에 다시 연결할 수 있습니다. 이전 연결에 전송 대기 중인 메시지가 남아 있어도 좌석 연결이 교체된 후에는 해당 좌석을 바꿀 수 없습니다.

### 로비에서 시작한 변경이 다른 기기에 도착하기까지

선물은 수신자의 소유품 또는 코인 잔액을 바꾸고 같은 트랜잭션에서 메시지함 항목을 추가합니다. 다음 [알림 조회](../../internal/transport/notifications.go)에서 변경된 메시지함 상태가 전달됩니다. 표시 가능한 [브라우저 탭](../../web/inbox.js)이 팝업 표시 권한을 가져와 알림을 보여 주고 발급된 토큰으로 표시 완료를 처리합니다. 메시지함의 읽음 위치는 별도로 관리합니다. 신고와 공지는 각자의 대상 검사와 기한을 따릅니다.

## 소스 위치

| 영역 | 주요 파일 | 담당 범위 |
| --- | --- | --- |
| 시작과 호스팅 | [main.go](../../cmd/server/main.go), [config.go](../../cmd/server/config.go), [Dockerfile](../../Dockerfile) | 환경, 수신 주소, 저장소 선택, 종료, 실행 파일 패키징 |
| 브라우저와 HTTP | [app.js](../../web/app.js), [ui.js](../../web/ui.js), [http.go](../../internal/transport/http.go), [assets.go](../../web/assets.go) | 요청 경로, 계정 변경, 응답 헤더, 자산 버전, 화면 전환 |
| 로그인과 Google | [auth.go](../../internal/account/auth.go), [google.go](../../internal/account/google.go), [google.js](../../web/google.js), [google-button.js](../../web/google-button.js) | 인증 증명, 계정, 기기별 세션, 격리된 Google 버튼 |
| 공개 및 비공개 방 | [manager.go](../../internal/game/manager.go), [open.go](../../internal/game/open.go), [waiting.go](../../internal/game/waiting.go), [open-match.js](../../web/open-match.js) | 입장, 대기열 등록, 방장 선택, 설정, 준비, 대기방 복귀 |
| 게임판과 플레이 | [board.go](../../internal/game/board.go), [room.go](../../internal/game/room.go), [scoring.go](../../internal/game/scoring.go), [board.js](../../web/board.js) | 판 생성, 상태 전환, 점수, 제스처, 확대와 화면에 보이는 칸 |
| AI | [bots.go](../../internal/game/bots.go), [bot_moves.go](../../internal/game/bot_moves.go) | 동의, 난이도, 판단 시점, 공개된 단서에 따른 동작 |
| 플레이어 진행 상황 | [stats.go](../../internal/account/stats.go), [coins.go](../../internal/game/coins.go), [achievements.go](../../internal/account/achievements.go), [stats.js](../../web/stats.js) | 경기 결과, 보상, 소유품과 개인 전적 |
| 꾸미기와 상점 | [avatar.go](../../internal/account/avatar.go), [shop.go](../../internal/account/shop.go), [cat-catalog.js](../../web/cat-catalog.js), [avatar.js](../../web/avatar.js), [closet.js](../../web/closet.js) | 아이템 키, 소유권 검사, 가격, 렌더링과 저장 코디 |
| 메시지와 공지 | [inbox.go](../../internal/account/inbox.go), [announcements.go](../../internal/account/announcements.go), [announcement_removal.go](../../internal/account/announcement_removal.go), [inbox.js](../../web/inbox.js) | 게시 순서, 수신자, 전달, 철회, 표시 완료 처리 |
| 채팅과 제재 | [chat.go](../../internal/game/chat.go), [방의 신고 처리](../../internal/game/moderation.go), [계정의 신고 처리](../../internal/account/moderation.go), [restrictions.go](../../internal/account/restrictions.go) | 발송 검사, 수신자별 공개 범위, 증거, 검토, 제재 해제 |
| 언어, 화면과 소리 | [i18n.js](../../web/i18n.js), [en.js](../../web/en.js), [effects.js](../../web/effects.js), [sound.js](../../web/sound.js), [music.js](../../web/music.js) | 언어별 표시, 접근성 설정, 브라우저 오디오 |
| 저장소와 테스트 | [storage.go](../../internal/storage/storage.go), [저장소 테스트](../../internal/storage/storage_test.go), [브라우저 테스트 서버](../../cmd/server/browser_test.go), [Playwright 검사](../../tests/browser.cjs) | 임시 데이터로 트랜잭션, 구독, 다중 프로세스 동작 검증 |

## 상태별 수명

| 범위 | 대표적인 상태 | 종료 또는 교체 시점 |
| --- | --- | --- |
| 브라우저 탭 | 현재 소켓과 화면, 대기 중인 판 입력, 세션 저장소의 방 코드 | 소켓 교체 시 이전 연결을 버립니다. 저장된 방은 새로고침 후에도 남을 수 있고 앱 또는 탭이 지울 때까지 유지합니다. |
| 브라우저 프로필과 출처 | 세션 쿠키, 활동 쿠키, 로컬 설정과 자산 캐시 | 쿠키 만료, 명시적인 수정, 데이터 삭제, 캐시 교체 때 바뀝니다. 같은 프로필의 여러 탭은 보통 쿠키를 공유합니다. |
| 서버 프로세스 | 소켓 고루틴, 방별 쓰기 순서 관리, 접속자 캐시, 게스트 피드 구독 | 서버 교체나 종료로 사라집니다. 다른 프로세스는 이 메모리를 볼 수 없습니다. |
| 저장 문서 | 계정, 방, 개인 전적, 대기열, 제재와 메시지함 처리 위치 | 커밋한 쓰기, 삭제 또는 [해당 데이터의 기한](storage.kr.md#서로-다른-세-가지-기한)을 따릅니다. |
| 빌드 | 내장 파일과 묶음 해시 | 다시 빌드한 바이너리나 컨테이너로 교체합니다. 이미 열린 탭은 이전 JavaScript를 계속 실행할 수 있습니다. |

## 장애 처리

| 현상 | 먼저 확인할 사항 | 복구 기준 |
| --- | --- | --- |
| 다른 탭에서 다른 계정으로 로그인함 | `X-MMS-Session`과 [세션 변경 오류](../api/http.kr.md#세션-표시값) | 이전 계정 응답과 구독을 정리한 뒤 새 계정 정보를 불러옵니다. |
| 구버전 로비 스트림이 끊김 | 응답 형식, [권한 변경과 연결 유지 신호](../api/streams.kr.md) | 현재 상태를 다시 읽고 현재 계정에 맞는 구독을 시작합니다. |
| 방 갱신이 멈춤 | [소켓 이벤트](../api/websocket.kr.md#재연결), 현재 방과 좌석, 진행 단계 | 가능한 경우 확정된 방으로 복구합니다. 전체 상태에서 화면을 다시 만들고 이전 입력을 재전송하지 않습니다. |
| 업데이트 후 게임판 크기나 규칙이 예상과 다름 | [세션의 기본 설정](../api/http.kr.md#get-apiauthsession)과 [현재 스냅샷](../api/state.kr.md) | 진행 중인 플레이에는 방 설정과 저장된 라운드 구성을 적용합니다. |
| 프로세스는 살아 있지만 플레이할 수 없음 | [`/livez`와 `/healthz`](../api/README.kr.md#상태-확인), 저장소 선택과 서버 종료 여부 | 상태 확인만으로는 OAuth, 방 입장, 정산까지 검증하지 못합니다. 일회용 게스트로 동작을 확인합니다. |
| 구매 응답을 받지 못함 | 최신 프로필, 지갑과 소유품 | 추가 요청을 보내기 전에 [동작별 복구 방법](../api/errors.kr.md#응답을-받지-못했을-때)을 따릅니다. |

## 변경 점검표

- 새 상태를 관리할 범위와 볼 수 있는 역할을 결정합니다. 저장 레코드와 공개용 응답을 둘 다 봅니다.
- 공유 데이터는 쓰기 전에 모두 읽고, 트랜잭션 안에서 권한을 재검사하며, 재시도해도 보상과 메시지가 중복되지 않도록 만듭니다.
- 기존 레코드의 기본값, null과 필드 생략, 만료와 삭제 동작을 정합니다. 신규 계정과 기존 데이터를 함께 검사합니다.
- 관련 패키지에 Go 테스트를 추가합니다. 다른 사용자는 독립된 브라우저 컨텍스트로 검증하고 공유 저장소 동작은 여러 프로세스로 검증합니다.
- [HTTP와 WebSocket 스키마](../api/contracts.kr.md), 두 언어의 명세, [플레이어 가이드](../guide.kr.md)를 함께 갱신합니다. [프로젝트 테스트](../development.kr.md#개발과-검증)와 `make docs-check`를 실행합니다.
