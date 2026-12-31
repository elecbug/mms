# HTTP 이벤트 스트림

[API 목차](README.kr.md) · [English](streams.md) · **한국어** · [메시지함](inbox.kr.md) · [신고와 제재](moderation.kr.md) · [게임 소켓](websocket.kr.md)

현재 게임은 [짧은 요청으로 알림을 확인](notifications.kr.md)합니다. 아래 세 GET 경로는 구버전 클라이언트와 프로토콜 검증을 위해 남겨 둡니다. `fetch`로 연결한 뒤 스트림을 읽습니다. 정상 연결의 Content-Type은 `application/x-ndjson`이며 UTF-8 JSON 객체가 한 줄에 하나씩 옵니다. `data:` 접두어, 구독을 이어받는 이벤트 ID나 `Last-Event-ID` 헤더가 없습니다. 경기와 채팅에는 별도의 [WebSocket](websocket.kr.md)을 사용하세요.

## 구독할 경로 선택

먼저 [GET /api/auth/session](http.kr.md#get-apiauthsession)을 조회하고 응답 헤더의 `X-MMS-Session`을 보관합니다.

| 현재 상태 | 기본 구독 | 추가 구독 |
| --- | --- | --- |
| 비로그인 | [공개 공지](#get-apiannouncementsevents) | 없음 |
| 게스트 | [공개 공지](#get-apiannouncementsevents) | 채팅 금지나 일시 정지 중에는 [제재 변경](#get-apirestrictionsevents)도 구독 |
| 회원, 채팅이 금지되거나 일시 정지된 회원 포함 | [메시지함 상태](#get-apiinboxevents) | 이 스트림으로 접근 상태 변경도 받음 |
| 영구 정지된 회원 | [제재 변경](#get-apirestrictionsevents) | 없음. 화면에는 제재 안내를 유지합니다. |

관리자도 같은 회원 스트림을 사용합니다. 신고 확인과 공지 관리는 인증된 HTTP 요청을 사용하세요. 이 구독에는 방 상태나 신고 목록 전체가 포함되지 않습니다.

### 요청 헤더

| 헤더 | 값 |
| --- | --- |
| `X-MMS-Session` | 세션 표시값을 그대로 보냅니다. 공개 공지와 제재 변경에는 필수입니다. 메시지함 스트림에도 보내세요. 쿠키가 없는 새 브라우저에서는 `none`입니다. |
| `X-MMS-Restrictions` | 현재 `muteUntil`과 `suspendUntil`을 콜론으로 연결합니다. 없는 값은 0으로 채웁니다. 예를 들어 `0:0` 또는 `1893456000000:0`입니다. 메시지함과 제재 이벤트 요청에 보냅니다. |
| `Cookie` | 세션 쿠키가 있으면 브라우저가 보냅니다. 회원 메시지함과 제재 구독에는 유효한 세션이 필요합니다. |
| `Origin` | 브라우저가 관리합니다. 제재 스트림에 지정한다면 서버와 출처가 같아야 합니다. [동일 출처 규칙](http.kr.md#동일-출처-검사)을 따르세요. |

두 기한의 조합과 관리자가 쓰는 [제재 버전](moderation.kr.md#post-apirestrictionslift)을 구분하세요. 기한 조합은 현재 사용자가 마지막으로 본 상태입니다. 제재 해제에 필요한 버전은 관리자만 받습니다.

### 줄 구분과 시간 제한

- HTTP `200`으로 연결되면 보통 `Cache-Control: no-store`인 NDJSON 응답이 시작됩니다. 경우에 따라 `{"accessChanged":true}`를 담은 **단일 JSON 응답**이 올 수도 있습니다. 이 경우 세션을 갱신하세요.
- 15초마다 빈 줄을 보내 연결을 확인합니다. 수신 활동으로 기록하고 JSON으로 해석하지 마세요. `{}`는 공개 스트림에서 구독 준비가 끝났음을 알리는 실제 레코드입니다.
- 네트워크 데이터가 UTF-8 문자, 줄, JSON 문자열 중간에서 나뉠 수 있습니다. 여러 레코드를 한 번에 받을 수도 있습니다. 이어서 디코딩하고 완성된 줄만 해석하세요.
- 서버는 한 번의 쓰기를 5초로 제한하고 묶음마다 즉시 전송합니다. Cloud Run에서는 세 경로 모두 브라우저 종료 신호가 없어도 서버가 **30초** 뒤 구독을 끝냅니다. 로컬 서버는 연결을 유지합니다. 구버전 웹 클라이언트는 45초간 데이터가 없으면 재연결합니다. 일반 API용 15초 제한을 장시간 구독에 그대로 쓰지 마세요.
- 스트림이 끝났다면 서버 재시작, 세션 취소나 네트워크 중단일 수 있습니다. 접근 상태가 바뀐 경우 먼저 세션을 갱신하세요. 그 외에는 재시도 간격을 늘리며 연결합니다. 구버전 웹 클라이언트는 1초부터 시작해 최대 30초까지 두 배씩 늘리고, 유효한 레코드를 받으면 초기화합니다.
- 페이지가 숨겨지면 구독을 멈추세요. 다시 보이면 현재 계정에 맞게 요청 헤더를 구성하세요. 이전 계정에서 시작한 읽기 작업이 뒤늦게 끝나도 그 데이터는 버립니다.

## GET /api/inbox/events

**권한** — 로비 이용 권한이 있는 회원입니다. 회원당 1분에 60회까지 연결을 시도할 수 있습니다. 비어 있지 않은 `X-MMS-Restrictions`를 보냈는데 현재 값과 다르면 접근 상태 변경을 알리는 단일 JSON으로 즉시 응답합니다. 헤더를 생략하면 이전 클라이언트와 호환되는 스트리밍 방식을 유지합니다.

첫 상태는 회원 메시지함, 기본 공지 위치와 실시간 피드를 동기화한 뒤 전송됩니다. 이후 레코드는 **현재 집계값**을 나타냅니다. DB 변경이 여러 건 합쳐질 수 있으므로 수신 레코드 한 개를 메시지 한 건으로 세면 안 됩니다.

```ndjson
{"latest":0,"unread":0,"pending":false}
{"latest":1,"lastGift":1,"unread":1,"pending":true}
{"latest":1,"lastGift":1,"unread":1,"pending":false}
{"latest":1,"lastGift":1,"unread":0,"pending":false}
{"revision":43,"latest":1,"lastGift":1,"unread":0,"pending":false}
```

| 필드 | 클라이언트 동작 |
| --- | --- |
| `latest` | 개인 메시지함에서 발급한 최대 ID입니다. 바뀌면 열려 있는 목록을 다시 읽습니다. 번호가 건너뛸 수 있습니다. |
| `unread` | 읽지 않은 실제 행 수입니다. 알림 배지에 사용합니다. |
| `pending` | 표시 확인이 끝나지 않은 팝업이 있습니다. 탭이 보이고 다른 팝업이 없을 때 [한 건 요청](inbox.kr.md#post-apiinboxclaim)하세요. 다른 탭이 예약하고 있을 수 있습니다. |
| `lastGift` | 최근 아이템 또는 코인 선물의 개인별 ID이며 생략될 수 있습니다. 다른 탭에서 팝업을 처리했어도 값이 바뀌면 프로필과 열려 있는 편집기를 갱신하세요. |
| `revision` | 삭제 버전입니다. 바뀌면 메시지함, 로비 공지와 현재 열어 둔 공지를 다시 확인합니다. 생략하면 0으로 취급합니다. |
| `accessChanged` | 참이면 집계값 처리보다 세션 재조회를 우선합니다. 곧 연결이 종료됩니다. |

개인 메시지 본문과 팝업 토큰은 이 스트림에 포함되지 않습니다. [인증된 메시지함](inbox.kr.md#get-apiinbox) 조회나 팝업 표시 요청으로 내용을 가져오세요. 스트림에서 접근 상태 변경을 알릴 때 기본 집계값도 포함될 수 있습니다. 이 값이 0이라고 해서 메시지함을 비우면 안 됩니다.

```json
{"accessChanged":true,"latest":0,"unread":0,"pending":false}
```

**연결 전 오류** — `401 session`, `403 suspended`, `409 session_changed`, `429 limited` 또는 서버 오류입니다. 세션이 취소되면 마지막 JSON 없이 기존 스트림을 닫을 수 있습니다.

## GET /api/announcements/events

**권한** — 비어 있지 않고 현재 쿠키와 일치하는 `X-MMS-Session`을 보내는 공개 구독입니다. 세션이 없는 방문자는 `none`을 사용합니다. 유효한 쿠키에 영구 정지가 적용된 경우 이 구독을 차단합니다.

```ndjson
{}
{"id":35,"createdAt":1798694010000,"text":"Welcome!","announcement":true,"announcementKey":"35"}
{"id":36,"createdAt":1798694212732,"text":"Maintenance soon","announcement":true,"announcementKey":"36","live":true,"deliveryUntil":1893456000000}
{"removed":"35"}
```

1. 처음의 `{}`는 구독 준비 완료 신호입니다. 유효한 마감 공지와 최근 삭제 키가 바로 이어서 올 수 있습니다.
2. 게스트에게도 공개하도록 지정한 [공지](inbox.kr.md#post-apiauthannouncement)만 전달됩니다. 마감 없는 공지는 활성 스트림에 보냅니다. 마감이 있는 실시간 공지는 보관 중이면 마감 전에 새로 연결할 때도 받을 수 있습니다.
3. 공지에는 공개 순번, 원래 생성 시각, 본문, `announcement: true`와 발행 키가 있습니다. 해당하는 경우 `live`와 `deliveryUntil`이 붙습니다. 회원 ID, 선물 데이터, 메시지함 수치나 팝업 토큰은 없습니다.
4. `{"removed":"35"}`는 해당 `announcementKey`의 공지를 삭제합니다. 현재 표시 중인 공지, 대기 중인 배너와 열어 둔 사본을 제거하세요. 모르는 키는 무시하세요. 같은 삭제 이벤트를 다시 받아도 문제없게 처리합니다.
5. 마감이 지나면 새 이벤트가 없어도 해당 공지를 숨깁니다. 게스트 클라이언트는 현재 페이지에서 이전에 받은 공지 중 아직 유효한 항목을 복원할 수 있습니다. 회원 이력 API는 사용할 수 없습니다.

인스턴스별로 연결된 게스트들이 공개 피드 구독을 공유합니다. 느린 클라이언트는 16개 묶음이 들어가는 대기열이 가득 차면 연결이 끊길 수 있습니다. 다시 연결하고 마감 시각을 확인하세요. 구버전 웹 클라이언트는 지원되는 환경에서 Web Lock으로 보이는 탭 사이의 공개 구독을 조정합니다. 마지막으로 표시한 마감 공지 번호를 저장해 반복 표시를 줄이며 본문은 저장하지 않습니다.

**연결 전 오류** — 표시값이 없으면 일반 텍스트 `403 forbidden`, 영구 정지면 `403 suspended`, 값이 일치하지 않으면 `409 session_changed`입니다. 서버 오류도 발생할 수 있습니다.

## GET /api/restrictions/events

**권한** — 유효한 세션과 비어 있지 않은 일치하는 세션 표시값이 필요합니다. 영구 정지 회원을 포함해 현재 제재 상태를 확인합니다. 사용자당 1분에 60회까지 연결을 시도할 수 있습니다.

| 상황 | 응답 |
| --- | --- |
| 현재 제재가 있는 게스트 또는 영구 정지 회원이 일치하는 기한 조합을 보냄 | `{"accessChanged":false}`로 NDJSON 스트림을 시작합니다. |
| 제재가 없는 게스트나 일반 회원 등 다른 유효한 세션 | 단일 `application/json` 응답으로 `{"accessChanged":true}`를 보냅니다. 세션을 갱신하고 올바른 경로를 선택하세요. |
| 구독 대상이지만 기한 조합이 없거나 오래된 값임 | 같은 단일 JSON 응답을 보냅니다. 화면을 닫아 둔 동안 해제된 경우도 포함합니다. |
| 구독 중 관련 접근 상태 변경이나 세션 취소를 감지함 | 신호를 전달할 수 있으면 `{"accessChanged":true}`를 보낸 뒤 연결을 종료합니다. |

```ndjson
{"accessChanged":false}
{"accessChanged":true}
```

제재 사유, 증거, 대상 식별자는 이 스트림으로 보내지 않습니다. 최신 세션에서 [본인용 안내](moderation.kr.md)를 조회하세요. DB 쓰기가 일어나지 않아도 시간이 지나면 제재가 끝날 수 있습니다. `serverTime`을 사용해 유한한 기한 중 가장 가까운 시각에 갱신을 예약하고 화면으로 돌아올 때도 다시 확인하세요. 이벤트가 올 때까지 무기한 기다리면 안 됩니다.

**연결 전 오류** — `401 session`, 필수 표시값 누락 또는 전달한 출처가 잘못된 경우 일반 텍스트 `403 forbidden`, `409 session_changed`, `429 limited` 또는 서버 오류입니다.

## 브라우저 예제

이 함수는 두 응답 형식을 모두 처리하고 빈 줄을 무시합니다. 레코드 중간에 연결이 끊어지면 최신 상태로 구독을 새로 시작하세요. 이전 연결의 조각 뒤에 새 연결의 바이트를 붙이면 안 됩니다.

```js
async function* readEvents(response) {
  const mime = response.headers.get("content-type")?.split(";")[0].trim();
  if (!response.ok) {
    const body = mime === "application/json" ? await response.json() : {};
    throw Object.assign(new Error(body.code || "stream failed"), {
      status: response.status, code: body.code
    });
  }
  if (mime === "application/json") {
    yield await response.json();
    return;
  }
  if (mime !== "application/x-ndjson" || !response.body) {
    throw new Error("unexpected stream format");
  }
  const reader = response.body.getReader();
  const utf8 = new TextDecoder("utf-8", {fatal: true});
  let tail = "";
  try {
    for (;;) {
      const {value, done} = await reader.read();
      if (done) break;
      const lines = (tail + utf8.decode(value, {stream: true})).split("\n");
      tail = lines.pop();
      for (const line of lines) {
        if (line.trim()) yield JSON.parse(line);
      }
    }
    if ((tail + utf8.decode()).trim()) throw new Error("incomplete record");
  } finally {
    await reader.cancel().catch(() => {});
    reader.releaseLock();
  }
}
```

로컬 게임 페이지의 같은 브라우저 실행 환경에서 다음 코드를 이어 실행하세요. 첫 레코드의 필드 이름만 출력하고 읽기를 종료합니다. 이 예제의 시간 제한은 레코드 하나만 확인하기 위한 것입니다. 실제 게스트 클라이언트는 제재를 구독할 때도 공개 공지 구독을 함께 유지합니다.

```js
const status = await fetch("/api/auth/session");
if (!status.ok) throw new Error("session discovery failed");
const marker = status.headers.get("X-MMS-Session");
if (!marker) throw new Error("no session marker");
const {user} = await status.json();
const limit = [user?.muteUntil || 0, user?.suspendUntil || 0].join(":");
const path = user?.permanent || (user?.guest && limit !== "0:0")
  ? "/api/restrictions/events"
  : user && !user.guest ? "/api/inbox/events" : "/api/announcements/events";
const response = await fetch(path, {
  headers: {"X-MMS-Session": marker, "X-MMS-Restrictions": limit},
  signal: AbortSignal.timeout(15000)
});
for await (const event of readEvents(response)) {
  console.log(path, Object.keys(event));
  break;
}
```

## 구현과 테스트

- [스트림 전송과 회원 상태](../../internal/transport/inbox.go), [공개 공지 구독](../../internal/transport/guest_announcements.go), [제재 스트림](../../internal/transport/restriction_events.go)
- [현재 브라우저의 주기적 조회](../../web/inbox.js), [제재 타이머](../../web/restrictions.js)
- [메시지함 테스트](../../internal/transport/inbox_test.go), [게스트 공지](../../internal/transport/guest_announcement_test.go), [실시간 공지 기한](../../internal/transport/live_announcement_test.go), [제재 변경](../../internal/transport/restriction_events_test.go)
- [실제 시간으로 구독, 마감과 재접속 검증](../operations/connections.kr.md)
