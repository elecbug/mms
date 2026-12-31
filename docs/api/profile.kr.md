# 프로필과 경기 통계

[API 목차](README.kr.md) · [English](profile.md) · **한국어** · [계정](auth.kr.md) · [아이템과 보상 수령](inventory.kr.md)

## GET /api/profile

**권한** — 현재 로그인한 회원입니다. 기간제 이용 정지 중인 회원도 조회할 수 있습니다. 세션 쿠키와 [세션 표시값](http.kr.md#세션-표시값)을 보내세요. 요청 본문, 대상 계정이나 페이지 번호는 필요하지 않습니다. 본인 프로필만 반환합니다.

**기본 응답** — 계정, 꾸미기, 잔액, 업적, 통계 필드를 최상위에 담은 JSON 객체 하나입니다. [업적 수령](inventory.kr.md#post-apiperksclaim) 응답도 같은 구조입니다. 현재 이름, 언어와 착용한 코디는 [세션 조회](http.kr.md#get-apiauthsession)에서 가져오세요.

**주요 오류** — 게스트나 유효하지 않은 세션이면 `401 session`, 영구 정지면 `403 suspended`, 이전 탭의 표시값이면 `409 session_changed`, 저장소 오류가 발생하면 `503 server`가 올 수 있습니다.

### 로비 업적 요약

`GET /api/profile?view=perks`는 전체 프로필과 같은 방식으로 세션을 확인하고 구형 기록을 이전합니다. [로비](../architecture/progress.kr.md)에서는 배지와 경기나 선물 이후 표시할 알림 카드를 위해 이 요약을 사용합니다. 신규 회원에게는 `{"achievements":{}}`를 반환합니다.

- `achievements`에는 카드를 닫은 뒤에도 달성한 업적이 남습니다. 배지에는 `claimedAt`이 없는 업적 수를 표시합니다.
- `pendingPerks`에는 [표시 확인](inventory.kr.md#post-apiperksack)을 기다리는 알림이 들어갑니다. 알림이 없으면 필드를 생략합니다.
- `perkConditions`는 표시할 알림과 회원이 발견한 조건이 모두 있을 때만 내려갑니다. 업적 목록을 열 때는 전체 프로필을 요청하세요.

요약은 계정 ID, 지갑, 경기 기록, 저장 코디, 상점을 생략합니다. 이전 버전의 서버는 쿼리를 무시하고 전체 프로필을 반환할 수 있습니다. 클라이언트에서는 위 세 필드만 읽으면 됩니다. 모든 버전에서 전체 프로필을 받으려면 쿼리를 생략하세요.

### 신규 회원의 프로필

신규 프로필 예제로 상점은 한 행만 남겼고 계정 ID는 예시용 값입니다. 실제 응답에는 판매 중인 상품 전체가 들어갑니다. `recent`, `achievements`, `decorations`가 비어 있을 때 각각 값이 다른 점을 확인하세요.

```json
{
  "accountId": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
  "admin": false,
  "coins": 10,
  "decorations": [],
  "shop": [{"item": "head:orbit", "price": 40}],
  "achievements": {},
  "quickStreak": 0,
  "bestQuickStreak": 0,
  "wins": 0,
  "losses": 0,
  "draws": 0,
  "bestScore": 0,
  "scores": {
    "games": 0, "wins": 0, "losses": 0, "draws": 0,
    "totalScore": 0, "averageScore": 0, "bestScore": 0, "lowestScore": 0
  },
  "playGames": 0,
  "playTotals": {"openedSafe": 0, "mineHits": 0, "durationMs": 0},
  "recent": null
}
```

### 계정과 아이템 필드

| 필드 | 자료형 | 의미 |
| --- | --- | --- |
| `accountId` | 문자열 | 대소문자를 구분하는 회원 고유 식별자입니다. 다른 플레이어에게 보이는 게임 화면에 표시하지 마세요. |
| `admin` | 불리언 | 현재 서버 설정으로 정한 역할입니다. 관리자 기능의 표시 여부에 사용합니다. 서버에서 동작별 권한을 다시 확인합니다. |
| `coins` | 정수 | 현재 코인 잔액입니다. 0도 유효한 잔액입니다. `-1`은 관리자에게 무제한으로 표시합니다. |
| `decorations` | 문자열 배열 | 현재 착용 가능한 등 장식입니다. `robot` 같은 실제 값을 쓰며 빈 목록은 `[]`입니다. |
| `shop` | `{item, price}` 배열 | 공개 세션 응답과 같은 판매 목록입니다. 소유 여부는 따로 확인합니다. |
| `inventory` | 아이템 ID별 [Ownership](inventory.kr.md#ownership) 객체, 선택 | 보상, 선물, 구매 기록입니다. 만료 시각과 공용 부위의 이전 키도 확인하세요. |
| `wardrobe` | 배열, 선택 | [Avatar](inventory.kr.md#avatar) 또는 `null`을 담는 개인 코디 슬롯 최대 4개입니다. 위치를 유지해야 합니다. |
| `achievements` | 객체 | 수령 ID별 획득 업적입니다. `earnedAt`과 `coins`가 있고 `claimedAt`은 생략될 수 있습니다. 획득한 업적이 없으면 `{}`입니다. |
| `pendingPerks` | 객체, 선택 | 로비 알림용 수령 ID와 밀리초 시각의 쌍입니다. 알림 표시 확인과 보상 수령은 별개입니다. |
| `perkConditions` | 객체, 선택 | 공개된 특수 특전의 수령 ID마다 `{"ko": "...", "en": "..."}`를 제공합니다. 공개되지 않은 조건은 `???`로 보여주세요. 선물로 조건을 확인하게 되어도 업적은 미달성일 수 있습니다. |

관리자 권한으로 착용할 수 있는 상태, 아이템을 소유한 상태, 업적을 획득한 상태, 로비 알림이 남은 상태, 보상을 받을 수 있는 상태를 구분하세요. **미수령 보상 수**는 `achievements`에서 `earnedAt > 0`이고 양수 `claimedAt`이 없는 행을 세면 됩니다. `pendingPerks`나 `inventory` 크기와는 다를 수 있습니다. 서버 내부 진행 정보인 `quickBoards`, `highestWing`, `ai.soloWins`는 응답에서 제외합니다.

## 경기 집계 기준

동점, 탈락 순서, 지갑이 거의 가득 찼을 때의 실제 적립액은 [순위와 정산 예시](../architecture/scoring.kr.md#코인-지급-대상)에서 확인하세요.

| 경기 | 사람끼리 전적 | `ai` 전적 | 공개 대전 연승 | 대전 코인 지급 대상 |
| --- | --- | --- | --- | --- |
| 사람끼리 공개 대전 | 포함 | 제외 | 이기면 1 증가, 패배·무승부면 초기화 | 해당 |
| 사람끼리 비공개 대전 | 포함 | 제외 | 유지 | 해당 |
| AI가 한 명 이상 포함된 공개·비공개 대전 | 제외 | 포함 | 유지 | AI 단계에 따라 해당 |
| 혼자 연습 | 제외 | 제외 | 유지 | 제외 |
| 전원 이탈 등으로 무효 처리된 경기 | 제외 | 제외 | 유지 | 제외 |

프로필이 남아 있는 회원만 전적과 코인을 받습니다. 게스트와 AI도 순위를 매길 때 포함됩니다. 게스트가 섞여 있고 AI가 없으면 참가 회원의 사람끼리 전적으로 집계합니다. 기권이나 연결 종료로 패배한 회원도 경기가 정상 정산되면 결과가 남지만 이 경우 코인은 받지 못합니다.

서버는 완료한 경기 결과와 코인 변경을 함께 기록합니다. 정산 시점에 삭제된 계정은 건너뜁니다. 끝난 게임에 재접속해도 경기 수가 중복으로 올라가지 않습니다. 경기, 구매, 수령, 선물 후에는 최신 프로필과 화면 수치를 맞추세요.

## 서로 다른 세 가지 집계 기준

[한 계정과 두 기기 실습](../architecture/progress.kr.md#한-계정과-두-기기)에서 같은 회원의 점수, 승률과 코인이 바뀌는 과정을 확인할 수 있습니다.

| 구분 | 필드 | 용도 |
| --- | --- | --- |
| 사람끼리 누적 결과 | 최상위 `wins + losses + draws`와 `bestScore` | 전체 승률과 역대 최고점입니다. 구형 계정은 결과 수가 점수가 남은 경기 수보다 클 수 있습니다. |
| 점수가 남은 경기 | `scores.games`와 [ScoreSummary](#scoresummary) | 점수 평균, 합계, 최저점과 점수 비교입니다. |
| 행동 상세 기록이 있는 경기 | `playGames`와 `playTotals` | 평균 안전한 칸 수, 지뢰를 밟은 횟수와 플레이 시간입니다. 오래된 경기에는 행동 기록이 없을 수 있습니다. |

선택 항목인 `ai`에는 별도의 `scores`, 종목별 집계, `playGames`, `playTotals`와 `recent`가 있습니다. AI 경기의 승패와 점수 집계에는 모두 `ai.scores`를 사용하세요. 최상위 누적 승패와 공개 대전 연승에는 사람끼리 경기만 반영합니다. 두 최근 경기 목록은 독립적이며 각각 최대 10건이 들어갑니다.

**계산 예시**로 구형 계정이 12승 3패이고 점수가 남은 경기는 2건, 상세 기록이 있는 경기는 1건이라고 가정합니다. 승률은 12 ÷ 15 = 80%입니다. 남은 점수가 100.5와 −30이면 합계는 70.5, 표시할 평균은 35.3입니다. 평균 행동 수에는 상세 기록이 있는 1건만 사용합니다. 분모가 0일 때는 기록 없음을 표시하세요. 실제로 0점을 받은 경기는 유효한 기록입니다.

### ScoreSummary

전체 점수 요약과 각각의 종목별 행에서 같은 필드를 씁니다.

```json
{
  "games": 2, "wins": 1, "losses": 1, "draws": 0,
  "totalScore": 70.5, "averageScore": 35.3,
  "bestScore": 100.5, "lowestScore": -30
}
```

- `games`, `wins`, `losses`, `draws`는 해당 집단의 경기 수, 승, 패, 무승부 횟수를 나타내는 정수입니다.
- `totalScore`, `averageScore`, `bestScore`, `lowestScore`는 숫자입니다. 일반 모드에서는 점수가 음수가 될 수 있습니다. 첫 경기의 음수 점수가 최고점일 수도 있습니다.
- 서버는 0.1점 단위로 합산하고 평균을 소수 첫째 자리까지 반올림합니다. 정확히 절반이면 0에서 멀어지는 쪽으로 계산합니다. 여러 집단을 합칠 때는 전체 점수를 합친 뒤 전체 경기 수로 나누세요. 이미 반올림한 집단별 평균을 다시 평균 내면 잘못된 값이 나올 수 있습니다.

### 종목별 집계

기록이 있는 종목은 문자열을 키로 하는 객체이고 각 값은 [ScoreSummary](#scoresummary)입니다. 없는 항목은 0경기로 표시할 수 있습니다. 분류할 정보가 부족한 과거 결과는 `unknown`으로 나올 수 있습니다.

| 필드 | 키 | 설명 |
| --- | --- | --- |
| `byRoomType` | `quick`, `create` | 공개 또는 비공개입니다. 코드 입장이나 재접속을 해도 원래 방 유형을 유지합니다. |
| `byGameMode` | `normal`, `hardcore` | 보드 크기와 독립적인 게임 규칙입니다. |
| `byCapacity` | `"2"`, `"3"`, `"4"` | AI 자리도 포함합니다. |
| `byLevel` | `easy`, `normal`, `hard`, `expert`, `giant`, `mega` | 보드 난이도입니다. 여기서 `normal`은 중급 보드입니다. |
| `byOutcome` | `win`, `loss`, `draw` | 결과별 비중은 행의 `games`를 상위 `scores.games`로 나눕니다. |
| `bySetup` | `<gameMode>/<capacity>/<level>` | 예를 들어 `hardcore/4/hard`입니다. 같은 조합의 공개 대전과 비공개 대전은 같은 행에 들어갑니다. |
| `ai.byBotLevel` | `"1"`부터 `"10"`까지 | 자동 선택도 실제 결정된 AI 단계로 기록합니다. AI 통계에만 있습니다. |

앞의 여섯 가지 집계는 최상위와 `ai` 안에 모두 들어갈 수 있습니다. 경기 하나가 각 분류 기준에 한 번씩 집계됩니다. 서로 다른 분류의 행을 더하면 같은 경기를 중복으로 셉니다. 사람끼리 공개 대전 승수는 `byRoomType.quick.wins`를 사용하세요. 현재 및 최고 연승은 `quickStreak`과 `bestQuickStreak`입니다.

### Play

`playTotals`와 선택 항목인 `recent[].play`에서 이 구조를 사용합니다. 합계는 각각의 집계 대상에 대해 누적합니다. 최근 경기 항목에는 해당 라운드 값만 있습니다.

| 필드 | 자료형 | 의미 |
| --- | --- | --- |
| `openedSafe` | 정수 | 한 번의 연쇄 열기나 주변 열기로 함께 열린 칸을 포함해 해당 플레이어에게 기록한 안전한 칸 수입니다. |
| `mineHits` | 정수 | 본인이 실제 밟은 지뢰 수입니다. 깃발은 세지 않습니다. 하드코어에서 지뢰로 탈락하면 1회입니다. |
| `durationMs` | 정수 | 시작부터 정산까지의 라운드 경과 시간입니다. 도중에 탈락한 뒤의 시간도 포함합니다. |

예를 들어 `playGames > 0`일 때 `playTotals.durationMs / playGames`는 밀리초 단위 평균 시간입니다. 초 단위로 표시할 때 1,000으로 나누세요.

## 최근 경기

`recent`와 `ai.recent`는 최신순입니다. `null`은 빈 목록으로 처리하세요. 다음은 비공개 4인전 항목의 예입니다.

```json
{
  "at": 1798694212732,
  "opponent": "Paw, Dot, Ash",
  "score": 100.5,
  "otherScore": 0,
  "outcome": "win",
  "reason": "survival",
  "level": "hard",
  "roomType": "create",
  "gameMode": "hardcore",
  "capacity": 4,
  "coinsEarned": 6,
  "play": {"openedSafe": 12, "mineHits": 0, "durationMs": 40310}
}
```

| 필드 | 의미 |
| --- | --- |
| `at` | 경기 종료 시각을 Unix 밀리초로 표시합니다. |
| `opponent` | 상대 표시 이름을 쉼표와 공백으로 연결합니다. 텍스트로 표시하세요. 상대의 고유 계정 ID는 포함하지 않습니다. |
| `score`, `otherScore` | 본인 점수와 상대 점수입니다. `otherScore`는 2인전에서만 의미가 있습니다. 3인 이상일 때 현재 서버는 0을 반환합니다. |
| `outcome` | `win`, `loss`, `draw`입니다. 공동 1위가 무승부입니다. 해당 경기의 하위 점수 참가자는 패배로 기록합니다. |
| `reason` | 현재 회원 기록에는 `score`, `draw`, `mine`, `resign`, `disconnect`, `survival`이 사용됩니다. 본인의 탈락 사유 또는 최종 승자가 결정된 경위를 나타냅니다. |
| `level`, `roomType`, `gameMode`, `capacity` | 보드 키, 방 유형, 게임 규칙, 전체 자리 수입니다. 구형 기록은 일부 값이 없을 수 있습니다. |
| `botCount`, `botLevel` | AI가 포함된 경우 AI 수와 실제 난이도입니다. |
| `coinsEarned` | 잔액에 실제로 들어온 양수 코인 수입니다. 지급액이 없으면 생략합니다. 4인전 2위는 `outcome: "loss"`여도 코인을 받을 수 있습니다. |
| `play` | 선택 항목인 [행동과 시간 정보](#play)입니다. |

`reason`에는 본인이 탈락한 사유를 우선합니다. 3인전과 4인전에서 탈락으로 승부가 결정되면 최후 생존자는 `survival`입니다. 최고점이 같으면 공동 1위는 `draw`, 점수가 더 낮은 생존자는 `score`입니다. 연습 완료나 무효 처리는 [실시간 경기 결과](state.kr.md)에 표시될 수 있지만 회원 전적에는 포함하지 않습니다.

## 구형 데이터와 변환

오래된 프로필에는 누적 결과와 일부 점수만 남아 있을 수 있습니다. 서버는 남은 경기로 점수 집계를 복원할 수 있으며, 모드와 인원 필드가 없던 시절의 경기는 2인 하드코어로 처리합니다. 누적 승패, 무승부와 최고 기록은 보존됩니다. 프로필 조회 시 과거에 없던 지갑이나 업적 목록을 트랜잭션에서 초기화할 수 있습니다. 기존 획득 보상은 추가 코인 0개로 수령 완료 처리합니다.

반환된 프로필을 기준으로 사용하세요. 최근 열 경기만으로 획득 여부를 재구성하거나 숨겨진 목표의 진행 횟수를 추정하거나 클라이언트가 계산한 점수를 API로 보내면 안 됩니다.

## 구현과 테스트

- [프로필 응답 구성](../../internal/transport/http.go), [집계와 구형 데이터 변환](../../internal/account/stats.go), [통계 테스트](../../internal/account/stats_test.go)
- [경기별 전적 구성](../../internal/game/snapshot.go), [순위와 코인](../../internal/game/coins.go), [코인 테스트](../../internal/game/coins_test.go)
- [전적 화면](../../web/stats.js), [업적 수령](../../internal/account/achievements.go), [개인 알림 테스트](../../internal/transport/perks_test.go)
