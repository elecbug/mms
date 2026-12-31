# HTTP 공통 규칙과 세션 조회

[API 목차](README.kr.md) · [English](http.md) · **한국어** · [오류 코드](errors.kr.md) · [계정](auth.kr.md)

처음에는 `GET /api/auth/session`을 호출하세요. 이 브라우저에 로그인한 사용자가 있는지, 어떤 로그인 방식을 쓸 수 있는지, 현재 서버의 게임 규칙과 상점 가격이 무엇인지 한 번에 알 수 있습니다. 게스트를 만들기 전에도 조회할 수 있습니다.

## 첫 요청

[로컬 서버](../../README.kr.md#바로-실행하기)를 실행하고 같은 호스트와 포트를 유지하세요. 아래 예제는 임시 쿠키 파일을 사용합니다. 접속 중 `localhost`를 `127.0.0.1`로 바꾸면 요청 출처와 쿠키 적용 범위가 모두 달라집니다.

```bash
base=http://localhost:8080
curl --fail --silent --show-error "$base/api/auth/session"
```

다음 Bash 예제는 게스트를 만들고 같은 브라우저에서 게스트가 조회되는지 확인한 뒤 로그아웃합니다. curl과 Python 3가 필요합니다. 로컬 서버에서 실행하고 실제 서비스의 쿠키를 사용하지 마세요.

```bash
(
  set -eu
  base=http://localhost:8080
  jar=$(mktemp)
  trap 'rm -f "$jar"' EXIT
  curl --fail --silent --show-error -c "$jar" \
    -H "Origin: $base" -H 'Content-Type: application/json' \
    -H 'X-MMS-Session: none' \
    -d '{"name":"TestCat","language":"en"}' "$base/api/auth/guest"
  curl --fail --silent --show-error -b "$jar" "$base/api/auth/session" \
    | python3 -c 'import json,sys; u=json.load(sys.stdin)["user"]; assert u["guest"] and u["name"]=="TestCat"; print(u["name"])'
  curl --fail --silent --show-error -b "$jar" -c "$jar" \
    -H "Origin: $base" -H 'Content-Type: application/json' \
    -d '{}' "$base/api/auth/logout"
)
```

이 예제는 다른 탭과 세션을 공유하지 않습니다. 여러 탭을 여는 브라우저에서는 로그아웃을 비롯한 후속 요청에 [현재 세션 표시값](#세션-표시값)도 보내세요.

## 전송 규칙

| 항목 | 규칙 |
| --- | --- |
| 주소 | 앱과 같은 출처에서 정확한 경로로 요청합니다. HTTP 경로 앞에 버전은 붙지 않습니다. 이 앱에는 Bearer 토큰 방식이나 다른 출처의 클라이언트를 위한 API가 없습니다. |
| 조회 | 본문 없이 `GET`을 사용합니다. `/events`로 끝나는 세 경로에서 [줄 단위 스트림](streams.kr.md)을 받을 수 있습니다. 일반 GET 경로는 `HEAD`도 허용할 수 있습니다. 세 스트림은 모두 `HEAD`를 거절합니다. |
| 변경 | 앱의 정확한 `Origin`으로 `POST`를 보냅니다. `Content-Type: application/json`과 JSON 객체 한 개를 사용하고, 입력할 항목이 없으면 `{}`를 보냅니다. `/api/presence`는 본문을 읽지 않습니다. |
| 크기 | 공통 JSON 처리기는 공백을 포함해 본문을 16,384바이트까지 읽습니다. 문법, 길이, 자료형, 알 수 없는 필드, 두 번째 값 등의 문제는 보통 `400 invalid`로 응답합니다. |
| 응답 | JSON 요청이 성공하면 `200`과 `Content-Type: application/json; charset=utf-8`을 돌려줍니다. `{"ok":true}`를 주기도 하고 객체를 직접 주기도 합니다. 각 경로의 응답 구조를 확인하세요. |
| 오류 | HTTP 상태와 응답의 Content-Type을 **함께** 확인하세요. 대부분의 API 오류에는 `code`와 `error`가 있습니다. 출처나 미디어 유형 검사에서 실패하면 일반 텍스트가 옵니다. [오류 형식 전체 보기](errors.kr.md) |
| 캐시 | `/api/*`, `/ws`, `/healthz`와 HTML 페이지는 `Cache-Control: no-store`를 사용합니다. 현재 버전 주소를 쓰는 정적 파일은 1년간 변경되지 않는 파일로 캐시합니다. |
| 시각 | 별도 표시가 없으면 API와 게임의 절대 시각은 Unix 기준 밀리초입니다. 기간은 필드 이름에 따라 초, 밀리초, 분 단위입니다. 쿠키 만료 시각은 HTTP 날짜 형식입니다. |
| 식별자 | 계정 ID, 방 코드, 플레이어 자리, 메시지 번호, 공지 키, 구매 항목 키, Google 인증 결과를 각각 구분하세요. 화면에 보이는 이름으로 권한을 판단하면 안 됩니다. |
| 호환성 | 문서에 나온 필드명을 쓰고 해당 동작에 필요한 값만 보내세요. 응답에 모르는 필드가 추가되면 무시하세요. 필드 생략과 명시적인 JSON `null`의 의미가 다를 수 있습니다. |

Go 디코더는 요청을 받을 자료형을 기준으로 필드를 검사합니다. 여러 `/api/auth/*` 동작이 요청 자료형을 공유해서 다른 동작용 필드가 허용된 뒤 무시될 수도 있습니다. 실제 권한, 필수 값의 조합과 소유 여부는 각 처리기에서 다시 확인합니다. 문서에서 해당 동작에 지정한 필드만 사용하세요.

### 동일 출처 검사

서버는 프로토콜과 요청의 `Host`를 합친 값에 일치하는 `Origin` 헤더가 정확히 하나 있는지 확인합니다. 기본값 이외의 포트 번호도 일치해야 합니다. 대소문자는 구분하지 않습니다. TLS로 요청하거나 보안 쿠키를 쓰면 `https`, 그 외에는 `http`입니다. 끝에 슬래시가 붙거나 호스트 또는 포트가 다르면 거절됩니다. 서버는 `X-Forwarded-Proto`로 프로토콜을 결정하지 않습니다.

- 모든 POST와 WebSocket 업그레이드에는 올바른 `Origin`이 필요합니다. 브라우저에서는 자동으로 보내며 별도 HTTP 도구로 시험할 때는 직접 지정하세요.
- `GET /api/announcements`와 `GET /api/restrictions/events`는 `Origin`이 있을 때 확인합니다. 같은 출처의 브라우저 GET 요청에는 이 헤더가 없을 수 있습니다.
- [알림 확인](notifications.kr.md), `GET /api/announcements/events`와 `GET /api/restrictions/events`는 쿠키가 없어도 비어 있지 않은 `X-MMS-Session`을 요구합니다. 계정이 없는 방문자는 공개 공지를 확인할 수 있습니다.
- 서버는 출처와 세션 표시값을 확인한 뒤 세션, 역할, 동작별 허용 조건을 따로 검사합니다.

### 쿠키

| 용도 | 로컬 기본 이름 | 보안 쿠키 사용 시 | 발급 시 유효기간 |
| --- | --- | --- | --- |
| 게스트 또는 회원 | `mms_session` | `__Host-mms_session` | 게스트 24시간, 회원 30일 |
| Google 인증 절차 | `mms_google_<intent>` | `__Host-mms_google_<intent>` | 인증 절차를 시작한 시점부터 10분 |
| 접속자 집계 | `mms_presence` | `__Host-mms_presence` | 90초, 접속 확인 요청마다 갱신 |

서버는 현재 호스트에만 적용되는 쿠키에 `Path=/`, `HttpOnly`, `SameSite=Lax`를 지정합니다. 보안 쿠키에는 `Secure`도 붙습니다. 쿠키 만료 전에도 서버가 세션을 취소할 수 있습니다. 일반 조회로 로그인 기한이 늘어나지는 않습니다. 로그인, 게스트 생성, 로그인 ID 설정에 성공하면 이 브라우저의 이전 세션을 교체합니다. 회원별로 세션 키를 최대 10개 유지하고 10개 모두 살아 있으면 새 기기를 추가할 때 가장 오래된 세션을 취소합니다.

브라우저의 쿠키 관리 기능이나 분리된 쿠키 파일을 사용하세요. URL, 로그, 브라우저 저장소와 WebSocket 메시지에 인증 정보를 복사하지 마세요. Google 인증 절차 쿠키, Google ID 토큰, 검증 결과인 `proof`와 세션 표시값은 각각 용도가 다릅니다.

### 세션 표시값

1. 세션 조회에 성공하면 응답에서 `X-MMS-Session`을 읽습니다. 세션 쿠키가 없을 때는 `none`이고, 있으면 해당 쿠키에서 계산한 값입니다. 쿠키가 남아 있으면 `user`가 `null`이어도 `none` 이외의 값이 올 수 있습니다.
2. 요청을 시작한 계정 화면과 함께 이 값을 보관합니다. 계정, 상점, 메시지함, 채팅, 관리자 요청에 `X-MMS-Session` 헤더를 하나만 보내세요. WebSocket에서는 첫 메시지의 `sessionMarker` 필드에 넣습니다.
3. 세션 쿠키를 발급하거나 지우는 동작의 응답에서 새 표시값을 받습니다. 이전 계정에서 보낸 요청의 늦은 응답은 버립니다. 기본 웹 클라이언트는 `mms-session` 브로드캐스트 채널로 다른 탭에도 변경 사실을 알립니다.
4. `409 session_changed` 또는 `401 session`을 받으면 이전 계정 화면에서 작업을 중지합니다. 이전 표시값을 빼고 `GET /api/auth/session`을 다시 호출하세요. 오래된 구독은 닫고, 도중에 끊긴 변경 작업은 사용자가 다시 확인해야 합니다. 다른 계정으로 요청을 자동 재전송하면 안 됩니다.

표시값으로 이전 탭의 요청이 새 계정에 적용되는 일을 막습니다. 실제 인증은 HttpOnly 쿠키가 담당합니다. 호환성을 위해 대부분의 요청에서 표시값을 생략할 수 있습니다. 검사 대상 요청에서 헤더를 여러 번 보내거나 값이 일치하지 않으면 `409`입니다. 세션 조회와 접속자 집계는 전달된 표시값을 확인하지 않습니다. [스트림](streams.kr.md)에서는 제재 변경을 감지하기 위해 `X-MMS-Restrictions`도 사용합니다.

### 버전 변경 감지

`GET /api/auth/session`, `POST /api/presence`와 `X-MMS-Presence: 1` 헤더가 있는 `POST /api/notifications`는 `X-MMS-Client-Version`을 돌려줍니다. 서버에 포함된 [웹 파일 묶음의 버전](../architecture/assets.kr.md)입니다. 브라우저는 `/static/<version>/`의 버전과 비교해 로비에 업데이트 버튼을 표시합니다. 이 값으로 API 스키마나 사용자를 식별하지 마세요. 순차 배포 중 브라우저가 형식은 맞지만 다른 버전의 해시로 요청하면, 서버가 현재 파일을 `no-store`로 보낼 수 있습니다.

## GET /api/auth/session

**권한** — 누구나 본문 없이 조회할 수 있습니다. 이 요청으로 게스트가 만들어지지 않습니다. 성공하면 세션 표시값과 클라이언트 버전이 모두 응답 헤더에 들어갑니다.

| 필드 | 자료형 | 용도 |
| --- | --- | --- |
| `user` | [PublicUser](#publicuser) 또는 `null` | 유효한 로그인이 없으면 `null`입니다. 정지된 사용자도 사용자 객체가 있을 수 있습니다. |
| `signupMode` | `open`, `invite` 또는 `closed` | 가입 정책입니다. Google 클라이언트 ID가 비어 있으면 가입할 수 없습니다. |
| `googleClientId` | 문자열 | Google 버튼용 클라이언트 ID입니다. 비활성화하면 비어 있습니다. |
| `levels` | 난이도별 객체 | 값마다 정수 `width`, `height`, `mines`가 있습니다. `normal`은 서버 설정에 따라 달라집니다. |
| `idleSeconds`, `graceSeconds` | 숫자 | 하드코어 자동 열기 대기 시간과 재접속 유예 시간입니다. 둘 다 초 단위로 소수 설정을 허용합니다. |
| `scoreRate`, `cellBonus` | 숫자 | 설정한 기본 점수와 안전한 칸 하나당 점수입니다. 하드코어는 기본 점수를 초당 누적합니다. |
| `normalScoring` | 객체 | 행동당 `actionPoints`, 칸당 `cellBonus`, 초당 `scoreRate`, 누적 한도 `scoreLimit`입니다. 내부의 `scoreRate`는 최상위 값과 다릅니다. |
| `minePenalty`, `stunSeconds` | 숫자 | 일반 모드에서 차감할 점수의 양수 값과 행동 불능 시간입니다. 기본값은 30점과 2초입니다. |
| `botLevels` | 배열 | 인덱스 0이 1단계입니다. 각 항목에 `paceMs`, `mistake`(백분율), `firstCoins`, `secondCoins`가 있습니다. 자동 선택은 별도 단계가 없습니다. |
| `shop` | 배열 | 각 항목은 카탈로그 문자열 `item`과 정수 코인 가격 `price`를 담습니다. [상품 구매](inventory.kr.md#post-apishopbuy) 전에 확인하세요. |

기본 점수 설정과 관련된 필드를 발췌했습니다. 실제 응답에는 표의 다른 항목도 함께 들어갑니다.

```json
{
  "user": null,
  "scoreRate": 10,
  "cellBonus": 1,
  "normalScoring": {
    "actionPoints": 10,
    "cellBonus": 1,
    "scoreRate": 0.5,
    "scoreLimit": 4
  },
  "idleSeconds": 8,
  "graceSeconds": 30,
  "minePenalty": 30,
  "stunSeconds": 2
}
```

| 난이도 키 | 기본 가로 × 세로 | 지뢰 수 |
| --- | --- | ---: |
| `easy` | 8 × 8 | 10 |
| `normal` | 12 × 12 | 25 |
| `hard` | 16 × 16 | 45 |
| `expert` | 16 × 30 | 99 |
| `giant` | 48 × 64 | 600 |
| `mega` | 100 × 100 | 2,000 |

진행 중인 경기에서는 [방 상태](state.kr.md)의 크기와 점수 규칙, 타이머를 사용하세요. 저장한 라운드는 현재 로비 설정과 다른 규칙을 유지할 수 있습니다.

### PublicUser

세션 조회에서는 이 객체가 `user`에 들어갑니다. 로그인, 가입, 로그인 ID 설정, 게스트 생성은 이 객체를 직접 반환합니다. 고유 계정 ID와 관리자 여부는 회원이 [본인 프로필](profile.kr.md)에서 조회할 수 있습니다.

```json
{
  "avatar": {"hat": "", "glasses": ""},
  "name": "TestCat",
  "guest": true,
  "google": false,
  "hasPassword": false,
  "language": "auto"
}
```

| 필드 | 표시 조건과 의미 |
| --- | --- |
| `avatar` | 항상 있습니다. 현재 [코디](inventory.kr.md)의 `hat`과 `glasses`는 값이 비어 있어도 전달됩니다. |
| `name` | 항상 있습니다. 게스트 이름은 다른 사용자의 이름과 같을 수 있습니다. |
| `guest`, `google`, `hasPassword` | 항상 있습니다. 세션 유형과 가능한 로그인 수단을 나타내는 불리언입니다. |
| `language` | 항상 있습니다. `auto`는 브라우저 언어를 따릅니다. 회원은 `en`, `ko`도 저장할 수 있습니다. 게스트의 언어 선택은 기기에 보관합니다. |
| `muteUntil`, `suspendUntil` | 현재 유효한 제재만 나타납니다. Unix 밀리초 단위의 절대 종료 시각입니다. |
| `permanent` | 영구 정지일 때만 `true`로 나타납니다. 이때 `suspendUntil`은 `253402300799999`입니다. |
| `serverTime` | 현재 제재가 있을 때 서버의 시각을 밀리초로 제공합니다. 처음 남은 시간을 계산할 때 사용하세요. |
| `restrictions` | [본인용 안내](moderation.kr.md) 배열이며 생략될 수 있습니다. 저장된 안내가 없어도 제재가 유효할 수 있으므로 기한 필드로 접근 가능 여부를 판단하세요. |

## POST /api/presence

**권한** — 출처가 일치하는 누구나 가능합니다. 계정과 세션 표시값은 필요하지 않습니다. 인원수만 따로 조회하려면 `{}`를 보냅니다. 브라우저는 화면에 들어오거나 돌아오면 첫 알림 조회에 `X-MMS-Presence: 1`을 넣어 인원수를 요청합니다. 화면이 보이는 동안 약 30초 간격으로 갱신합니다. 화면이 보이는 동안 통합 응답에 인원수가 없거나 응답이 늦을 때 이 API를 사용합니다. 페이지를 떠나면 대체 조회를 중단합니다.

```json
{"online": 12}
```

`online`은 최근 활동한 브라우저 키의 수입니다. 접속자 쿠키를 공유하는 탭들은 로그인이나 로그아웃을 거쳐도 보통 한 번만 집계되고 브라우저 프로필을 분리하면 별도로 집계됩니다. 최근 90초를 대상으로 하며 각 서버는 요청이 있을 때 보통 10초 간격으로 공유 저장소와 합칩니다. 병합 도중 클라이언트가 요청을 취소하면 다음 요청이 즉시 재시도할 수 있습니다. 로컬과 공유 집계는 각각 최대 10,000개까지 저장합니다. [동기화 사이에는 이전 수치가 보일 수 있습니다](../architecture/presence.kr.md#서버-두-대와-브라우저-두-개). 저장소에 문제가 생기면 일반 텍스트 `503 unavailable`을 돌려주며 브라우저는 접속자 표시를 숨기고 게임을 계속합니다.

## GET /livez

저장소를 조회하지 않고 HTTP 프로세스의 응답 여부를 확인합니다. `200`과 텍스트 `ok` 뒤에 줄바꿈을 보냅니다. 기본 캐시 정책은 `no-cache`입니다.

## GET /healthz

5초 제한으로 저장소의 `mms_health/check`를 읽고 서버가 종료 중인지 확인합니다. 검사 문서는 없어도 됩니다. 성공하면 `200`과 `ok`, 실패하면 `503`과 `unavailable`을 줄바꿈이 붙은 일반 텍스트로 보냅니다. 캐시는 `no-store`입니다. Google 로그인, WebSocket 업그레이드와 데이터베이스 쓰기는 이 검사에 포함되지 않습니다.

## 구현과 테스트

- [경로 등록, 공통 요청 처리와 세션 응답](../../internal/transport/http.go), [세션 테스트](../../internal/transport/session_test.go)
- [동접자 집계 구현](../../internal/transport/presence.go), [동접자 테스트](../../internal/transport/presence_test.go), [브라우저 접속 확인](../../web/presence.js)
- [브라우저 요청 처리](../../web/ui.js), [정적 파일 버전 관리](../../web/assets.go), [캐시 테스트](../../internal/transport/assets_test.go)
- [서버 시간 제한](../../cmd/server/main.go), [지원하는 설정](../development.kr.md#로컬-설정)
