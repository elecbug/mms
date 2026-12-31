# 로그인과 계정 관리

[API 목차](README.kr.md) · [English](auth.md) · **한국어** · [세션 조회](http.kr.md#get-apiauthsession) · [오류 코드](errors.kr.md)

계정이 없어도 로비를 볼 수 있습니다. 게스트 세션을 만들면 공개 대전과 혼자 연습이 가능합니다. **회원**은 전적을 저장하고 메시지함과 비공개 대전을 이용할 수 있습니다. 신규 회원은 Google을 통해 가입한 뒤 필요할 때 로그인 아이디와 비밀번호를 추가합니다. 기존 비밀번호 전용 회원은 로그인 후 계정 관리에서 Google을 연결할 수 있습니다.

## 목적별 호출 순서

| 목적 | 조건 | 요청 순서 |
| --- | --- | --- |
| 탭 복원 | 없음 | [세션 조회](http.kr.md#get-apiauthsession) |
| 게스트로 시작 | 현재 세션이 이용 정지 상태가 아님 | [게스트](#post-apiauthguest) |
| 비밀번호로 로그인 | 기존 아이디와 비밀번호 | [로그인](#post-apiauthlogin) |
| Google로 로그인 | 이미 연결한 Google 계정 | `login` 목적의 Google 인증 → [Google 로그인](#post-apiauthgoogle) |
| 회원가입 | Google 사용 가능, 가입 허용 또는 초대 방식 | `signup` 목적의 Google 인증 → [가입](#post-apiauthsignup) |
| 로그인 수단 추가 | 로그인한 회원에게 Google 연동이 있고 비밀번호가 없음 | `setup` 목적의 Google 인증 → [아이디 설정](#post-apiauthsetup) |
| Google 연결 또는 교체 | 로그인한 회원의 현재 비밀번호 | 연결하려는 계정으로 `link` 목적의 Google 인증 → [연결](#post-apiauthlink) |
| 비밀번호 변경 | 로그인한 회원의 현재 비밀번호 | [변경](#post-apiauthpassword) |
| 비밀번호 복구 | 연결된 Google 계정과 이미 정한 아이디 | `recover` 목적의 Google 인증 → [재설정](#post-apiauthreset) |
| 회원 탈퇴 | 로그인한 회원 | 현재 비밀번호 또는 `delete` 목적의 Google 인증 → [탈퇴](#post-apiauthdelete) |
| 언어 저장 | 로그인한 회원 | [언어](#post-apiauthlanguage) |
| 현재 기기에서 로그아웃 | 모든 브라우저 | [로그아웃](#post-apiauthlogout) |

**Google 인증**은 [google-nonce](#post-apiauthgoogle-nonce), [google-verify](#post-apiauthgoogle-verify) 순서로 진행합니다. 두 요청에서 목적을 똑같이 지정하세요. 최종 요청 경로는 목적과 다를 수 있습니다. 예를 들어 `login`은 `/api/auth/google`로, `recover`는 `/api/auth/reset`으로 완료합니다.

아래 요청은 모두 같은 출처에서 보내는 JSON POST입니다. [공통 헤더와 쿠키 규칙](http.kr.md#전송-규칙)을 적용하세요. 예제의 값은 가상 데이터입니다. nonce, 인증 토큰과 인증 결과는 현재 절차에서 발급된 값으로 교체해야 합니다. 예제 인증 정보를 실제 서비스에 보내지 마세요.

### 이름과 계정 ID 및 비밀번호

- **이름** — 비밀번호 로그인 설정 후 공개 닉네임이 로그인 아이디가 됩니다. 서버는 앞뒤 공백을 제거하고 유니코드 NFC로 정규화합니다. `가-힣`, `A-Z`, `a-z`, `0-9`, `_`, `-` 조합으로 2–16자를 허용합니다. 회원을 찾을 때는 소문자로 변환합니다. 표시하는 이름은 대소문자를 유지합니다. 게스트 닉네임이 회원 이름을 선점하지는 않습니다.
- **계정 ID** — [GET /api/profile](profile.kr.md#get-apiprofile)의 `accountId`입니다. 대소문자를 구분하며 로그인 아이디를 설정해도 유지됩니다. 서버에 지정한 관리자를 식별하고 선물 대상을 찾는 데 사용할 수 있습니다. 비밀번호 로그인에는 로그인 **이름**을 입력하세요.
- **비밀번호** — 새 비밀번호는 유니코드 코드 포인트 기준 10–128자이며 공백 이외의 문자가 하나 이상 필요합니다. 서버는 비밀번호를 검사할 때 공백을 제거하거나 정규화하지 않습니다. 비밀번호 확인란은 브라우저에서 비교합니다. 서버에는 아래에 명시한 `password`나 `newPassword`만 보냅니다.
- **세션** — `user.guest`는 게스트 여부, `user.google`은 Google 연동 여부, `user.hasPassword`는 비밀번호 사용 가능 여부입니다. 정지된 사용자도 로그인하고 [본인용 안내](moderation.kr.md)를 볼 수 있습니다. 각 기능은 [제재 유형에 따라](README.kr.md#접근-권한) 사용 가능 여부가 달라집니다.

## POST /api/auth/guest

새 게스트 ID와 24시간 세션을 만듭니다. 모든 필드는 선택 사항입니다. `{}`로 요청하면 이름이 자동 생성되고 기본 외형이 적용됩니다.

```json
{"name":"PineCat","language":"en","avatar":{"hat":"mint","glasses":"round"}}
```

| 입력 | 의미 |
| --- | --- |
| `name` | 생략하거나 비워 두면 자동으로 이름을 만듭니다. |
| `language` | `en`이면 자동 이름 앞에 `Explorer`, 그 외에는 `탐험가`를 붙입니다. 뒤에는 대문자 16진수 네 자리가 붙습니다. 게스트의 언어 설정을 서버에 저장하는 필드는 아닙니다. |
| `avatar` | 게스트가 사용할 수 있는 아이템을 조합한 현재 [코디](inventory.kr.md#avatar)입니다. |

**성공** — `guest: true`인 [PublicUser](http.kr.md#publicuser)와 새 세션 쿠키를 돌려줍니다. 이 응답에서 게스트의 `language`는 `auto`입니다. 언어 선택은 브라우저에 따로 저장합니다.

**변경 사항** — 앱에서 게스트 닉네임을 바꾸면 새 게스트 세션을 시작합니다. 사용자 ID가 바뀌며 이전 세션이 무효화됩니다. 가입한 회원의 이름에는 영향이 없습니다. 이용 정지된 세션에서 이 경로로 새 게스트를 만들 수 없습니다.

**주요 오류** — `name`, `avatar`, `locked`, `suspended`, `limited`.

## POST /api/auth/login

기존 아이디와 비밀번호로 로그인합니다. 두 문자열이 모두 필요합니다.

```json
{"name":"PineCat","password":"example-only-password"}
```

**성공** — [PublicUser](http.kr.md#publicuser)와 30일짜리 새 세션을 돌려줍니다. 기존 코디와 계정 언어를 다시 불러옵니다. [기기 수 한도](http.kr.md#쿠키) 내에서 다른 기기의 로그인은 유지됩니다.

**주요 오류** — 이름 형식이 잘못되면 `name`, 인증 정보가 맞지 않거나 Google 전용 회원이면 `login`, 횟수나 동시 처리 한도를 넘으면 `limited`가 발생할 수 있습니다. 이 요청으로 신규 회원을 만들 수 없습니다.

## Google 인증

```mermaid
sequenceDiagram
    participant B as 브라우저
    participant M as MMS
    participant G as Google 버튼
    B->>M: 목적을 지정해 google-nonce 요청
    M-->>B: nonce와 HttpOnly 인증 쿠키
    B->>G: 클라이언트 ID와 nonce
    G-->>B: ID 토큰
    B->>M: 목적과 인증 토큰으로 google-verify 요청
    M-->>B: proof, 이메일, 해당 시 이름
    B->>M: proof와 동작별 필드로 최종 요청
    M-->>B: PublicUser 또는 ok, 동작에 따른 쿠키 변경
```

기존 세션 쿠키, 인증 목적별 쿠키와 입력 폼이 보관한 `proof`가 같은 절차의 값이어야 합니다. 같은 목적으로 인증을 다시 시작하면 해당 목적의 브라우저 쿠키가 교체됩니다. 다른 탭에서 계정을 바꾸거나 인증 정보를 변경하거나 인증 절차를 다시 시작하면 기존에 검증한 폼이 무효화될 수 있습니다.

### 인증 시 확인할 사항

1. 세션 응답의 `googleClientId`와 `signupMode`를 확인합니다. 필요하다면 [웹 클라이언트를 설정](../cloud-run.kr.md#google-로그인)하세요.
2. 원하는 목적으로 nonce를 요청합니다. 서버는 인증 시작 시점부터 10분간 기록을 유지합니다. 검증을 통과한 시점에 다시 10분이 주어지지 않습니다.
3. nonce와 서버에서 받은 클라이언트 ID를 Google 버튼에 전달합니다. 기본 클라이언트는 같은 출처의 프레임에 [google.html](../../web/google.html)을 열고 지정한 출처와 프레임의 메시지만 받습니다.
4. Google이 반환한 ID 토큰을 `credential`로 보냅니다. 서버는 설정한 검증기로 서명을 확인하고 사용자 식별자, 대상 클라이언트, 발급자, 시각, nonce와 인증된 주소를 검사합니다. 토큰 발급 시각이 절차 시작보다 이르거나 10분보다 오래됐거나 서버 시각보다 60초 넘게 앞서면 안 됩니다.
5. 돌려받은 `proof`는 현재 활성화된 폼에만 보관합니다. 최종 제출 전에 계정을 바꿀 수 있도록 인증한 사용자 정보를 표시하세요. 처음 발급한 인증 절차의 유효기간 안에 동작을 마쳐야 합니다.
6. 최종 동작이 성공하면 인증 결과가 소진됩니다. `google_expired`가 발생하면 기존 값을 버리고 다시 시작하세요. 초대 코드만 잘못 입력했다면 검증이 끝난 뒤에도 만료 전까지 코드를 고칠 수 있습니다.

## POST /api/auth/google-nonce

**필수 입력** — `intent`에 `login`, `signup`, `setup`, `link`, `recover`, `delete` 중 하나를 지정합니다.

```json
{"intent":"signup"}
```

**성공** — nonce를 반환하고 해당 목적의 HttpOnly Google 인증 쿠키를 설정합니다. 예제의 nonce는 형식을 보여주기 위한 값입니다.

```json
{"nonce":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}
```

`setup`, `link`, `delete`는 로그인한 회원이 사용합니다. `setup`은 Google 연동이 있고 비밀번호가 없는 경우에만 가능합니다. `recover`는 로그아웃 상태나 게스트 세션에서도 가능합니다. 로그인한 회원이 복구를 시작하면 그 회원에게 인증 절차가 연결됩니다. 가입을 닫으면 `signup` 요청이 거절됩니다.

**주요 오류** — `google_disabled`, `closed`, `session`, `suspended`, `google`, `limited`.

## POST /api/auth/google-verify

**필수 입력** — 이전과 같은 `intent`, ID 토큰을 담은 `credential`, 해당 인증 절차의 쿠키입니다.

```json
{"intent":"signup","credential":"REPLACE_WITH_GOOGLE_ID_TOKEN"}
```

**성공** — `proof`는 한 번만 사용할 수 있는 인증 결과입니다. `email`은 소문자로 변환한 인증된 주소입니다. `login`, `setup`, `recover`, `delete`일 때는 찾은 회원의 `name`도 있습니다. `signup`과 `link`에서는 생략합니다.

```json
{"proof":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA","email":"player@example.invalid"}
```

서버는 Google 사용자 식별자로 기존 연동을 찾습니다. 이메일이 일치하는 것만으로는 회원 로그인이 되지 않습니다. 가입과 연동에는 인증된 Gmail 또는 Google이 관리하는 도메인의 주소가 필요하며, 이미 사용 중인 Google 사용자 식별자와 이메일을 확인합니다. 토큰이나 이메일 원문은 계정 레코드에 저장하지 않습니다. 응답에는 이메일이 포함되므로 로그에 남기지 마세요.

**주요 오류** — `google`, `google_expired`, `google_email`, `google_taken`, `google_unknown`, `setup_required`, `session`, `google_disabled`, `limited`. 이 단계의 검증 성공만으로 로그인 계정이 바뀌지는 않습니다.

## POST /api/auth/google

기존 연동으로 로그인하려면 `intent: "login"`으로 받은 인증 결과를 사용합니다.

```json
{"proof":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
```

**성공** — [PublicUser](http.kr.md#publicuser)와 새 회원 세션을 돌려줍니다. `google: true`와 `hasPassword: false`가 동시에 성립할 수 있습니다.

**복구** — 검증 중 `google_unknown`이 발생하면 비밀번호 로그인이나 별도 회원가입 절차를 안내하세요. 사용자가 직접 선택해야 합니다. 로그인 인증 결과를 가입에 사용할 수 없습니다.

## POST /api/auth/signup

검증이 끝난 `signup` 인증 결과로 회원을 만듭니다. 현재 클라이언트는 이름과 비밀번호를 모두 생략합니다.

```json
{
  "proof":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
  "language":"en",
  "avatar":{"hat":"mint","glasses":"round"},
  "wardrobe":[null,{"hat":"gold","glasses":""}]
}
```

| 입력 | 조건 |
| --- | --- |
| `proof` | 필수입니다. 이 브라우저의 `signup` 인증 절차와 일치해야 합니다. |
| `invite` | `signupMode: "invite"`이면 필수입니다. 대소문자를 구분하는 영문자와 숫자로 정확히 8자리입니다. 공개 가입 시 생략합니다. |
| `language` | `auto`, `en`, `ko`를 선택할 수 있습니다. 기본값은 `auto`입니다. |
| `avatar`, `wardrobe` | 게스트가 쓸 수 있는 [현재 코디와 최대 4칸의 저장 코디](inventory.kr.md#avatar)입니다. 선택 사항이며 클라이언트에서 로컬 코디를 유지하기 위해 직접 전달합니다. |
| `name`과 `password` | 이전 클라이언트와의 호환을 위해 지원합니다. 둘 다 보내거나 둘 다 생략하세요. 이 방식에서도 Google 검증은 필수입니다. |

**성공** — [PublicUser](http.kr.md#publicuser)와 새 회원 세션을 돌려줍니다. 아이디와 비밀번호를 지정하지 않으면 `Cat-` 뒤에 대문자 16진수 8자리를 붙인 이름을 예약하고, `google: true`와 `hasPassword: false`로 설정합니다. 신규 회원은 10코인으로 시작합니다. 게스트 경기 결과는 회원 전적으로 이전되지 않습니다. 가입 전 기본 공지는 건너뜁니다. [공지 전달 규칙](inbox.kr.md)을 참고하세요.

**주요 오류** — `closed`, `invite`, `google_disabled`, `google`, `google_expired`, `google_taken`, `taken`, `name`, `password`, `language`, `avatar`, `locked`, `suspended`, `limited`.

## POST /api/auth/setup

Google만으로 가입한 뒤 로그인 아이디와 첫 비밀번호를 지정합니다. `intent: "setup"`으로 **기존에 연결한** Google 계정을 다시 인증하세요.

```json
{"name":"PineCat","newPassword":"example-only-password","proof":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
```

세 필드 모두 필수입니다. 선택한 아이디가 공개 닉네임이 됩니다. 계정 ID, 전적, 보유 아이템, 메시지함과 Google 연동은 유지됩니다. 서버는 이름 레코드를 이동하고 연동 정보를 갱신한 뒤 다른 기기의 세션을 취소하고 현재 세션을 교체합니다. 이후 새 비밀번호와 Google 로그인을 모두 사용할 수 있습니다.

**성공** — `google: true`와 `hasPassword: true`, 선택한 `name`이 담긴 [PublicUser](http.kr.md#publicuser)를 반환합니다.

**주요 오류** — `session`, `google`, `google_expired`, `google_unknown`, `taken`, `name`, `password`. 이미 비밀번호가 있는 회원이 이 경로로 이름을 바꿀 수는 없습니다.

## POST /api/auth/link

비밀번호 계정에 Google을 처음 연결하거나 기존 연동을 교체합니다. 먼저 로그인하세요. `intent: "link"`로 **연결하려는** Google 계정을 인증한 뒤 현재 회원 비밀번호와 새 인증 결과를 보냅니다.

```json
{"password":"example-only-password","proof":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
```

**성공** — `{"ok":true}`를 반환합니다. 현재 브라우저의 세션은 유지되며 다른 기기에서는 로그아웃됩니다. 연동을 교체하면 이전 Google 계정으로 이 회원에게 로그인할 수 없습니다. [세션](http.kr.md#get-apiauthsession)을 다시 조회해 화면에 반영하세요.

**주요 오류** — `session`, `login`, `google_taken`, `google_email`, `google`, `google_expired`, `suspended`. Google 전용 계정은 비밀번호를 먼저 설정해야 이 동작을 사용할 수 있습니다.

## POST /api/auth/password

로그인 상태에서 기존 비밀번호를 변경합니다. 두 필드가 모두 필요합니다.

```json
{"password":"example-only-password","newPassword":"second-example-password"}
```

**성공** — `{"ok":true}`를 반환하고 모든 회원 세션을 취소하며 브라우저 쿠키를 지웁니다. 다시 로그인하세요.

**주요 오류** — `session`, `login`, `password`, `limited`, `suspended`.

## POST /api/auth/reset

연동된 Google 계정으로 비밀번호를 복구합니다. `recover`로 받은 인증 결과와 새 비밀번호를 보냅니다. 서버가 인증 결과로 대상 회원을 찾습니다. 호출자가 이름이나 이메일로 대상을 고르지 않습니다.

```json
{"proof":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA","newPassword":"second-example-password"}
```

**성공** — `{"ok":true}`를 반환하고 모든 회원 세션을 취소하며 브라우저 쿠키를 지웁니다. 복구에 사용한 게스트 세션도 있으면 삭제합니다.

**주요 오류** — `google_unknown`, `google_expired`, `password`, `setup_required`. 자동 생성한 이름을 쓰는 회원은 Google로 로그인해 [아이디 설정](#post-apiauthsetup)을 먼저 마쳐야 합니다. 직접 정한 이름이 있고 비밀번호는 없는 일부 구형 Google 연동 계정은 복구로 첫 비밀번호를 설정할 수 있습니다.

## POST /api/auth/delete

**되돌릴 수 없는 작업입니다.** 전송 전에 사용자에게 대상 계정과 탈퇴 의사를 확인하세요. 현재 비밀번호를 보내거나 `intent: "delete"`로 연결된 Google 계정을 다시 인증합니다. 비어 있지 않은 `proof`를 보내면 Google 인증 방식을 사용합니다.

```json
{"password":"example-only-password"}
```

```json
{"proof":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
```

**성공** — `{"ok":true}`를 반환하고 세션 쿠키를 지웁니다. 트랜잭션에서 회원 세션을 취소하고 이름 레코드, Google 연동, 프로필과 보유 아이템, 차단 목록, 회원 조회 색인, 본인용 제재 안내와 메시지함을 삭제합니다. 상대방의 이전 전적, 방 레코드와 별도 보관하는 신고에는 이전 닉네임이 남을 수 있습니다. 과거 모든 경기 기록을 고쳐 쓰지는 않습니다.

**주요 오류** — `session`, `login`, `google_unknown`, `google_expired`, `limited`, `suspended`. 처리 결과가 불확실하면 재시도 전에 세션부터 확인하세요.

## POST /api/auth/language

회원은 여러 기기에서 사용할 언어 설정을 `auto`, `ko`, `en` 중 하나로 저장할 수 있습니다. 저장된 값과 같아도 권한은 다시 확인하며 계정 문서를 다시 쓰는 단계만 생략합니다.

```json
{"language":"ko"}
```

**성공** — `{"ok":true}`를 반환합니다. 다른 기기에서도 다음 세션 조회에서 저장한 값을 확인할 수 있습니다. `auto`는 브라우저 선호 언어 순서대로 한국어와 영어를 찾고, 둘 다 없으면 영어를 선택합니다. 게스트는 `localStorage`의 `mms:language`에 설정을 보관합니다. [기기 두 대 예제](../architecture/preferences.kr.md#기기-두-대)를 참고하세요.

**주요 오류** — `language`, `session`, `suspended`.

## POST /api/auth/logout

빈 객체를 보냅니다. Google 인증, 비밀번호, 유효한 회원 세션은 필요하지 않습니다. 다른 탭에서 새로 로그인한 계정을 로그아웃시키지 않도록 현재 세션 표시값을 보내세요.

```json
{}
```

**성공** — `{"ok":true}`를 반환합니다. 서버는 요청에 사용한 세션을 삭제하고 쿠키를 지운 뒤 `X-MMS-Session: none`을 보냅니다. 다른 기기에서는 로그인이 유지됩니다. 해당 세션을 구독하던 소켓은 접근 권한을 잃습니다.

## 구현과 테스트

[계정 식별과 세션 안내](../architecture/accounts.kr.md)에서 인증 정보 변경, 여러 탭의 동시 요청, Google 버튼 표시와 각 동작이 다른 기기에 미치는 영향을 추적합니다.

- [계정 요청 처리](../../internal/transport/http.go), [Google 인증 절차](../../internal/account/google.go), [세션 서비스](../../internal/account/account.go), [계정 트랜잭션](../../internal/account/auth.go)
- [브라우저 계정 폼](../../web/account.js), [격리된 Google 버튼](../../web/google.js), [언어 선택](../../web/i18n.js)
- [Google 선가입 계정](../../internal/account/google_first_test.go), [구형 계정과 인증 정보 변경](../../internal/account/google_test.go), [로그인과 가입 분리](../../internal/transport/http_test.go), [탭 간 계정 변경](../../internal/transport/session_test.go)
