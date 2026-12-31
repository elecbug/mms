# 게임 WebSocket 프로토콜

[API 목차](README.kr.md) · [English](websocket.md) · **한국어** · [상태 명세](state.kr.md) · [HTTP 공통 규칙](http.kr.md) · [채팅과 신고](moderation.kr.md)

WebSocket 연결 하나는 한 번에 한 자리를 제어합니다. 자리, 모든 타이머, 게임판, 점수, 정산은 서버가 관리합니다. 사용자가 선택한 동작을 전송하고 관련 [상태](state.kr.md)를 기다립니다. 입력마다 별도 응답이 오지는 않습니다. 한 번의 저장소 갱신에 여러 사람의 움직임이 포함될 수 있습니다.

[연결](#get-ws) · [입장](#join) · [대기방](#대기방) · [게임판 동작](#게임판-동작) · [채팅](#chat) · [퇴장](#퇴장과-복귀) · [오류](#오류) · [재연결](#재연결) · [브라우저 검증](#브라우저-검증)

## GET /ws

1. 같은 출처에서 [게스트 또는 회원 세션](auth.kr.md)을 만듭니다. [세션 정보](http.kr.md#get-apiauthsession)를 조회하고 `suspendUntil`이 유효한 동안에는 게임에 연결하지 않습니다.
2. 기본 로컬 HTTP 서버에서는 `ws://localhost:8080/ws`, HTTPS에서는 `wss://<host>/ws`를 사용합니다. 세션 쿠키를 발급한 호스트와 포트를 그대로 사용합니다. 쿼리 인자, Bearer 토큰, 하위 프로토콜은 필요 없습니다. 초대 링크는 웹 앱의 `/?room=ABC234`입니다.
3. 브라우저는 업그레이드 시 `Origin`과 세션 쿠키를 자동으로 전달합니다. 다른 클라이언트는 HTTP 또는 HTTPS 스킴을 포함한 동일한 [HTTP 출처](http.kr.md#동일-출처-검사)를 직접 설정합니다. 세션 표시값은 첫 메시지에 넣습니다.
4. `101 Switching Protocols` 후 **10초 이내**에 `type: "join"`인 텍스트 메시지를 보냅니다. 연결을 끝내는 오류가 오면 중단합니다. `welcome`과 완전한 `state`를 순서대로 받은 뒤에 게임 동작을 활성화합니다.

| 단계 | 제한과 동작 |
| --- | --- |
| HTTP 진입 | 출처를 먼저 확인합니다. 쿼리 문자열 없이 올바른 WebSocket 업그레이드를 요청해야 합니다. 서버는 게임 접근 권한을 확인한 뒤 플레이어당 분당 40회로 연결 시도를 제한합니다. |
| 업그레이드 | 핸드셰이크 제한 시간은 5초입니다. 출처 오류는 403, 잘못된 업그레이드나 쿼리는 400, 세션이 없거나 이용 정지 중이면 401, 요청 제한은 429, 재시작 또는 서비스 장애는 503을 반환할 수 있습니다. [HTTP 오류](errors.kr.md#그-외-응답)를 참고하세요. |
| 클라이언트 메시지 | 텍스트 메시지 하나에 UTF-8 JSON 객체 하나를 보냅니다. 입장 요청을 포함해 메시지당 최대 **2,048바이트**입니다. 아래 필드 이름의 대소문자를 그대로 지킵니다. 서버가 보내는 게임판에는 이 크기 제한이 적용되지 않습니다. |
| 입장 후 | 연결당 초당 15개, 순간 최대 25개를 허용합니다. 입력 처리기가 최대 8개를 대기열에 보관합니다. 채팅에는 [추가 제한](moderation.kr.md#방-채팅)이 있습니다. |
| 처리 시간 | 제한이 있는 각 게임 작업은 최대 8초이며 쓰기 제한 시간은 5초입니다. 전달, 저장 완료, 재연결 시점이 겹칠 수 있습니다. |
| 연결 유지 | 서버가 약 20초마다 WebSocket **제어 핑**을 보냅니다. 이 연결로 최근 10초 안에 자리를 갱신했으면 추가 저장을 생략합니다. 입장 후 50초인 읽기 기한은 제어 퐁을 받을 때마다 연장됩니다. 브라우저는 자동 응답합니다. 라이브러리 사용 시 계속 읽고 제어 핑에 답해야 합니다. |
| 종료 | 연결을 정리하는 서버는 종료 코드 `1012`와 `restart` 메시지를 보내려고 시도합니다. 종료 프레임이 오지 않을 수도 있습니다. |

HTTP 업그레이드만으로는 자리가 배정되지 않습니다. 처음 `join`에 성공해야 자리를 얻거나 복원합니다. `playerId`는 서버가 세션을 바탕으로 정합니다. 업그레이드 후 세션 표시값이 일치하지 않으면 WebSocket `session` 오류를 반환합니다.

## join

연결마다 `type: "join"`을 한 번 보냅니다. `mode`는 입장 방식, `gameMode`는 게임 규칙입니다. 아래 JSON 예제는 읽기 쉽도록 `sessionMarker`를 생략했습니다. 새 클라이언트는 [브라우저 검증](#브라우저-검증)처럼 현재 `X-MMS-Session` 값을 `sessionMarker`에 넣습니다. 구형 클라이언트는 이 값을 생략할 수 있습니다.

브라우저는 `resume`을 포함한 모든 입장 요청에 `boardDeltas: true`를 넣습니다. 작은 판에서도 부분 갱신을 받으려면 이 선택 불리언 값을 사용합니다. 생략하거나 `false`이면 기존 1,024칸 기준을 유지합니다. 같은 연결로 다른 방에 옮겨도 설정은 유지되며 새 `welcome` 뒤에는 전체 판을 다시 받습니다. 이전 서버가 이 필드를 무시할 수 있으므로 실제 `state.delta`를 확인하세요.

브라우저는 화면에 표시된 이벤트 목록의 뒷부분을 재사용하도록 `eventDeltas: true`도 지정합니다. 모든 입장 방식에 쓸 수 있는 독립적인 선택 불리언 값입니다. 생략하거나 false로 보낸 구버전 클라이언트는 전체 이벤트 목록을 받습니다. 경기 상태에 [`keepEvents`](state.kr.md#이벤트와-채팅)가 있을 때만 이전 이벤트를 유지합니다. `welcome`을 받을 때마다 목록을 초기화합니다.

브라우저는 입장할 때마다 독립적인 선택 옵션인 `playerDeltas: true`도 요청합니다. 경기 중 [`partialPlayers`](state.kr.md#갱신-적용)가 있으면 변경된 자리만 해당 참가자의 전체 정보와 함께 전달합니다. 연결, 방, 라운드, 명단 또는 자리 순서가 바뀌면 전체 명단으로 시작합니다. 대기방, 결과 화면과 이 옵션을 생략한 클라이언트에는 항상 전체 명단을 보냅니다.

| `mode` | 권한 | 인자 | 동작 |
| --- | --- | --- | --- |
| `quick` | 게스트 또는 회원 | 게임 설정 | 공개 대기열 하나에서 기존 대기방을 찾거나 새 방을 만듭니다. |
| `any` | 게스트 또는 회원 | 설정과 방 코드 없음 | 이미 열린 공개 대기방을 찾습니다. 결과가 없어도 방을 만들지 않습니다. |
| `create` | 회원 | 게임 설정 | 초대용 방을 만듭니다. |
| `join` | 회원 | `room` | 코드로 초대용 방에 입장합니다. 해당 방의 설정을 따릅니다. |
| `resume` | 기존 자리 소유자 | `room` | 기존 연결을 복구합니다. 비공개 방은 복구할 때도 회원이어야 합니다. 새 자리를 만들지 않습니다. |
| `practice` | 게스트 또는 회원 | 규칙, 게임판, 정원 1 | 바로 혼자 연습을 시작합니다. 대기열, 준비 확인, 채팅, 카운트다운과 전적 기록이 없습니다. |

### 게임 설정

| 필드 | 전송 값과 기본값 |
| --- | --- |
| `gameMode` | 기본값 `normal` 또는 `hardcore`입니다. |
| `capacity` | 공개와 비공개 대전 모두 2명, 3명, 4명을 지원하며 기본값은 2명입니다. 연습은 1명입니다. |
| `level` | `easy` 8×8, `normal` 서버 설정(기본 12×12), `hard` 16×16, `expert` 16×30, `giant` 48×64, `mega` 100×100입니다. 가로와 세로 순서입니다. 입장 요청의 기본값은 `normal`입니다. 브라우저에서 연습을 처음 선택할 때는 `easy`를 제안합니다. |
| `room` | 입장이나 복구에 사용하는 여섯 글자 코드입니다. 서버는 양끝 공백을 제거하고 대문자로 변환한 뒤 ASCII 영문자와 숫자만 허용합니다. 이후 동작에는 받은 `roomId`를 그대로 사용합니다. |

### 입장 예제

같은 공개 대기열에서 4인 게임을 찾습니다. 게임 규칙과 정원, 게임판 조합마다 별도의 대기열을 사용합니다.

```json
{"type":"join","mode":"quick","gameMode":"normal","capacity":4,"level":"mega"}
```

로비에서 모든 공개 대기열을 검색합니다. `gameMode`, `level`, `room`, `capacity`는 생략합니다.

```json
{"type":"join","mode":"any"}
```

비공개 게임을 만들고 다른 브라우저에서 로그인해 참가합니다. 방을 만든 사람이 `welcome`으로 받은 실제 코드를 사용합니다.

```json
{"type":"join","mode":"create","gameMode":"hardcore","capacity":3,"level":"expert"}
```

```json
{"type":"join","mode":"join","room":"ABC234"}
```

기존 자리로 재연결합니다. 공개, 비공개 및 연습 모두 가능합니다.

```json
{"type":"join","mode":"resume","room":"ABC234"}
```

혼자 연습을 시작합니다.

```json
{"type":"join","mode":"practice","capacity":1,"gameMode":"normal","level":"easy"}
```

### welcome

```json
{"type":"welcome","roomId":"ABC234","playerId":"p2"}
```

두 식별자를 저장합니다. `p1`부터 `p4`까지의 자리는 방 안에서만 의미가 있습니다. 다른 방의 같은 번호가 다른 사람일 수 있습니다. 정원을 줄였더라도 높은 번호의 자리가 남아 있을 수 있습니다. `state.players`에서 `id`로 본인을 찾습니다. `any`로 방을 옮기면 같은 소켓에 새 `welcome`이 올 수 있습니다. 이동한 방을 그리기 전에 이전 게임판, 이벤트, 채팅, 입력 제한, 타이머, 보류 중인 동작을 초기화합니다.

### state

프레임에 `type: "state"`와 `state` 객체가 포함됩니다. [전체 예제와 필드 사전, 변경분 적용](state.kr.md)을 참고하세요. 입장할 때 `any`, `join`, `resume`을 사용했어도 실제 방의 `state.mode`는 `quick`, `create`, `practice` 중 하나입니다.

## 대기방

대기열 우선순위, 자리 이동, 겹치는 복귀 유예와 방장 변경은 [방의 생애주기](../architecture/rooms.kr.md)에서 확인하세요.

다인 대전은 `waiting`, `playing`, `ended` 순으로 진행됩니다. 3초 카운트다운 중에도 `waiting`을 유지합니다. 새 라운드 시작과 `round` 증가를 서버가 처리합니다. 클라이언트는 `countdownMsLeft`로 3, 2, 1을 표시할 수 있습니다. `playing`을 받기 전에는 게임판 입력을 보내지 않습니다.

| 최신 상태의 값 | 용도 |
| --- | --- |
| `roomId` | 같은 연결을 재사용할 때 방을 구분합니다. 입장 요청에서는 필드 이름이 `room`입니다. |
| `phase`, `round` | 결과, 다시 열린 대기방, 다음 라운드를 구분합니다. 첫 다인 대기방은 0라운드입니다. 대기방으로 돌아오면 마지막 라운드 번호를 유지합니다. |
| `roster` | 참가자 구성과 AI 동의의 버전입니다. `settings`와 `startAI`에 필수입니다. `returnedBy`가 있으면 채팅에도 넣습니다. |
| `settingsVersion` | 현재 클라이언트는 0이더라도 `ready`와 `settings`에 넣습니다. 설정을 바꾸면 이전 확인은 무효입니다. |
| `seq` | 같은 방 내 서버 갱신 순번입니다. 정렬에 사용하며 명령에 대한 확인 번호로 전송하지 않습니다. |

플레이어가 확인한 상태를 기준으로 명령을 만듭니다. 대화상자가 열린 동안 참가자나 설정이 바뀌면 다시 확인합니다. 구형 클라이언트에서 누락한 일부 정보는 허용됩니다. 특히 예전 게임판 입력이나 준비 동작에서 방 ID가 빠질 수 있고, 생략한 숫자 필드는 0으로 해석됩니다. 현재 값을 명시해서 보냅니다.

### ready

```json
{"type":"ready","roomId":"ABC234","phase":"waiting","round":0,"settingsVersion":0,"ready":true}
```

`ready: false`는 취소입니다. 생략하면 true입니다. 같은 값을 반복하면 갱신이 없을 수 있습니다. 방이 가득 차고 모두 연결 및 준비되어야 시작합니다. 카운트다운 중 준비를 취소하면 카운트다운을 중단하고 임시로 추가한 AI를 제거합니다. 연습의 `ended` 상태에서 `ready: true`를 보내면 바로 다음 라운드를 시작합니다.

### settings

```json
{
  "type":"settings","roomId":"ABC234","phase":"waiting","round":0,
  "roster":2,"settingsVersion":0,
  "settings":{"gameMode":"normal","capacity":3,"level":"hard"}
}
```

현재 연결된 사람 중 `hostId`에 해당하는 방장만 세 설정을 한 객체로 바꿀 수 있습니다. 카운트다운 전에 보냅니다. 정원은 사용 중인 자리 수보다 작게 설정할 수 없습니다. 실제로 바뀌면 `settingsVersion`과 `roster`가 모두 증가하고 준비 및 AI 동의를 취소합니다. 공개 방은 같은 트랜잭션에서 대기열을 옮깁니다. 설정이 같으면 바뀌는 내용이 없습니다.

대기방에서 방장의 연결이 끊기면 연결된 다른 사람이 방장을 맡을 수 있습니다. 최신 `hostId`를 따릅니다. 자리 번호가 가장 작다는 이유로 제어 권한을 부여하지 않습니다.

### startAI

```json
{
  "type":"startAI","roomId":"ABC234","phase":"waiting","round":0,
  "roster":2,"botCount":1,"botLevel":6
}
```

정원이 남는 공개 또는 비공개 방에서는 연결된 사람 누구나 AI를 제안할 수 있습니다. 서버는 모든 참가자가 연결되어 있는지, `roster`가 최신인지, `botCount`가 `capacity - players.length`인지 확인합니다. **모든 참가자가 같은 난이도에 명시적으로 동의**해야 합니다. 일반 준비만으로는 부족합니다. `ready: false`로 동의를 철회할 수 있습니다.

3인 방에서 두 사람이 참여하고 한 자리가 비어 있다면, 첫 `startAI`는 제안자의 `ready`와 `botReady`를 설정합니다. 세 번째 자리는 계속 비어 있습니다. 두 번째 사람이 같은 수와 난이도 및 참가자 버전으로 요청해야 서버가 로봇 하나를 넣고 카운트다운을 시작합니다. 합의 전 새 사람이 들어오면 기존 AI 동의를 취소해 이전 투표로 사람끼리의 게임이 시작되는 것을 막습니다.

- `botLevel: 0` 또는 생략은 자동입니다. `botReady: true`이면서 `botLevel`이 없는 참가자는 자동을 선택했습니다. 서버는 사람끼리 대전한 기록이 있는 회원들의 평균 점수를 바탕으로 1단계에서 5단계 사이를 고릅니다. 기록이 없으면 2단계입니다.
- 직접 선택은 1단계부터 10단계까지입니다. [세션](http.kr.md#get-apiauthsession)의 `botLevels[level - 1]`에서 기본 간격, 독립적인 실수 확률, 보상을 확인합니다. 무작위 실수 확률이 0이어도 추측으로 열 때는 지뢰를 밟을 수 있습니다.
- 참가자 변경, 설정 변경, 연결 해제, 카운트다운 취소에 따라 동의가 무효가 될 수 있습니다. 일반 채팅은 참가자 버전을 바꾸지 않습니다.

### any

```json
{"type":"any"}
```

정원이 남는 `quick` 대기방에서 다른 방으로 이동합니다. 이동할 수 있는 방은 자리가 남고 현재 연결된 참가자가 1명 이상이며 요청자 본인의 자리는 없는 다른 공개 대기방입니다. 두 가지 열린 방 검색 모두 연결된 사람 수를 기준으로 빈자리가 적은 방, 다음으로 더 오래 기다린 방을 우선합니다. 진행 중인 경기나 비공개 초대 방에는 들어가지 않습니다.

성공하면 자리와 대기열 항목을 한 번에 옮긴 뒤 `welcome`과 완전한 `state`를 보냅니다. 결과가 없어서 `reason: "no_open_room"`이 오면 원래 연결과 준비 상태가 유지됩니다. 이 동작에 별도로 플레이어당 분당 20회 제한이 적용됩니다.

## 게임판 동작

현재 상태의 `roomId`와 `round`를 보냅니다. 브라우저는 칸 조작에 `phase`도 넣습니다. 좌표는 왼쪽 위가 원점인 0부터 시작하는 정수입니다. `x`는 오른쪽, `y`는 아래쪽으로 증가합니다. 값이 0이어도 두 필드 모두 필요합니다. 예제의 좌표는 실제 판에 맞게 바꿉니다.

### reveal

```json
{"type":"reveal","roomId":"ABC234","phase":"playing","round":1,"x":0,"y":3}
```

닫힌 칸을 엽니다. 깃발이 있으면 직접 열 수 없고 물음표는 열 수 있습니다. 안전한 빈칸을 열면 연결된 빈칸과 경계 숫자까지 펼쳐집니다. 한 번의 동작으로 여러 칸의 점수를 얻을 수 있습니다. 성공 시 동작한 플레이어의 `lastOpen`이 바뀝니다. 지뢰에는 별도의 [공개 규칙](state.kr.md#지뢰-공개-범위)이 있습니다.

### chord

```json
{"type":"chord","roomId":"ABC234","phase":"playing","round":1,"x":4,"y":7}
```

이미 열린 안전한 칸을 선택합니다. 숫자 칸이면 그 주변에 요청자가 표시한 깃발과 직접 확인한 지뢰의 합이 해당 숫자와 같아야 합니다. 그 외 열 수 있는 닫힌 이웃이 하나 이상 남아 있어야 합니다. 잘못 짚으면 지뢰 하나만 터지고 이 동작으로 안전한 칸 점수를 얻지 않습니다. 빈칸에서는 이미 열린 빈칸도 건너가므로 깃발을 지운 뒤 새 영역까지 펼칠 수 있습니다. 열린 칸을 중복 집계하지 않습니다.

### mark

```json
{"type":"mark","roomId":"ABC234","phase":"playing","round":1,"x":2,"y":5,"state":"flag"}
```

`"flag"`는 깃발, `"question"`은 물음표, `""`는 지우기입니다. 원하는 상태를 직접 지정합니다. 같은 값을 반복해도 변화가 없습니다. 표시는 본인에게만 보입니다. 확인된 지뢰는 서버가 잠그며 클라이언트에서 임의로 지뢰 확인을 설정하거나 해제할 수 없습니다. 누구든 안전한 칸을 열면 해당 칸의 모든 참가자 표시를 제거합니다.

일반 모드에서 지뢰를 밟은 사람은 30점을 잃고 2초간 칸 열기, 주변 펼치기, 표시를 할 수 없습니다. 하드코어에서는 지뢰를 밟으면 탈락합니다. 탈락 후에도 연결된 경기를 관전할 수 있습니다.

## chat

```json
{"type":"chat","roomId":"ABC234","phase":"waiting","round":1,"roster":4,"text":"One more round?"}
```

다인 대전에 연결된 참가자는 탈락 후 관전 중에도 세 단계 모두에서 채팅을 보낼 수 있습니다. 화면에 이전 경기 결과가 남아 있어도 최신 단계와 라운드를 사용합니다. 다시 열린 대기방에서는 현재 `roster`를 보냅니다. 전송에 성공하면 발신자에게 보이는 상태 갱신의 `chat` 배열에 해당 대화가 나타납니다. [본문, 차단, 신고 규칙](moderation.kr.md#방-채팅)을 따릅니다.

## 퇴장과 복귀

### resign

```json
{"type":"resign","roomId":"ABC234","round":1}
```

경기 중인 플레이어가 연결을 유지한 채 기권합니다. 다른 생존자끼리 경기가 계속될 수 있습니다. 연습에서는 라운드가 끝나고 지뢰를 확인한 뒤 다시 연습할 수 있습니다.

### returnWaiting

```json
{"type":"returnWaiting","roomId":"ABC234","phase":"ended","round":1}
```

현재 연결된 참가자 누구나 끝난 다인 대전의 대기방을 다시 열 수 있습니다. 첫 복귀 요청이 게임판을 초기화하고 AI를 제거합니다. 자격이 있는 사람의 자리를 유지하고 준비를 해제합니다. 두 번째 요청이 동시에 들어오면 추가 변경 없이 성공할 수 있습니다. 다음 대기 상태에는 `returnedBy`와 본인의 `lastResult`가 포함될 수 있습니다. 다른 클라이언트는 사용자가 확인할 때까지 결과를 화면에 남겨 둘 수 있습니다. 종료된 비공개 방에 빈자리가 있다면 새 상대가 들어오면서 방이 다시 열릴 수도 있습니다.

### leave

```json
{"type":"leave"}
```

대기방 자리를 명시적으로 반납하거나 현재 경기에서 퇴장합니다. 경기 중인 플레이어는 즉시 기권 처리됩니다. 연습은 명시적으로 나가면 방이 삭제됩니다. 정리에 성공하고 여전히 소켓에 쓸 수 있으면 다음 최종 응답이 옵니다.

```json
{"type":"left"}
```

명시적인 퇴장 뒤에는 자동 재연결하지 않습니다. `leave` 없이 연결이 끊어지면 [재연결 절차](#재연결)를 시작합니다.

### ping

```json
{"type":"ping"}
```

입장 후 애플리케이션 수준의 왕복을 확인할 때는 아래 응답을 기다립니다. 이 메시지와 별개로 WebSocket 제어 핑 및 퐁 프레임도 주고받아야 합니다.

```json
{"type":"pong"}
```

## 오류

```json
{"type":"error","code":"rule","reason":"no_open_room","error":"입장할 수 있는 대기방이 없어요."}
```

`error`는 화면 표시용 문자열이며 주로 한국어입니다. 동작을 결정할 때는 `code`와 선택적인 `reason`을 사용합니다. 사람에게 보이는 문구는 별도로 번역합니다. 전송 중 장애가 발생하면 오류 메시지 없이 연결이 끊길 수 있습니다.

| `code` | 의미와 대응 |
| --- | --- |
| `rule` | 동작 거부, 오래된 확인 정보, 잘못된 본문, 불가능한 칸 조작 또는 허용되지 않은 단계입니다. 일반 동작 오류에서는 연결을 유지합니다. 변화 없는 요청에는 응답이 없을 수 있습니다. |
| `room` | 첫 입장 실패 또는 방이 사라진 경우입니다. 시도를 종료하고 새 요청 전에 초대 코드, 방 접근 권한, 빈자리를 확인합니다. |
| `session` | 세션 무효, 표시값 불일치, 만료, 취소, 게임 접근 제한입니다. 세션을 갱신하고 해당 제재를 표시합니다. |
| `replaced` | 다른 연결이 자리를 가져갔거나 이전 연결이 더 이상 해당 자리를 소유하지 않습니다. 이 탭의 재시도를 중단합니다. |
| `limited` | 잦은 방 이동 등 요청 제한에 걸린 경우입니다. 시도를 끝내고 간격을 둡니다. |
| `retry` | 일시적인 내부 장애가 발생했습니다. 소켓을 초기화하고 재연결 간격을 제한해 다시 시도합니다. |

| `reason` | 상황 |
| --- | --- |
| `no_open_room` | 첫 `join`에서 `mode: "any"`를 사용했다면 `room`이 오고 연결이 종료됩니다. 방 안에서 `any`를 보냈다면 `rule`이 오고 기존 자리가 유지됩니다. |
| `chat_muted` | 채팅 동작에 `rule`이 옵니다. 경기를 계속하면서 개인 세션 정보를 갱신하고 제재 종료 때까지 발송을 막습니다. |

전송 속도 제한으로 종료 코드 `1008`과 `rate limit` 문구가 올 수 있습니다. 입력 속도를 낮춘 뒤 다시 시도합니다. 너무 큰 입력은 일반 애플리케이션 오류 없이 프로토콜 수준에서 연결이 종료될 수 있습니다.

## 재연결

1. 이전 소켓의 콜백을 더 이상 처리하지 않습니다. 마지막으로 확인한 방과 세션 표시값을 유지합니다. 보류 중인 입력을 다른 방이나 계정에 전달하지 않습니다.
2. `welcome`을 받은 후 연결이 끊어졌다면 `mode: "resume"`과 `room`으로 재연결합니다. 복구한 자리는 이전 연결을 무효화합니다. 세션이 바뀌었으면 먼저 세션 정보를 다시 읽습니다.
3. 저장했던 게임판과 이벤트, 채팅 상태를 버리고 새 전체 스냅샷을 기다립니다. 같은 자리로 보여도 새 `welcome`을 기준으로 적용합니다.
4. 서버가 해당 방을 사용할 수 없다고 확인하면 로비로 돌아갑니다. 임의로 새 게임을 만들지 않습니다. 입장 거부, 세션 변경, 자리 교체, 명시적 퇴장에는 무한 재시도하지 않습니다.

연결 해제 유예 시간은 기본 30초이며 `DISCONNECT_GRACE`로 설정합니다. 인스턴스가 응답하지 않으면 60초 자리 유효 시간이 끝난 뒤 유예가 시작될 수 있습니다. 대기방의 자리는 해제될 수 있으며 경기 중인 참가자는 연결 종료로 패배할 수 있습니다. 마지막 생존자도 미접속 상태라면 기한 안에 돌아와야 승리할 수 있습니다. 접속 중인 생존자가 없으면 `abandoned`로 끝날 수 있습니다. 만료와 경기 전환은 서버가 관련 작업을 처리할 때 판단합니다.

기본 브라우저 클라이언트는 첫 상태를 17초간 기다립니다. 재시도 간격은 500밀리초에서 시작해 8초까지 두 배로 늘어나고 240밀리초 미만의 무작위 시간을 더합니다. 확인한 방 ID가 있으면 복구 요청을 보냅니다. 로비에서 열린 방을 검색하는 중에 실패하면 같은 화면에 결과를 표시하고 사용자가 다음 행동을 선택합니다.

## 브라우저 검증

로컬 로비에서 임시 게스트로 들어간 뒤 개발자 콘솔에서 아래 예제를 실행합니다. 별도의 연습 방을 열어 `welcome`과 최초 상태를 확인하고 애플리케이션 핑을 보낸 뒤 명시적으로 나옵니다. 예상 결과는 `[8, 8]`입니다. 전적을 저장하거나 로그인 회원의 소지품을 변경하지 않습니다.

```js
async function checkPractice() {
  const session = await fetch("/api/auth/session", {cache: "no-store"});
  if (!session.ok) throw new Error("session unavailable");
  const {user} = await session.json();
  const sessionMarker = session.headers.get("X-MMS-Session");
  if (!user || user.suspendUntil || !sessionMarker) throw new Error("sign in first");

  return new Promise((resolve, reject) => {
    const url = new URL("/ws", location.origin);
    url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
    const socket = new WebSocket(url);
    const send = action => socket.send(JSON.stringify(action));
    let room, size, leaving = false;
    const timer = setTimeout(() => fail("timed out"), 17000);
    function fail(message) {
      clearTimeout(timer);
      socket.onclose = null;
      socket.close();
      reject(new Error(message));
    }
    socket.onopen = () => send({
      type: "join", mode: "practice", gameMode: "normal",
      capacity: 1, level: "easy", sessionMarker
    });
    socket.onmessage = event => {
      const frame = JSON.parse(event.data);
      if (frame.type === "error") return fail(frame.code);
      if (frame.type === "welcome") room = frame.roomId;
      if (frame.type === "state" && !size) {
        const s = frame.state;
        if (!room || s.roomId !== room || s.phase !== "playing" ||
            s.mode !== "practice" || s.delta) return fail("unexpected state");
        size = [s.width, s.height];
        send({type: "ping"});
      }
      if (frame.type === "pong" && size && !leaving) {
        leaving = true;
        send({type: "leave"});
      }
      if (frame.type === "left" && leaving) {
        clearTimeout(timer);
        socket.onclose = null;
        socket.close();
        resolve(size);
      }
    };
    socket.onclose = () => fail("closed before left");
  });
}

await checkPractice();
```

## 구현과 테스트

- [업그레이드, 입력 제한과 발송 프레임](../../internal/transport/ws.go), [소켓 시나리오](../../internal/transport/ws_test.go)
- [입장, 대기열과 트랜잭션](../../internal/game/manager.go), [열린 방 선택](../../internal/game/open.go), [선택 테스트](../../internal/game/open_test.go)
- [준비와 게임 동작](../../internal/game/room.go), [방장 설정](../../internal/game/waiting.go), [AI 동의](../../internal/game/bots.go), [대기방 테스트](../../internal/game/waiting_test.go)
- [브라우저 연결 관리](../../web/app.js), [방 동작](../../web/game.js), [방 채팅](../../web/chat.js)
