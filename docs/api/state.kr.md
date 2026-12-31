# 게임 상태 읽기

[API 목차](README.kr.md) · [English](state.md) · **한국어** · [WebSocket 동작](websocket.kr.md) · [채팅](moderation.kr.md) · [전적](profile.kr.md)

서버는 연결된 플레이어마다 그 사람에게 공개할 상태를 따로 만듭니다. `state` 메시지는 특정 순번에서 볼 수 있는 최신 방 상태입니다. 대부분의 필드는 매번 전체가 전달됩니다. **`delta`는 열린 칸과 개인 표시에만 적용합니다. `partialPlayers`는 참가자 정보의 부분 갱신에, `keepEvents`는 이벤트를 재사용할 때 씁니다. `keepChat`은 보이던 채팅의 재사용을 지정합니다.** 플레이어 간에는 로컬에 저장한 상태를 공유하지 않습니다.

[예제](#전체-프레임) · [방](#방-필드) · [참가자](#player) · [칸](#공개된-칸과-개인-표시) · [변경분 예제](#갱신-적용) · [시간](#시간과-점수) · [결과](#결과) · [이벤트](#이벤트와-채팅)

## 전체 프레임

다음은 2인 비공개 하드코어 대전에 첫 회원이 들어온 직후의 예입니다. 최상위 객체에는 `type`과 `state`가 있습니다. 아래에서 별도 언급이 없으면 **`state` 내부** 필드를 설명합니다.

```json
{
  "type":"state",
  "state":{
    "gameMode":"hardcore","capacity":2,"level":"normal",
    "cellBonus":1,"scoreRate":10,"settingsVersion":0,"hostId":"p1",
    "seq":1,"roomId":"ABC234","roster":1,"mode":"create","phase":"waiting","round":0,
    "width":12,"height":12,"mineCount":25,
    "players":[{
      "avatar":{"hat":"","glasses":""},"id":"p1","name":"Host","guest":false,
      "score":0,"combo":0,"connected":true,"ready":false,"openedSafe":0,"safeClicks":0
    }],
    "revealed":[],"marks":[],"revealedSafe":0,"safeTotal":119,
    "scorePool":0,"idleMsLeft":0,"idleMs":8000,"elapsedMs":0,
    "events":[{"atUnixMs":1798694281910,"type":"join","playerId":"p1","message":"Host 님이 입장했어요."}],
    "chat":[]
  }
}
```

[welcome](websocket.kr.md#welcome)에서 받은 `playerId`로 본인을 찾습니다. 배열 순서와 표시 이름만으로는 구별할 수 없습니다. 제재, 코인 잔액, 저장한 코디, 계정 ID는 공유되는 참가자 객체에 포함되지 않습니다.

## 방 필드

첫 번째 표의 필드는 항상 있습니다. `gameMode`, `capacity`, `level`과 점수 규칙은 상태 객체의 최상위에 있습니다. 대기방 설정을 바꾸는 중첩 객체 `settings`는 요청에만 있습니다.

| 필드 | 자료형 | 의미 |
| --- | --- | --- |
| `roomId` | 문자열 | 여섯 글자 방 코드입니다. 저장한 상태를 현재 연결과 사용자 단위로 구분합니다. |
| `seq` | 정수 | 방 갱신 순번입니다. 중간 번호가 빠질 수 있습니다. 동작 하나나 여러 변경이 한꺼번에 반영되어 증가합니다. 연결 유지로 저장소가 갱신되어도 이 값은 그대로일 수 있습니다. |
| `roster` | 정수 | 인원 구성과 동의 상태의 버전입니다. 인원수가 그대로여도 AI 투표와 설정에는 최신 값을 사용합니다. |
| `settingsVersion` | 정수 | 대기방 설정 및 준비에 쓰는 버전입니다. 대기방 밖에서는 0이 전달됩니다. 복귀할 때마다 다시 읽습니다. |
| `mode` | 문자열 | 공개 대전은 `quick`, 초대 대전은 `create`, 혼자 연습은 `practice`입니다. |
| `phase` | 문자열 | `waiting`은 카운트다운을 포함하고 `playing`은 탈락자의 관전을 포함합니다. `ended`에는 결과가 포함됩니다. |
| `round` | 정수 | 다인 대기방에서 0으로 시작하고 경기 시작 시 증가합니다. 연습은 1부터 시작합니다. |
| `gameMode` | 문자열 | `normal` 또는 `hardcore`입니다. |
| `capacity` | 정수 | 연습은 1, 대전은 2에서 4까지입니다. |
| `level` | 문자열 | `easy`, `normal`, `hard`, `expert`, `giant`, `mega`입니다. |
| `width`, `height` | 정수 | 현재 게임판 크기입니다. 좌표 인덱스가 가로 크기에 의존하므로 진행 중인 판의 가로세로를 바꾸지 않습니다. |
| `mineCount`, `safeTotal` | 정수 | 지뢰 수와 전체 안전한 칸 수입니다. `safeTotal = width × height − mineCount`입니다. |
| `revealedSafe` | 정수 | 중립 칸을 포함해 지금까지 열린 공용 안전 칸 수입니다. 개인이 확인한 지뢰는 이 값에 더하지 않습니다. |
| `players` | 배열 | 연결이 끊긴 사람, AI, 탈락자를 포함한 [사용 중인 자리](#player)입니다. `partialPlayers`가 있으면 변경된 자리만 들어옵니다. |
| `revealed`, `marks` | 배열 | 현재 보이는 [칸 정보](#공개된-칸과-개인-표시)입니다. 각각 비어 있을 수 있습니다. 교체 전에 `delta`를 확인합니다. |
| `cellBonus`, `scoreRate`, `scorePool` | 숫자 | 현재 [점수 규칙](#시간과-점수)과 상태를 생성한 시점의 공용 보너스입니다. |
| `idleMs`, `idleMsLeft`, `elapsedMs` | 정수 | 설정한 자동 오픈 간격, 다음 자동 오픈까지 남은 시간, 라운드 경과 시간입니다. 모두 밀리초 단위입니다. |
| `events` | 배열 | 최근 [볼 수 있는 이벤트](#이벤트와-채팅)입니다. 목록을 교체하기 전에 `keepEvents`를 확인합니다. |

### 선택적 방 필드

| 필드 | 값이 있을 때 | 없을 때 |
| --- | --- | --- |
| `hostId` | 대기방을 편집할 수 있는 현재 연결된 방장입니다. | 현재 대기방 방장 정보가 없습니다. |
| `returnedBy` | 직전 경기 후 방을 다시 연 자리입니다. 채팅 전송 시 최신 참가자 버전을 사용합니다. | 이전 그룹이 복귀한 상태로 처리하지 않습니다. |
| `countdownMsLeft` | 서버가 시작할 수 있을 때까지 1밀리초부터 3,000밀리초까지 남아 있습니다. 단계는 아직 `waiting`입니다. | 화면에 표시할 카운트다운이 없습니다. |
| `lastResult` | 대기방에서 본인에게만 주는 `outcome`, `score` 및 선택적인 `coinsEarned`가 든 정산 정보입니다. | 표시할 이전 결과가 없습니다. |
| `coinsEarned` | 종료된 게임판에서 본인에게 지급된 양수 코인 수량입니다. | 이 필드로 안내되는 지급액이 없습니다. 총 잔액은 [전적](profile.kr.md)에서 확인합니다. |
| `delta` | true이면 현재 연결과 라운드의 이전 판에 변경분을 적용합니다. | 이 메시지의 두 배열로 판을 다시 구성합니다. |
| `revealedData` | [열린 칸 묶음](#열린-칸-묶음)을 풀어 `revealed`로 사용합니다. | `revealed` 배열을 그대로 읽습니다. |
| `partialPlayers` | 목록에 있는 자리만 `id`로 찾아 원래 위치에서 교체합니다. 빈 목록이면 모두 유지합니다. | 서버 순서대로 전체 목록을 교체합니다. |
| `keepEvents` | 직전 화면에 보이던 이벤트 목록 끝에서 1–12건을 유지하고 `events`를 이어 붙입니다. | `events`가 비어 있어도 목록 전체를 교체합니다. |
| `actionPoints`, `scoreLimit` | 현재 다인 일반전의 행동당 기본점수와 공용 대기 보너스 상한입니다. | 행동당 기본점수와 명시적 보너스 상한이 없습니다. 전달된 규칙을 적용합니다. |
| `stunMsLeft` | 일반 모드에서 지뢰를 밟아 회복 중인 본인에게만 1밀리초부터 2,000밀리초까지 전달됩니다. | 이번 상태에는 행동 불능이 없습니다. |
| `result` | 공유 [최종 결과](#결과)입니다. | 현재 단계에는 공유 결과가 없습니다. |
| `practiceVersion` | [연결을 끊은 연습판을 복구](websocket.kr.md#연습-화면을-숨겼을-때)할 때 쓰는 양의 정수입니다. 같은 연결에서 칸을 조작해도 유지됩니다. | 진행 중인 연습의 연결을 유지합니다. |
| `soloResult` | true이면 혼자 보는 결과 화면을 [숨기거나](websocket.kr.md#혼자-보는-결과-화면을-숨겼을-때) [입력 없이 열어 두면](websocket.kr.md#입력-없이-열어-둔-결과-화면) 연결을 끊고 `resultSeq`로 복귀할 수 있습니다. | 결과 화면의 연결을 유지합니다. |
| `chat` | 현재 본인이 볼 수 있는 대화 순서입니다. `[]`이면 대화를 지웁니다. 교체 전에 `keepChat`을 확인합니다. | 이 연결에서 보이던 대화를 유지합니다. 연습에서는 비워 둡니다. |
| `keepChat` | 마지막으로 보이던 대화의 끝에서 이 수만큼 남기고 `chat`을 이어 붙입니다. | `chat`이 있으면 전체 대화를 그 배열로 교체합니다. |

## Player

칸 하나를 안전하게 연 뒤 지뢰를 밟은 참가자는 다음과 같이 보일 수 있습니다.

```json
{
  "avatar":{"hat":"","glasses":""},
  "id":"p1","name":"DocOne","guest":false,
  "score":-19,"combo":0,"connected":true,"ready":false,
  "mineHits":1,"openedSafe":1,"safeClicks":1,
  "lastOpen":{"seq":11,"index":0}
}
```

| 필드 | 의미 |
| --- | --- |
| `id` | 현재 참가자가 자리를 점유하는 동안 유지됩니다. `p1`, `p2`, `p3`, `p4` 중 하나입니다. |
| `name`, `guest` | 표시 이름과 게스트 여부입니다. 이름은 중복될 수 있습니다. 사용자가 입력한 내용은 텍스트로 출력합니다. |
| `avatar` | 공개되는 착용 [Avatar](inventory.kr.md#avatar)입니다. 로봇 고양이는 `bot`으로 구별합니다. AI의 코디는 `hat`과 `glasses`가 모두 빈 문자열인 기본 객체입니다. |
| `score`, `combo` | 음수도 가능한 현재 점수와 연속 안전 동작 수입니다. 횟수가 더 올라가도 배율에는 상한이 있습니다. |
| `connected`, `ready` | 현재 연결 및 준비 여부입니다. 경기가 시작되면 준비는 초기화됩니다. |
| `openedSafe` | 이 사람이 연 안전한 칸 수입니다. 한 번에 여러 칸이 펼쳐지면 1보다 크게 증가할 수 있습니다. |
| `safeClicks` | 성공한 칸 열기와 주변 펼치기 횟수입니다. 펼쳐진 크기와 관계없이 동작 한 번에 1입니다. |
| `bot`, `botReady` | 각각 AI 자리와 사람의 AI 동의를 나타내는 선택적인 true 값입니다. 생략되면 false입니다. |
| `botLevel` | AI 난이도나 사람이 투표한 제안입니다. `botReady: true`인데 난이도가 생략되면 자동입니다. 실제 AI의 난이도는 1단계부터 10단계까지입니다. |
| `mineHits` | 공개되는 지뢰를 밟은 횟수입니다. 없으면 0입니다. 하드코어에서 지뢰로 탈락한 경우도 포함합니다. |
| `eliminated` | 선택적으로 `mine`, `resign`, `disconnect` 중 하나입니다. 탈락 후에도 연결된 채 관전할 수 있습니다. |
| `outcome` | 정산 후 선택적으로 `win`, `loss`, `draw`, `abandoned` 중 하나입니다. |
| `lastOpen` | 가장 최근에 성공한 동작의 `{seq, index}`입니다. `index`는 주변 펼치기의 중심을 포함해 실제 누른 칸입니다. |
| `graceMsLeft` | 재연결 자격이 있는 미접속 자리의 남은 유예 시간입니다. 명시적으로 나갔거나 탈락한 참가자에게는 표시하지 않습니다. |

4인 대전에서는 1등이 아니어도 코인을 받을 수 있습니다. 본인의 정산 정보에서 `outcome`과 별도로 `coinsEarned`를 확인합니다.

## 공개된 칸과 개인 표시

`x`와 `y`는 0부터 시작합니다. `index = y * width + x`로 칸 인덱스를 계산합니다. 좌표로 되돌릴 때는 `x = index % width`와 `y = Math.floor(index / width)`를 사용합니다. 계산할 때마다 방에 저장된 크기를 기준으로 합니다.

| 배열 | 항목 | 해석 |
| --- | --- | --- |
| `revealed` | `{x, y, value, openedBy?}` | `value`가 −1이면 지뢰, 0부터 8까지면 열린 안전 칸입니다. 0은 빈칸입니다. |
| `marks` | `{x, y, state}` | 덮인 칸의 개인 `flag` 또는 `question`입니다. 변경분의 빈 문자열은 기존 표시를 삭제합니다. |

- `openedBy: "start"`는 보호된 시작 영역입니다. 서버가 `(floor(width / 2), floor(height / 2))`를 중심으로 안전한 3×3 영역에서 연결된 빈칸까지 펼칩니다. 안전한 다음 수가 최소 하나는 남습니다.
- `openedBy: "auto"`는 하드코어에서 아무도 열지 않았을 때의 중립 오픈입니다. 안전한 칸 하나를 열고 그 자리의 깃발도 지울 수 있습니다. 특정 참가자에게 점수를 주지 않습니다.
- 안전한 칸의 자리 ID는 이번 라운드에 그 칸을 연 사람입니다. 지뢰의 자리 ID는 현재 사용자가 직접 밟았다는 뜻입니다. 종료 후 공개되는 다른 지뢰에는 소유자가 없습니다.
- 변경분을 모두 적용한 후 `revealed`와 `marks`에 없는 칸은 표시 없이 덮여 있습니다. 깃발은 플레이어의 추측입니다. 지뢰가 확정된 상태와 구분합니다.

### 열린 칸 묶음

입장할 때 `compactCells: true`를 요청한 연결에서는 `revealedData`가 큰 칸 목록을 담을 수 있습니다. 이때 `revealed`는 빈 배열입니다. `revealedData`가 없으면 평소처럼 `revealed`를 읽습니다. 전체 판과 경기 중 변경분 모두 이 방식을 쓸 수 있습니다. 대기방과 결과판 재사용 프레임에서는 생략됩니다.

표준 Base64를 풀면 한 칸당 세 바이트입니다. 차례로 `x`, `y`, 소유자와 칸 값을 합친 바이트입니다. 상위 4비트는 0부터 6까지 차례로 소유자 없음, `start`, `auto`, `p1`, `p2`, `p3`, `p4`입니다. 하위 4비트에서 1을 빼면 칸 값이 됩니다. 지뢰는 −1이며 본인이 밟은 지뢰에는 본인 자리 ID가 있습니다. 소유자가 없는 지뢰는 종료 후에만 보입니다.

예를 들어 `AAARAQAy`는 `(0,0)`의 시작 빈칸과 `(1,0)`에서 `p1`이 연 숫자 1입니다. 칸은 `y * width + x` 순서로 중복 없이 옵니다. 문자열 길이는 칸당 4자이며 판 전체에서 최대 40,000자입니다. 전체 묶음을 검증한 뒤 기존 칸 갱신 규칙을 적용합니다. 해석에 실패하면 이 프레임을 버립니다. 기본 브라우저는 해당 페이지에서 이 옵션을 끄고 다시 연결해 전체 판을 받습니다.

### 지뢰 공개 범위

| 정보 | 지뢰를 밟은 본인 | 진행 중 다른 참가자 |
| --- | --- | --- |
| 칸 | `revealed`에 `value: -1`과 자신의 `openedBy`가 들어옵니다. | 이 지뢰로 인한 칸 변화가 없습니다. 본인이 표시한 내용도 유지됩니다. |
| 일반 모드 감점 | 30점 차감과 콤보 초기화가 적용됩니다. 개인 `hit` 이벤트와 최대 2초의 `stunMsLeft`가 있습니다. | 공개 점수와 지뢰 횟수가 바뀝니다. 개인 이벤트와 타이머는 없습니다. |
| 하드코어 | `mine`으로 탈락합니다. 다른 생존자끼리 경기를 이어갈 수 있습니다. | 공개 탈락 정보 또는 최종 결과가 보입니다. |
| 밟는 동작 | 본인이 밟아 새로 보인 지뢰를 사용합니다. | 상대방의 고양이만 반응시킵니다. 상대를 지뢰 칸에 표시하지 않습니다. |

두 규칙 모두 지뢰를 밟으면 이전 `lastOpen`을 유지합니다. 경기가 끝나면 밟지 않은 지뢰까지 **모든 지뢰**를 최종 판에 공개합니다. 열지 않은 안전한 칸은 덮여 있습니다. 종료된 게임판에서 다른 플레이어가 어떤 지뢰를 밟았는지 알 수 없습니다.

### 안전한 칸을 밟는 동작

갱신 한 번에 참가자당 한 번까지만 움직입니다. `previous.seq < player.lastOpen.seq <= current.seq` 범위인지 확인합니다. JavaScript에서는 두 비교식을 따로 작성합니다. 같은 갱신에 지뢰 횟수 증가가 있으면 안전한 칸을 밟는 동작보다 우선합니다. 재연결, 새 방, 새 라운드에서는 예전 동작을 재생하지 않습니다. 브라우저는 문서가 숨겨져 있거나 동작 줄이기가 설정된 경우에도 효과를 건너뜁니다. 애니메이션이 끝날 때까지 상태 적용을 미루지 않습니다.

## 갱신 적용

새 연결·방·라운드의 첫 경기 상태에는 그 사용자가 **볼 수 있는** 판 전체가 옵니다. 입장할 때 `boardDeltas: true`를 보낸 클라이언트는 모든 크기의 판에서 이후 경기 상태를 `delta: true`로 받습니다. 이 옵션이 없으면 1,024칸 이상에서만 부분 갱신합니다. 대기 프레임과 첫 종료 프레임은 항상 보이는 판 전체를 포함합니다. `resultDeltas: true`를 요청했다면 같은 연결·라운드·참가자 구성에서 그 뒤에 오는 종료 프레임은 `delta: true`, `revealed: []`, `marks: []`로 결과판을 유지할 수 있습니다. 점수·플레이어·이벤트·채팅은 평소대로 갱신합니다. 항상 실제 플래그를 기준으로 처리합니다.

1. `welcome`을 받을 때마다 상태를 처리할 새 객체를 만듭니다. 방 코드가 같아도 사용자가 바뀌면 새 기준 상태가 필요합니다.
2. 전체 판이면 두 칸 맵을 모두 비웁니다. 변경분이면 새로 보이는 칸만 추가하고 나열된 표시만 변경합니다. 빈 변경 배열은 게임판 변화가 없다는 뜻입니다. 표시된 칸이 열리면 같은 프레임에 표시 삭제와 칸 열기가 함께 올 수 있습니다.
3. 다인 대전에 새로 연결하면 본인에게 보이는 전체 대화를 받습니다. `chat`이 생략되면 유지합니다. `keepChat`이 있으면 이전 대화의 끝에서 1개에서 29개까지 지정된 수만큼 남기고 비어 있지 않은 `chat` 배열을 붙입니다. 그 외에는 `[]`을 포함해 전달된 배열로 교체합니다.
4. 이전 이벤트 목록 끝에서 `keepEvents` 수만큼만 남기고 `events`를 붙입니다. 생략하면 0건을 남깁니다.
5. `partialPlayers: true`이면 목록에 있는 참가자의 외형과 나머지 정보를 통째로 바꿉니다. 빠진 선택 필드는 지우고 목록에 없는 자리는 유지합니다. 이 표시가 없으면 `players`로 명단 전체를 교체합니다. 타이머와 나머지 정보는 매번 새 값으로 바꿉니다. 행동 불능이나 결과 등 선택적인 필드가 사라질 수 있습니다.
6. 기준 상태를 잃었으면 재연결해 전체 판을 받습니다. 서버가 실제 전달한 상태 사이의 변경을 계산하므로 `seq`의 번호가 건너뛰는 것은 정상입니다. 순번을 지정해 재생을 요청하는 기능은 없습니다.

다음 JavaScript 예제는 메모리에서 계속 갱신하는 맵을 반환합니다. `welcome`마다 새로 만들고 `frame.state` 내부 객체만 전달합니다. 반환값의 `state`는 원본 스냅샷이며 `opened`, `marks`, `players`, `events`, `chat`은 변경을 모두 적용한 상태입니다. 테스트에서 이전 시점의 상태를 보관하려면 먼저 맵을 복사합니다.

```js
function createRoomView() {
  const opened = new Map();
  const marks = new Map();
  let previous, players = [], chat = [], events = [];

  return function apply(s) {
    if (previous && previous.roomId !== s.roomId) {
      throw new Error("reset the view on welcome");
    }
    if (previous && s.seq <= previous.seq) return;
    const raw = s;
    if (s.revealedData !== undefined) {
      s = {...s};
      if (!unpackReveals(s)) throw new Error("invalid cell batch");
    }
    if (s.delta) {
      const final = s.phase === "ended" && previous?.roster === s.roster &&
        previous?.revealedSafe === s.revealedSafe &&
        s.revealed.length === 0 && s.marks.length === 0;
      if (!previous || previous.phase !== s.phase || (s.phase !== "playing" && !final) ||
          previous.round !== s.round || previous.width !== s.width ||
          previous.height !== s.height || previous.mineCount !== s.mineCount) {
        throw new Error("missing board baseline");
      }
    } else {
      opened.clear();
      marks.clear();
    }
    const index = cell => cell.y * s.width + cell.x;
    for (const cell of s.revealed) opened.set(index(cell), cell);
    for (const mark of s.marks) {
      if (mark.state === "") marks.delete(index(mark));
      else marks.set(index(mark), mark.state);
    }
    if (s.partialPlayers) {
      if (s.phase !== "playing" || previous?.phase !== "playing" ||
          previous.round !== s.round || previous.roster !== s.roster) {
        throw new Error("missing player baseline");
      }
      const changed = new Map(s.players.map(p => [p.id, p]));
      if (changed.size !== s.players.length ||
          s.players.some(p => !players.some(old => old.id === p.id))) {
        throw new Error("invalid seat update");
      }
      players = players.map(p => changed.get(p.id) ?? p);
    } else {
      players = s.players;
    }
    const keep = s.keepEvents ?? 0;
    if (keep && (s.phase !== "playing" || previous?.phase !== "playing" ||
        previous.round !== s.round || !Number.isInteger(keep) || keep < 1 ||
        keep > events.length || keep + s.events.length > 12)) {
      throw new Error("missing event baseline");
    }
    events = keep ? events.slice(-keep).concat(s.events) : s.events;
    if (s.keepChat !== undefined) {
      const n = s.keepChat;
      if (!previous || previous.phase !== s.phase || previous.round !== s.round ||
          previous.roster !== s.roster || !Number.isInteger(n) || n < 1 ||
          n > chat.length || !Array.isArray(s.chat) || !s.chat.length ||
          n + s.chat.length > 30 || s.chat[0].id <= chat.at(-1).id) {
        throw new Error("missing chat baseline");
      }
      chat = chat.slice(-n).concat(s.chat);
    } else if (Array.isArray(s.chat)) {
      chat = s.chat;
    }
    previous = s;
    return {state: raw, opened, marks, players, events, chat};
  };
}

function unpackReveals(state) {
  const {revealedData:data,width,height,phase} = state;
  if (!Array.isArray(state.revealed) || state.revealed.length ||
      !(phase === "playing" || phase === "ended" && !state.delta) ||
      ![width,height].every(n=>Number.isInteger(n) && n >= 4 && n <= 100) ||
      typeof data !== "string" || !data.length || data.length % 4 || data.length > 4*width*height) return false;
  let bytes;
  try { bytes = atob(data); } catch { return false; }
  if (bytes.length*4 !== data.length*3) return false;
  const owners = ["","start","auto","p1","p2","p3","p4"];
  const cells = [];
  let previous = -1;
  for (let i=0; i<bytes.length; i+=3) {
    const x = bytes.charCodeAt(i), y = bytes.charCodeAt(i+1), tag = bytes.charCodeAt(i+2);
    const index = y*width+x, value = (tag & 15)-1, owner = tag >> 4;
    if (x >= width || y >= height || index <= previous || value > 8 || owner >= owners.length) return false;
    if (!owner && (value !== -1 || phase !== "ended")) return false;
    if (value === -1 && (owner === 1 || owner === 2)) return false;
    const openedBy = owners[owner];
    cells.push(openedBy ? {x,y,value,openedBy} : {x,y,value});
    previous = index;
  }
  state.revealed = cells;
  delete state.revealedData;
  return true;
}
```

### 변경 예제

다음 표는 100×100 일반전에서 `(0, 0)` 칸의 연속 갱신을 보여 줍니다. 처음에는 깃발도 없고 열린 적도 없는 칸입니다.

| 갱신 | `delta` | `marks` 변화 | `revealed` 변화 | 적용 후 |
| --- | --- | --- | --- | --- |
| 첫 경기 상태 | 없음 | `[]` | 시작 영역 | 덮여 있음 |
| 표시 | true | `{x:0,y:0,state:"flag"}` | `[]` | 깃발 |
| 표시 변경 | true | `{x:0,y:0,state:"question"}` | `[]` | 물음표 |
| 안전한 칸 열기 | true | `{x:0,y:0,state:""}` | `{x:0,y:0,value:1,openedBy:"p1"}` | 숫자 1, 표시 없음 |
| 채팅 수신 | true | `[]` | `[]` | 숫자 1, 대화 교체 |
| 라운드 종료 | 없음 | 남은 개인 표시 전체 | 공개된 안전 칸 전체와 모든 지뢰 | 종료 프레임으로 재구성 |

상대는 중간에 붙인 두 표시를 보지 못합니다. 안전한 칸이 열린 것은 보입니다. 게임판 갱신과 독립적으로 채팅이 바뀌지 않으면 배열이 생략될 수 있습니다.

## 시간과 점수

동작별 지급 점수와 반올림, 각 동작의 영향은 [점수 계산식과 예시](../architecture/scoring.kr.md)에서 확인하세요.

스냅샷을 받은 시점부터 단조 증가하는 로컬 시계로 중간값을 추정합니다. 갱신을 받으면 추정을 다시 시작합니다. 다음 기한이나 보이는 변화가 생기기 전까지 서버 메시지가 없을 수 있습니다. 화면의 카운트다운이 0에 도달하는 것만으로 동작이 허용되지는 않습니다.

| 값 | 클라이언트 추정 |
| --- | --- |
| `elapsedMs` | 경기 전에는 0입니다. 진행 중에만 로컬 경과 시간을 더합니다. 정산 후에는 서버의 시간을 유지합니다. |
| `countdownMsLeft`, `graceMsLeft`, `stunMsLeft` | 로컬에서 지난 밀리초를 빼되 0 아래로 내리지 않습니다. 새 스냅샷에서 취소되거나 바뀌면 그대로 따릅니다. |
| `idleMsLeft` | 진행 중 `idleMs > 0`일 때 의미가 있습니다. 연결 종료 판정 대기 중에는 다음 자동 오픈이 미뤄질 수 있습니다. |
| `scorePool` | 진행 중이면 `scoreRate × 스냅샷 이후 경과 초`를 더합니다. 양수 `scoreLimit` 또는 설정된 자동 오픈 간격에 맞게 상한을 둡니다. 경기 중이 아니면 0을 표시합니다. |

서버가 안전하게 여는 동작마다 실제 점수를 계산합니다. `n`은 새로 열린 안전 칸 수, `C`는 누르기 **직전**의 콤보, `F = min(1.5, 1 + C × 0.1)`입니다. 획득 점수와 합산 점수를 각각 소수 첫째 자리까지 반올림합니다. 정확히 중간이면 0에서 멀어지는 방향으로 반올림합니다.

| 상태의 규칙 | 반올림 전 획득 점수 |
| --- | --- |
| `actionPoints` 있음 | `n × cellBonus + actionPoints × F + scorePool` |
| `actionPoints` 없음 | `n × cellBonus + scorePool × F` |

현재 기본 일반 대전에서는 `actionPoints = 10`, `cellBonus = 1`, `scoreRate = 0.5`, `scoreLimit = 4`입니다. 8초 기다린 뒤 처음으로 한 칸을 열면 15점입니다. 콤보 5에서 기다리지 않고 한 칸을 열면 16점입니다. 성공하면 본인 콤보를 올리고 다른 참가자 콤보와 공용 보너스를 초기화합니다. 깃발, 채팅, 지뢰를 밟는 동작은 이 보너스를 가져가지 않습니다.

하드코어에서 공용 보너스는 기본 8초의 자동 오픈 기한까지 초당 10점씩 쌓입니다. 중립 자동 오픈은 보너스와 모든 콤보를 초기화합니다. 연습에서는 시간에 따른 증가와 자동 오픈을 비활성화합니다. 새 대기방은 실제 라운드 규칙이 선택되기 전에 설정한 기본 점수 증가율이 표시될 수 있습니다. 오래된 라운드를 복구하면 예전 규칙이 유지될 수 있습니다. 경기 단계에서 전달된 값을 읽습니다.

## 결과

최종 게임판에 결과가 있습니다. `reason`과 `message`는 필수이며 `winnerId`, `loserId`, `tiedIds`는 상황에 따라 포함됩니다. 각자의 결과 카드에는 참가자별 `outcome`을 사용합니다. `loserId` 하나만으로 모든 패자를 나타낼 수는 없습니다.

```json
{"winnerId":"p2","loserId":"p1","reason":"resign","message":"DocOne 님이 기권했어요."}
```

| `reason` | 의미 |
| --- | --- |
| `score` | 안전한 칸을 모두 열었고 생존자 중 가장 점수가 높은 사람이 이겼습니다. |
| `draw` | 생존자 중 최고 점수인 사람들이 공동 1위입니다. 점수가 낮은 사람은 패배합니다. `tiedIds`를 참고합니다. |
| `clear` | 연습판을 완료했습니다. |
| `mine`, `resign`, `disconnect` | 탈락으로 경기가 결정됐습니다. 연습에서는 승자 없이 패자가 있을 수 있습니다. |
| `bots` | 사람이 모두 탈락하고 AI가 여러 명 남아 현재 점수로 순위를 정했습니다. 최고점이 같으면 `draw`가 될 수 있습니다. |
| `abandoned` | 기한 내 돌아온 생존자가 없습니다. 전적이나 코인 지급이 없습니다. |

`waiting`으로 복귀하면 `result`, `revealed` 내용과 이전 라운드의 집계를 비웁니다. 갱신이 곧바로 대기방으로 건너뛰어도 `lastResult`에 본인의 정산 결과가 남을 수 있습니다. 새 라운드가 시작되면 제거됩니다. [전적](profile.kr.md#최근-경기)에서 저장되는 개인별 사유와 [코인 지급 대상](profile.kr.md#경기-집계-기준)을 확인하세요.

## 이벤트와 채팅

복원한 목록에는 방의 최근 이벤트 중 해당 사용자에게 보이는 항목이 최대 12개 있습니다. 각 행에는 `atUnixMs`, `type`, `message`가 있으며 `playerId`, `tiles`, `points`는 생략될 수 있습니다. 이름과 문구는 화면 표시용입니다. 이벤트 문구가 한국어일 수 있습니다. 게임 로직에는 구조화된 필드를 사용합니다.

`eventDeltas: true`로 입장하면 경기 중 `delta`와 독립적으로 `keepEvents`를 받을 수 있습니다. 직전 목록이 A, B, C일 때 `keepEvents: 2`와 새 이벤트 D를 받으면 B, C, D를 표시합니다. 같은 유지 개수와 빈 배열을 받으면 B, C만 남습니다. 유지 개수가 없으면 배열 전체로 교체합니다. 서버는 해당 사용자에게 직전에 전달한 목록과 현재 공개 가능한 목록을 비교합니다. 비공개 지뢰 피격으로 상대방 화면에는 새 이벤트가 추가되지 않은 채 오래된 항목만 밀려날 수 있습니다. 새 소켓, 방, 라운드의 첫 상태와 경기 외 단계에는 항상 전체 목록이 옵니다.

| 종류 | 용도 |
| --- | --- |
| `join`, `leave`, `disconnect`, `reconnect` | 입장과 연결 상태 변경입니다. `disconnect`는 유예 후 탈락을 나타낼 수도 있습니다. |
| `ready`, `unready`, `start` | 대기방 준비와 중립 시작 영역입니다. 시작 항목에는 `tiles`가 있을 수 있습니다. |
| `reveal`, `chord` | 성공한 동작과 칸 수, 0이 아닌 획득 점수입니다. |
| `auto` | 시간 규칙으로 안전한 중립 칸 하나를 열었습니다. |
| `hit` | 해당 참가자에게만 보이는 일반 모드 지뢰 감점입니다. 음수 `points`가 있습니다. |
| `mine`, `resign`, `end` | 탈락 또는 정산입니다. 마지막 탈락이 바로 `end`로 이어질 수 있습니다. |

`chat`과 `events`는 별개입니다. 채팅 한 행에는 정수 `id`, 유닉스 밀리초 단위 발송 시각 `sentAt`, `playerId`, `name`, `text`가 있습니다. 차단과 신고에는 `id`와 `roomId`를 함께 사용합니다. 만료, 퇴장, 관리자 조치, 차단으로 이전 행이 사라질 수 있으므로 복원한 전체 목록을 반영합니다. [채팅 공개 범위와 보관](moderation.kr.md#방-채팅)을 참고하세요.

`chatDeltas: true`를 요청했고 1번부터 30번까지 있던 대화가 2번부터 31번으로 바뀌면 `keepChat: 29`와 31번 한 줄만 받을 수 있습니다. **본인에게 보이던** 대화의 끝에서만 행을 가져옵니다. 합친 목록은 최대 30개입니다. 중간 행이 차단되거나 삭제되면 보통 전체를 교체합니다. 대기 중, 게임 중, 종료 후 모두 `keepChat`을 확인하세요. 연결, 방, 단계, 라운드, 명단이 바뀐 경우 이어 붙이기를 거부합니다.

## 구현과 테스트

- [공개 자료형](../../internal/game/types.go), [사용자별 상태](../../internal/game/snapshot.go), [게임판 변경 추적](../../internal/game/watch.go), [브라우저 렌더링](../../web/board.js)
- [게임판 생성과 펼치기](../../internal/game/board.go), [방 상태 전환](../../internal/game/room.go), [점수 계산](../../internal/game/scoring.go), [정산](../../internal/game/coins.go)
- [위치 비공개 테스트](../../internal/game/board_steps_test.go), [점수 테스트](../../internal/game/scoring_test.go), [코인 테스트](../../internal/game/coins_test.go), [전송 계층 테스트](../../internal/transport/ws_test.go)
- [4 × 4 판 예제](../architecture/board.kr.md#세-사람이-본-같은-숫자)에서 동일한 숫자를 두 사람이 다르게 펼칠 때 세 화면을 비교합니다.
