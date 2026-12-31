# 방 채팅, 차단, 신고와 제재

[API 목차](README.kr.md) · [English](moderation.md) · **한국어** · [WebSocket](websocket.kr.md) · [접근 상태 이벤트](streams.kr.md) · [오류 코드](errors.kr.md)

채팅 메시지는 게임 소켓으로 전송합니다. [개인 차단](#get-apichatblocks), [신고 접수](#post-apichatreport), [신고 검토](#get-apireports), [제재 해제](#post-apirestrictionslift)는 HTTP API를 사용합니다. 방 채팅과 관리자용 증거, 제재 당사자의 개인 안내를 서로 다른 화면에서 다룹니다.

## 방 채팅

다인 대전 방에 입장한 뒤 최신 방 정보와 함께 [채팅 동작](websocket.kr.md#chat)을 보냅니다. 대기방으로 돌아온 경우 현재 참가자 구성을 사용합니다. 게임을 할 수 있는 게스트도 채팅할 수 있습니다. 혼자 연습에는 방 채팅이 없습니다.

```json
{"type":"chat","roomId":"ABC234","phase":"waiting","round":0,"text":"Ready?"}
```

- 양끝 공백을 제거한 뒤 유니코드 코드 포인트 120개 이내로 한 줄에 입력합니다. 눈에 보이는 문자, 숫자, 문장 부호 또는 기호가 있어야 합니다. 제어 문자, 양방향 텍스트 제어 문자, 줄 및 문단 구분자는 거부됩니다.
- 서버는 링크와 알려진 호스트 패턴을 거부합니다. 검사할 때는 텍스트를 정규화하고 화면에 보여 줄 원문에서는 대소문자와 문장 부호를 유지합니다. 이름과 본문은 텍스트로 출력합니다.
- 한 자리에서 최대 4개를 연속 전송할 수 있습니다. 2초마다 1개씩 더 보낼 수 있게 됩니다. 보관 중인 대화에 같은 자리에서 보낸 동일한 정규화 메시지가 있으면 8초간 재전송이 거부됩니다. 같은 자리로 재연결해도 제한은 유지됩니다.
- 방에는 최대 30개를 보관합니다. 메시지마다 `sentAt`부터 48시간이 지나면 만료됩니다. 방 만료, 대기방 퇴장, 참가자 교체, 신고 처리, 30개 제한으로 더 일찍 사라질 수 있습니다. 방을 계속 사용해도 각 메시지의 만료 시각은 연장되지 않습니다.
- 새 참가자에게는 입장 당시 순번 이후의 대화만 보입니다. 같은 자리로 복귀하면 이전에 볼 수 있던 대화가 복원될 수 있습니다. 같은 구성으로 대기방에 돌아오면 대화가 유지될 수 있습니다. 이 대기방에 새 상대가 들어오면 이전 구성의 대화가 지워집니다.
- 브라우저는 채팅 진입 시 개인정보 보호 안내를 표시합니다. 비밀번호, 주소, 연락처를 채팅에서 요구하지 마세요. 신고가 접수되면 화면에 보이던 일부 대화가 관리자에게 전달될 수 있습니다.

각 메시지의 `id`는 서버가 방의 순번을 이용해 지정합니다. 번호가 연속적이지 않을 수 있습니다. 표시할 메시지에는 `sentAt`, `playerId`, `name`, `text`도 들어 있습니다. 신고나 차단에는 `roomId`와 숫자형 채팅 `id`를 사용합니다. WebSocket `error`가 `code: "rule"`과 `reason: "chat_muted"`를 반환하면 게임은 계속할 수 있습니다. 세션을 다시 조회해 사유와 기한을 표시합니다.

## 개인 차단과 신고

다음 네 HTTP 경로는 게임을 할 수 있는 게스트 또는 회원 세션을 사용합니다. 채팅 금지는 **발송**을 제한합니다. 이용 정지 중에는 아래 방 관련 관리 기능도 사용할 수 없습니다. [세션 헤더](http.kr.md#세션-표시값)와 [각 요청 제한](errors.kr.md#요청-제한)을 적용합니다.

세 POST 모두 다인 대전 방에 현재 연결된 사람의 자리가 있어야 합니다. 최신 스냅샷에서 대문자로 표시되는 여섯 글자 `roomId`를 그대로 보냅니다. 신고와 차단은 현재 자신에게 보이는 다른 사람의 채팅 하나를 선택합니다. 대상과 원문은 서버에서 확인하므로 사용자 ID, 이름, 증거를 요청에 넣지 않습니다.

### GET /api/chat/blocks

내 차단 목록은 방 정보를 보내지 않아도 조회할 수 있습니다. 최신순 목록 또는 `{"blocks":[]}`를 반환합니다.

```json
{
  "blocks": [
    {"id":"B7QY2UVJRLN5AGCPE2KGXZ5MWI","name":"Leaf","guest":false,"createdAt":1798694212732}
  ]
}
```

`id`는 이 목록의 소유자에게만 의미가 있는 불투명 식별자입니다. 상대 계정 ID나 방에서의 자리와 무관합니다. `name`과 `guest`는 화면 표시용입니다. `createdAt`은 유닉스 밀리초 단위 차단 시각입니다. 이름이 같은 플레이어가 있을 수 있습니다.

### POST /api/chat/block

```json
{"roomId":"ABC234","messageId":42}
```

**성공** — `{"ok":true}`. 개인 차단 목록과 현재 방에서 보이는 대화를 갱신하고 다음 입장 때도 이 목록을 적용합니다. 회원의 목록은 다시 로그인해도 유지되고 게스트의 목록은 해당 세션과 함께 만료됩니다. 대상이 게스트인 항목은 24시간 후 목록에서 사라집니다. 최대 100명을 차단할 수 있습니다.

**주요 오류** — 본인 메시지나 잘못된 요청은 `400 invalid`, 대화 또는 자리가 사라지면 `404 chat_missing`, 한도에 도달하면 `429 moderation_full` 또는 `429 limited`가 반환될 수 있습니다.

### POST /api/chat/unblock

```json
{"roomId":"ABC234","blockId":"B7QY2UVJRLN5AGCPE2KGXZ5MWI"}
```

차단 목록에서 받은 식별자를 사용합니다. 현재 방은 요청자의 참가 상태를 확인하는 데 쓰입니다. 차단한 상대가 같은 방에 있을 필요는 없습니다.

**성공** — `{"ok":true}`. 아직 보관 중인 메시지 중 입장 시점과 다른 공개 조건을 만족하는 대화가 다시 보일 수 있습니다. 식별자가 오래되었으면 목록을 다시 조회합니다. 알 수 없는 식별자는 `400 invalid`가 될 수 있습니다.

### POST /api/chat/report

```json
{"roomId":"ABC234","messageId":42,"reason":"Repeated spam","alsoBlock":true}
```

`roomId`, 양의 정수 `messageId`, 내용이 있는 `reason`이 필수입니다. `alsoBlock` 기본값은 false입니다. 사유는 양끝 공백을 제거한 뒤 눈에 보이는 글자가 있는 한 줄이어야 하며 유니코드 코드 포인트 200개까지 허용됩니다. 관리자가 `actionReason`을 입력할 때도 같은 제한을 적용합니다.

**성공** — `{"ok":true}`. 신고자에게 신고 번호나 계정 정보를 반환하지 않습니다. `alsoBlock: true`이면 신고와 차단을 한 트랜잭션으로 처리합니다. 실패하면 두 작업 모두 취소됩니다.

**증거 범위** — 요청 처리 시점에 신고자에게 보이는 만료 전 대화에서 선택한 메시지와 **같은 작성자의 앞뒤 메시지를 각각 최대 4개**씩 순서대로 가져옵니다. 사이에 다른 사람이 보낸 대화는 제외합니다. 이후에 올 메시지를 기다리지 않습니다. 총 9개까지 포함할 수 있습니다.

**주요 오류** — 사유 형식은 `report_invalid`, 잘못된 요청 조합은 `invalid`, 더 이상 메시지가 보이지 않으면 `chat_missing`, 중복 신고는 `report_conflict`, 한도 초과는 `moderation_full` 또는 `limited`입니다. 별도 차단을 먼저 하면 신고할 메시지가 보이지 않을 수 있습니다. 두 작업을 함께 할 때는 `alsoBlock`을 사용합니다.

## 관리자 검토

아래 다섯 경로는 `MMS_ADMIN_ID`로 지정된 관리자로 로그인해야 합니다. 접근 권한이 없으면 `401 session` 또는 `403 admin_required`가 반환될 수 있습니다. 예제의 식별자는 임의의 값입니다. 실제 작업에는 최신 관리자 응답에서 선택한 값을 사용합니다.

### GET /api/reports

`{"reports":[]}` 또는 생성 시각 내림차순, 같은 시각이면 ID 오름차순으로 정렬한 보관 중인 신고 목록을 반환합니다. 검토 대기 중이거나 처리가 끝난 신고를 모두 포함합니다. 관리자용 증거에는 비공개 정보가 있으므로 방에 공개하거나 클라이언트 오류 수집 자료에 첨부하지 않습니다.

```json
{
  "reports": [{
    "id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
    "createdAt":1798694212732,
    "expiresAt":1801286212732,
    "roomId":"ABC234",
    "messageId":42,
    "reporterId":"BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB",
    "reporterName":"PineCat",
    "reporterGuest":false,
    "targetId":"CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC",
    "targetName":"Leaf",
    "targetGuest":false,
    "reason":"Repeated spam",
    "messages":[
      {"id":42,"playerId":"p2","name":"Leaf","text":"Example message","sentAt":1798694209000}
    ]
  }]
}
```

| 필드 | 의미 |
| --- | --- |
| `id` | 신고 검토나 삭제에 사용하는 불투명 식별자입니다. |
| `createdAt`, `expiresAt` | 접수 시각과 관리자 기록 보관 기한이며 유닉스 밀리초 단위입니다. |
| `roomId`, `messageId` | 신고한 방과 채팅입니다. `messages` 안에서 ID로 원문을 찾습니다. 원문의 배열 위치는 고정되어 있지 않습니다. |
| `reporterId`, `reporterName`, `reporterGuest` | 신고 당시 신고자의 식별자, 표시 이름, 게스트 여부입니다. |
| `targetId`, `targetName`, `targetGuest` | 신고 당시 대상의 식별자, 표시 이름, 게스트 여부입니다. 이후 로그인 ID를 설정하면 현재 이름이 달라질 수 있습니다. |
| `reason`, `messages` | 신고 사유와 필터링한 증거입니다. 검토 후 `reason`은 빈 문자열이 되고 `messages`는 축소되거나 비워집니다. |
| `reviewedAt`, `actionReason` | 선택적인 검토 시각과 관리자 설명입니다. `reviewedAt`이 없으면 검토 대기 중입니다. |
| `muteUntil`, `suspendUntil` | 선택적인 제재 종료 시각입니다. 처리한 신고가 실제 제재보다 먼저 만료될 수 있습니다. |
| `muteLiftedAt`, `suspendLiftedAt` | 선택적인 수동 해제 시각입니다. 해제한 조치의 종료 시각은 관련 신고에서 제거됩니다. |

### POST /api/reports/review

`id`와 **두 정수형 기간 필드 모두**를 보냅니다. 0인 경우에도 명시합니다. 이용 정지는 한 가지 형태만 선택합니다. 채팅 금지와 이용 정지는 함께 적용할 수 있습니다.

```json
{
  "id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "muteMinutes":120,
  "suspendMinutes":30,
  "permanent":false,
  "actionReason":"Repeated spam after a warning"
}
```

| 조치 | `muteMinutes` | `suspendMinutes` | `permanent` |
| --- | ---: | ---: | --- |
| 조치 없이 종결 | 0 | 0 | false 또는 생략 |
| 채팅 1시간 금지 | 60 | 0 | false 또는 생략 |
| 이용 1일 정지 | 0 | 1440 | false 또는 생략 |
| 채팅 2시간 금지 및 이용 30분 정지 | 120 | 30 | false 또는 생략 |
| 회원 영구 이용 정지 | 0 | 0 | true |

- 각 기간은 0분 이상 525,600분 이하입니다. 기간 필드가 없거나 `null`이면 잘못된 요청입니다. 영구 정지는 `suspendMinutes: 0`이 필요하며 게스트에게는 적용할 수 없습니다.
- `actionReason`은 선택 사항입니다. 당사자가 이 설명을 볼 수 있으므로 무관한 내용은 넣지 않습니다. 조치 없이 종결하면 관리자 설명도 보관하지 않습니다.
- 기간은 검토 시점부터 계산합니다. 기존보다 짧은 제재를 추가해도 더 긴 제재의 기한이나 그 제재의 개인 안내 사유를 바꾸지 않습니다. 게스트는 세션 만료까지만 제재할 수 있습니다. 관리자는 자기 계정을 제재할 수 없습니다.
- 예제에서 앞뒤로 다른 제재가 없었다면 30분 뒤 게임에 복귀하고 90분 동안 채팅 금지가 더 유지됩니다.

**성공** — 처리된 신고를 `{"report":...}`로 반환합니다. 방에 남은 원문이 작성자 및 증거와 일치하면 검토 트랜잭션 안에서 제거합니다. 그 외 대화는 방에 유지됩니다. 제재하지 않으면 `reason: ""`과 `messages: []`가 됩니다. 제재하면 선택한 원문 하나까지만 남습니다. [보관 기간](#보관-기간)을 참고하세요.

**주요 오류** — `400 report_invalid`, `404 chat_missing`, 이미 처리한 신고나 대상을 확인할 수 없는 경우 `409 report_conflict`가 반환될 수 있습니다. 세션이 끝난 게스트나 탈퇴한 계정에는 제재를 적용하지 못할 수 있습니다. 대기 중인 신고는 조치 없이 종결할 수 있습니다.

### POST /api/reports/delete

```json
{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
```

**성공** — `{"ok":true}`. 관리자 기록과 목록의 참조를 지우고 일치하는 원문이 방에 남아 있으면 함께 제거합니다. 기존 제재와 당사자 안내는 유지됩니다. 접근 권한을 바꾸려면 [제재 해제](#post-apirestrictionslift)를 사용합니다. 신고가 없으면 `404 chat_missing`이 반환될 수 있습니다.

### GET /api/restrictions

신고가 삭제되었거나 만료되어도 현재 유효한 제재를 반환합니다. 이용 정지 기한 내림차순, 채팅 금지 기한 내림차순, 대상 ID 오름차순으로 정렬합니다. 빈 응답은 `{"restrictions":[]}`입니다.

```json
{
  "restrictions": [{
    "targetId":"CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC",
    "targetName":"Leaf",
    "targetGuest":false,
    "version":"dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd",
    "muteUntil":1798701420000,
    "suspendUntil":1798696020000
  }]
}
```

`targetId`, `targetName`, `targetGuest`, `version`은 항상 있습니다. 유효하지 않은 기한은 생략됩니다. `version`은 확인한 조치가 정확히 일치할 때 해제하기 위한 64자 불투명 값입니다. 채팅 원문과 신고자 정보 및 사유는 이 목록에서 제외합니다.

### POST /api/restrictions/lift

최근 조회한 항목의 `targetId`와 `version`을 사용합니다. `mute`, `suspend` 중 하나 이상을 true로 지정합니다. 현재 유효한 조치만 선택합니다. 다음 예제는 채팅 금지를 유지하고 이용 정지만 해제합니다.

```json
{
  "targetId":"CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC",
  "version":"dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd",
  "mute":false,
  "suspend":true
}
```

**성공** — `{"ok":true}`. 현재 게스트 세션 또는 회원과 활성 기기에 반영됩니다. 해제한 개인 안내를 제거하고 영향을 받는 보관 중인 신고를 갱신합니다. 영구 정지도 해제할 수 있습니다.

**주요 오류** — 잘못된 ID나 버전 길이, 선택한 조치가 없는 경우 `400 report_invalid`가 반환됩니다. `409 restriction_changed`는 대상, 조치 또는 버전이 더 이상 일치하지 않는다는 뜻입니다. 목록을 다시 조회하고 변경 내용을 확인합니다. 새 버전으로 자동 재시도하면 이후에 부과한 제재가 해제될 수 있습니다.

## 당사자에게 전달되는 정보

[세션 조회](http.kr.md#publicuser) 및 로그인 응답에 현재 유효한 기한과 `serverTime`이 포함됩니다. 선택적인 `restrictions` 목록에는 당사자 본인의 정보만 들어 있습니다. 위의 복합 제재가 적용되고 해제하기 전 사용자 객체 일부를 예로 들면 다음과 같습니다.

```json
{
  "muteUntil":1798701420000,
  "suspendUntil":1798696020000,
  "serverTime":1798694225000,
  "restrictions":[{
    "reviewedAt":1798694220000,
    "muteUntil":1798701420000,
    "suspendUntil":1798696020000,
    "reason":"Repeated spam after a warning",
    "message":"Example message",
    "sentAt":1798694209000
  }]
}
```

여기서 `reason`은 **관리자의 조치 사유**입니다. 신고자의 신원과 신고 사유는 제외됩니다. 한 번에 두 가지 제재를 적용하면 안내 하나로 합쳐질 수 있습니다. 별개의 결정에는 사유가 다를 수 있습니다. 오래된 기록에는 기한만 있을 수 있으므로 상세 안내가 없어도 유효한 제한을 반영합니다.

| 제재 | 화면과 API 동작 |
| --- | --- |
| 채팅 금지 | 게임에 참여할 수 있습니다. 채팅 전송은 실패합니다. 일시 이용 정지가 끝나도 채팅 금지는 남을 수 있습니다. |
| 일시 이용 정지 | 로그인, 계정 상태, 허용된 로비 기능은 사용할 수 있습니다. 공개 대전과 비공개 대전 및 혼자 연습은 제한됩니다. |
| 영구 이용 정지 | 로그인과 제한 안내만 사용할 수 있습니다. `permanent: true`와 `suspendUntil: 253402300799999`로 구분합니다. 로비의 나머지 기능을 비활성화하고 해제 이벤트를 기다립니다. |

[접근 상태 이벤트](streams.kr.md), 게임 연결 거부 또는 가장 이른 유한 기한이 도래하면 세션을 갱신합니다. 서버는 회원의 활성 세션에도 변경 내용을 전파합니다. 만료되었거나 로그아웃한 세션을 다시 만들지는 않습니다.

## 보관 기간

한 줄에 대한 두 건의 신고, 겹치는 제재와 해제 후 남는 기록은 [처리 흐름과 예시](../architecture/moderation.kr.md)에서 확인하세요.

| 기록 | 보관과 제거 |
| --- | --- |
| 일반 방 채팅 | 각 메시지당 최대 48시간입니다. 30개 제한이나 다른 조치로 먼저 제거될 수 있습니다. 정리 작업 전에도 만료된 메시지는 제외합니다. |
| 검토 대기 신고 | 접수 후 최대 30일입니다. 목록에 최대 100개를 참조합니다. 가득 차면 새 신고가 이미 처리된 기록을 밀어낼 수 있습니다. 대기 중인 기록은 밀어내지 않습니다. |
| 조치 없이 종결 | 검토 시 증거, 신고 사유, 관리자 설명을 지웁니다. 나머지 정보는 삭제, 목록 교체 또는 만료 전까지 남을 수 있습니다. |
| 제재한 신고 | 대상 메시지 한 줄과 관리자 설명까지만 남깁니다. 원래 신고 기한과 해당 조치 기한을 넘길 수 없습니다. 수동 해제 시 기한이 단축되거나 증거가 지워질 수 있습니다. |
| 개인 안내 | 유효한 채팅 금지 또는 이용 정지마다 독립된 기록이 하나씩 있습니다. 기간제 기록은 제재와 함께 종료됩니다. 영구 정지 안내는 자동 만료되지 않습니다. 관리자 신고 기록을 지워도 이 안내는 유지됩니다. |
| 제재 상태 | 신고 목록과 독립적으로 회원이나 게스트 세션에 적용됩니다. 게스트 제재는 해당 세션 기한을 넘길 수 없습니다. |

위 기간은 애플리케이션에서 정보를 보여 주고 보관하는 기준입니다. 만료된 저장소 문서를 물리적으로 삭제하는 시점은 더 늦을 수 있습니다. 서비스는 저장소 정리 작업과 별개로 기한이 지났는지 판단합니다.

## 구현과 테스트

- [채팅 검사](../../internal/game/chat.go), [공개 범위와 차단 처리](../../internal/game/moderation.go), [방 채팅 테스트](../../internal/game/chat_test.go)
- [HTTP 동작](../../internal/transport/moderation.go), [검토와 증거](../../internal/account/moderation.go), [해제 트랜잭션](../../internal/account/restrictions.go)
- [신고 통합 테스트](../../internal/transport/moderation_test.go), [만료 테스트](../../internal/game/moderation_expiry_test.go), [제재 테스트](../../internal/account/restrictions_test.go)
- [브라우저 채팅 동작](../../web/chat-actions.js), [관리자 화면](../../web/moderation.js), [당사자 안내](../../web/restrictions.js)
