# 짧은 요청으로 알림 확인하기

[API 목차](README.kr.md) · [English](notifications.md) · **한국어** · [전달 규칙](inbox.kr.md) · [이전 버전의 스트림](streams.kr.md)

현재 브라우저는 페이지가 보이는 동안 알림을 확인합니다. 요청마다 **JSON 객체 하나**를 반환하고 처리를 끝냅니다. 다른 작업이 없다면 다음 요청까지 Cloud Run 인스턴스가 유휴 상태에 들어갈 수 있습니다. 대전과 연습은 별도의 [게임 WebSocket](websocket.kr.md)을 유지합니다. [동접자 수 갱신](http.kr.md#post-apipresence)을 예약된 알림 조회와 합칠 수 있습니다.

## POST /api/notifications

[세션 조회](http.kr.md#get-apiauthsession)부터 시작합니다. 응답으로 받은 `X-MMS-Session` 값을 그대로 보냅니다. 쿠키가 없는 방문자라면 `none`입니다. 동일 출처로 JSON POST를 보내고 쿠키는 브라우저가 처리하게 둡니다. 서버는 쿠키를 확인해 수신자를 결정합니다. 클라이언트가 계정 ID, 게스트 구분 값이나 메시지 번호를 지정해서 다른 사용자의 알림을 선택할 수 없습니다.

동접 갱신 시점에 `X-MMS-Presence: 1`을 보내면 한 번에 처리할 수 있습니다. 집계 성공 시 익명 접속 쿠키를 갱신하고 `X-MMS-Online`에 양의 십진수로 인원수를 담습니다. 이 요청에는 `X-MMS-Client-Version`도 응답합니다. 인원수가 빠졌으면 JSON을 그대로 처리하고 동접자 전용 API를 사용하세요. 헤더를 무시하는 구버전 서버에도 같은 방법을 씁니다. 갱신 시점 사이에는 이 헤더를 생략합니다.

| 현재 세션 | `view` | 정상 응답 |
| --- | --- | --- |
| `user`가 null | `visitor` | 공개 항목을 받습니다. 만료된 쿠키가 남아 있어도 세션 조회가 돌려준 표시값을 유지합니다. |
| 일시 제재를 포함한 게스트 | `guest` | 공개 항목을 받습니다. 제재가 바뀌었으면 변경 신호가 우선합니다. |
| 관리자와 일시 정지 상태를 포함한 회원 | `member` | 개인별 집계를 받고 대상 공지는 메시지함에 반영합니다. |
| `user.permanent`가 참 | `locked` | 접근 변경 여부만 받습니다. 게스트나 회원 구분보다 먼저 확인하세요. |

`restrictions`에는 현재 표시하는 `muteUntil`과 `suspendUntil`을 순서대로 `:`로 연결합니다. 없는 기한은 `0`으로 채웁니다. [제재 이벤트](streams.kr.md#get-apirestrictionsevents)에 쓰던 기한 조합과 같습니다. 관리자의 [해제용 버전](moderation.kr.md#post-apirestrictionslift)은 별개입니다.

### 첫 조회와 이어서 조회하기

첫 요청에는 `cursor`를 생략합니다. 아래 회원은 현재 제재가 없습니다.

```json
{"view":"member","restrictions":"0:0"}
```

응답 예제의 커서는 대체값입니다. 실제로는 서버가 돌려준 값을 메모리에 두고 같은 화면을 계속 보는 동안 매번 성공 응답의 값으로 교체합니다.

```json
{"cursor":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA","inbox":{"latest":8,"lastGift":8,"unread":1,"pending":true}}
```

```json
{"view":"member","restrictions":"0:0","cursor":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
```

- `inbox`는 [메시지함 집계 필드](streams.kr.md#get-apiinboxevents)를 따릅니다. `latest`와 `revision`을 따로 비교하세요. 공지를 삭제해도 `latest`는 그대로일 수 있습니다. 다른 탭이 알림을 보여 줬더라도 `lastGift`가 증가하면 열린 편집기를 갱신하세요.
- `latest`가 0보다 큰 회원은 첫 조회나 알림이 대기 중인 조회에서 `X-MMS-Lobby-Post`를 받을 수 있습니다. 현재 로비 공지의 **개인 메시지함 ID**이며 `0`은 표시할 공지가 없다는 뜻입니다. 같은 세션에서 만료되지 않은 표시 내용과 일치하면 `latest` 증가만으로 [로비 공지를 다시 조회](inbox.kr.md#get-apiannouncementslatest)하지 않아도 됩니다. 갱신할 때 헤더가 없거나 값이 다르면 다시 조회합니다. 공지가 만료되거나 삭제 확인이 필요할 때도 다시 조회합니다. 헤더를 받아도 읽음 상태는 유지됩니다.
- `pending`이 참이면 보이는 탭에서 [팝업을 예약](inbox.kr.md#post-apiinboxclaim)할 수 있습니다. 커서로는 팝업을 확인할 수 없습니다. 예약에 딸린 토큰과 개인별 ID를 사용합니다. 읽음 처리도 별도 작업입니다.
- 집계에는 개인 메시지, 제재 증거, 선물 내용이나 로그인 인증 정보가 없습니다. 조회가 실패하면 현재 계정에 해당하는 유효한 응답을 받을 때까지 표시 중인 상태를 유지합니다.

### 공개 항목

변경 사항이 없으면 `cursor`만 받습니다. `events` 배열이 있으면 활성 게스트에게 공개한 공지와 공개 항목 삭제 키가 들어 있습니다. 구독 준비를 나타내는 빈 줄은 없습니다. 배열 순서대로 적용하고 본문은 일반 텍스트로 표시합니다.

```json
{
  "cursor":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
  "events":[
    {"removed":"35"},
    {"id":37,"createdAt":1798694212732,"text":"Welcome!","announcement":true,"announcementKey":"37"}
  ]
}
```

`removed`와 키가 일치하는 창과 알림을 닫고 대기열이나 화면에 남은 사본도 지웁니다. 모르는 삭제 키는 무시합니다. 회원은 계정별 삭제 버전과 [최신 공지](inbox.kr.md#get-apiannouncementslatest)를 사용합니다.

### 접근 변경

화면 구분이나 기한 조합이 달라졌다면 세션을 새로 조회합니다. 이전 응답은 더 처리하지 않습니다. 영구 정지 해제가 확인될 때까지 잠금 화면을 유지합니다.

```json
{"accessChanged":true}
```

영구 정지가 그대로라면 `{"accessChanged":false}`를 받습니다. 어느 쪽이든 커서나 메시지함은 없습니다. [제재 세부 정보](moderation.kr.md#당사자에게-전달되는-정보)는 개인 세션 응답에 포함됩니다. 서버는 다음 화면 갱신까지의 지연과 무관하게 동작별 요청 시점에 권한을 확인합니다.

## 조회 주기와 전달 범위

| 상황 | 브라우저 동작 |
| --- | --- |
| 처음 열거나 다시 보일 때 | 즉시 첫 조회를 시작합니다. 다른 탭이 공개 공지용 Web Lock을 사용 중이면 게스트는 기다릴 수 있습니다. |
| 게스트 일시 제재 | 공개 공지 잠금을 놓거나 대기 중인 잠금 요청을 취소합니다. 제재 중에는 보이는 탭마다 권한 변경을 확인합니다. 마지막 제재가 끝나면 Web Lock을 지원하는 브라우저에서 다시 한 탭만 공개 공지를 조회합니다. |
| 사용 중 | 이전 조회가 끝난 뒤 4초 후에 다음 조회를 예약합니다. 한 번에 하나만 실행합니다. |
| 2분간 포인터나 키 입력 없음 | 15초 간격으로 확인합니다. 다시 조작하면 바로 조회합니다. 읽음 처리나 발행 후에도 일찍 확인할 수 있습니다. |
| 탭 숨김 또는 페이지 이탈 | 타이머를 멈추고 이전 커서를 버립니다. 늦게 도착한 응답은 무시합니다. 돌아오면 아직 유효한 마감 공지와 최근 공개 삭제 기록을 확인합니다. |
| 네트워크 또는 서버 오류 | 1초부터 최대 30초까지 재시도 간격을 두 배씩 늘립니다. `429`에서는 30초를 기다립니다. 정상 처리하면 초기화합니다. 서버의 작업 제한은 8초입니다. |
| [NDJSON](streams.kr.md#줄-구분과-시간-제한)을 쓰는 이전 탭 | Cloud Run에서는 서버가 구독 시작 30초 후 연결을 종료합니다. 로비에서 새로고침하면 짧은 조회 방식으로 전환됩니다. |

커서는 내부 형식을 해석하지 않고 그대로 씁니다. 유효 기간은 **45초**이며 현재 화면 구분과 세션 표시값에 묶입니다. 누락되거나 다른 세션의 값, 변경된 값, 만료된 값이면 새 조회 기준을 정합니다. URL, 영구 브라우저 저장소나 진단 로그에 남기지 마세요. 다른 계정에 늦게 도착한 응답으로 권한을 얻을 수 없습니다.

**실시간 전달은 보이는 화면에서 이어지는 조회에 의존합니다.** 게스트가 0초에 들어와서 조회한 뒤, 2초에 관리자가 게스트를 포함해 실시간 공지를 보내고, 4초에 같은 커서로 다시 조회했다고 합시다. 두 번째 응답에 공지가 들어 있습니다. 4초에 처음 들어온 사람은 이 공지를 받지 않습니다. 다음 조회 전에 나가거나 마감이 지나면 받지 못할 수 있습니다. 오프라인 회원에게도 전하려면 기본 공지를 사용하세요. 점검 예고는 전달 여유를 두고 마감 시각을 지정하세요. 메시지함이 가득 찼다면 [보관과 용량](inbox.kr.md#보관과-용량)을 참고하세요.

## 오류와 확인 방법

| 결과 | 처리 |
| --- | --- |
| `400 invalid` 또는 `415` | 화면 구분, 필드 이름, JSON 구조와 미디어 유형을 확인합니다. |
| `401 session` | 로그인 상태 표시를 중지하고 세션을 다시 조회합니다. |
| 일반 텍스트 `403 forbidden` | Origin과 필수 세션 표시값을 확인합니다. |
| `409 session_changed` | 이전 응답을 버리고 현재 세션을 확인합니다. |
| `429 limited` | 회원의 새 조회 시작과 메시지함 스트림 연결 시도가 계정당 분당 60회 한도를 공유합니다. 화면이 보이는 동안 유효한 커서로 이어서 조회하세요. |
| `503 server` | 간격을 늘려 재시도합니다. 다음 조회는 새 기준을 사용할 수 있습니다. |

탭을 숨기면 진행 중인 알림 조회가 취소될 수 있습니다. 요청과 저장소 작업이 모두 취소되면 서버는 응답을 쓰거나 실패 로그를 남기지 않습니다. 시간 초과와 별도 저장소 장애는 계속 오류로 처리합니다. [취소 검사](../../internal/transport/notifications_test.go)에서는 Go와 Firestore의 취소 오류를 모두 다룹니다.

다음 로컬 예제는 쿠키 없이 두 번 조회하고 건수만 출력합니다. [테스트 서버](../../README.kr.md#바로-실행하기)에서 실행하세요. 커서와 알림 본문은 출력하지 않습니다.

```python
import json
from urllib.request import Request, urlopen

origin = "http://127.0.0.1:8080"
headers = {"Origin": origin, "Content-Type": "application/json", "X-MMS-Session": "none"}
body = {"view": "visitor", "restrictions": "0:0"}
for check in range(2):
    req = Request(origin + "/api/notifications", json.dumps(body).encode(), headers)
    with urlopen(req, timeout=12) as response:
        assert response.headers.get_content_type() == "application/json"
        page = json.load(response)
    assert "inbox" not in page
    body["cursor"] = page["cursor"]
    print(check + 1, len(page.get("events", [])))
```

[브라우저 조회 주기](../../web/inbox.js) · [HTTP 처리](../../internal/transport/notifications.go) · [전달 코드](../../internal/account/notifications.go) · [서버 간 연동 검사](../../internal/transport/notifications_test.go)

```bash
go test -race -count=1 -run '^TestNotification|^TestCloudRunLegacyStreamBudget|^TestRestrictionEvents' ./internal/transport
go test -race -count=1 -run '^TestBatchRead$' ./internal/storage
```
