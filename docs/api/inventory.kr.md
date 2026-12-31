# 코디, 구매, 업적과 선물

[API 목차](README.kr.md) · [English](inventory.md) · **한국어** · [프로필](profile.kr.md) · [플레이어용 카탈로그](../cosmetics.kr.md) · [편집기 동작](../architecture/avatars.kr.md#편집기-상태)

[코디 저장](#post-apiauthavatar) · [상점](#post-apishopbuy) · [보상 수령](#post-apiperksclaim) · [수신자 조회](#post-apiauthrecipient) · [아이템 선물](#post-apiauthgift) · [코인 선물](#post-apiauthgift-coins)

현재 외형은 `GET /api/auth/session`에서, 잔액과 보유 아이템, 저장 코디와 획득한 업적은 `GET /api/profile`에서 조회합니다. 변경할 때는 [같은 출처의 JSON 요청과 현재 세션 표시값](http.kr.md#전송-규칙)을 사용하세요. 아이템 지급과 코디 저장은 별개의 동작입니다.

## 용도에 맞는 키 찾기

같은 디자인을 여러 식별자로 표현할 수 있습니다. 금색 트로피의 경우 수령할 때는 `quick10`, 선물할 때는 `head:trophy`, 코디에 저장할 때는 `{"head":"trophy"}`를 사용합니다.

| 동작 | 입력 또는 조회 위치 | 예시 |
| --- | --- | --- |
| 판매 상품 구매 | `shop[].item` | `hand:phoenix` |
| 소유 여부 확인 | `inventory`의 키 | `hand:phoenix` 또는 `quick10` |
| 달성한 업적 수령 | `achievements`의 키 | `quick10` |
| 해당 로비 알림 표시 확인 | `pendingPerks`에서 받은 정확한 항목 | `{"quick10":1798694212732}` |
| 디자인 선물 | 카탈로그 `slot:value` | `head:trophy` |
| 착용 | Avatar 필드에 넣는 값 | `{"head":"trophy"}` |

### Avatar

Avatar는 현재 착용한 코디 전체입니다. 필드마다 문자열을 사용합니다. 입력할 때 필드를 생략하면 빈 문자열과 같은 의미입니다. 응답에 `hat`과 `glasses`는 항상 포함되고 그 외 빈 필드는 생략될 수 있습니다. 화면에 표시하는 이름, HTML 색상이나 이미지 주소를 보내지 마세요.

| 필드 | 의미 | 빈 값 | 카탈로그 그룹 |
| --- | --- | --- | --- |
| `fur` | 털색 | 화이트 | `fur` |
| `mark` | 얼굴 무늬 | 홍조 | `mark` |
| `mood` | 표정 | 무표정 | `mood` |
| `head` | 모자 디자인 | 광부 헬멧. 맨머리는 `bare`입니다. | `head` |
| `hat` | 모자 색 | 자동 | `palette` |
| `glasses` | 안경 디자인 | 없음 | `glasses` |
| `frame` | 안경테 색 | 자동 | `palette` |
| `lens` | 눈 색 | 원래 눈 색 | `palette` |
| `neck` | 목 장식 | 없음 | `neck` |
| `accent` | 장식 색 | 자동 | `palette` |
| `left`, `right` | 양손에 따로 착용하는 소품 | 빈손 | `hand` |
| `decoration` | 등 장식 | 없음 | `decoration` |
| `effect` | 주변 효과 | 없음 | `effect` |

`hand`와 `palette`는 여러 부위가 공유하는 카탈로그 그룹으로, Avatar 필드에 직접 쓰지 않습니다. 소품 하나를 해금하면 어느 한 손이나 양손에 모두 착용할 수 있습니다. 팔레트 하나를 해금하면 네 색상 필드에 각각 적용할 수 있습니다. 로봇 고양이는 AI 전용입니다. `decoration:robot`은 플레이어가 착용할 수 있는 로봇 날개입니다.

#### 무료 값

위의 빈 기본값은 항상 유효합니다. 아래 값도 구매나 업적 없이 쓸 수 있습니다.

| 그룹 | 값 |
| --- | --- |
| `fur` | `tabby`, `ginger`, `siamese`, `calico`, `tortie`, `black`, `tuxedo`, `cream`, `silver`, `lilac`, `peach` |
| `mark` | `heart`, `freckle`, `bandage`, `whiskers`, `bolt`, `star`, `dots` |
| `mood` | `smile`, `wink`, `doze`, `star`, `shock`, `grin`, `heart` |
| `head` | `bare`, `cap`, `beanie`, `wizard`, `crown`, `sprout`, `chef`, `ribbon`, `frog` |
| `glasses` | `round`, `square`, `shades`, `heart`, `visor`, `mono`, `patch` |
| `neck` | `scarf`, `bell`, `bow`, `bandana`, `gem`, `sailor`, `camera` |
| `hand` | `pick`, `flag`, `fish`, `milk`, `wand`, `balloon`, `flower`, `sword`, `shovel`, `lantern`, `gamepad` |
| `palette` | `blue`, `gold`, `mint`, `violet`, `rose`, `coral`, `ice`, `ink`, `lime` |
| `effect` | `stars`, `hearts`, `bubbles`, `music`, `lightning`, `snow`, `leaves` |

#### 상점 키

현재 판매 상품 64개를 접두어별로 묶었습니다. 괄호 안은 가격입니다. 접두어 뒤에 값 하나를 붙여 키를 만드세요. 예를 들어 `mark:cherry`는 10코인입니다. 배포로 가격이 바뀔 수도 있으므로 결제에는 항상 최신 `shop` 응답을 사용하세요.

| 접두어 | 값과 코인 가격 |
| --- | --- |
| `fur:` | `panda` (30), `bengal` (30), `snowleopard` (30), `redpanda` (30), `marble` (30), `cloud` (30), `galaxy` (30), `koi` (30), `cookie` (35), `orca` (45), `tiger` (55), `jade` (85), `opal` (220) |
| `mark:` | `cherry` (10), `crescent` (10), `petals` (10), `stripes` (10), `diamond` (10), `paw` (10), `clover` (10), `blaze` (20), `constellation` (40) |
| `mood:` | `angry` (15), `tears` (15), `pleading` (15), `dizzy` (15), `smug` (15), `content` (15), `tongue` (15), `sparkle` (15), `yawn` (15), `determined` (25), `coin` (55) |
| `head:` | `mushroom` (35), `orbit` (40), `pilot` (55), `pirate` (90), `dragon` (300) |
| `glasses:` | `flower` (30), `goggles` (65), `neon` (125) |
| `neck:` | `prism` (20), `headphones` (50), `compass` (100) |
| `hand:` | `phoenix` (30), `ramen` (35), `boba` (40), `saber` (100), `wyvern` (250) |
| `palette:` | `sunset` (20), `lagoon` (20), `sakura` (20), `nebula` (20), `honey` (20), `matcha` (20), `berry` (20), `midnight` (20), `peacock` (25), `volcano` (35), `champagne` (70) |
| `effect:` | `aurora` (50), `butterflies` (80), `meteors` (160), `eclipse` (400) |

#### 수령 키와 선물 키

수령 가능한 업적 ID 18개와 착용값을 연결한 표입니다. [아이템 이름과 공개 조건](../cosmetics.kr.md#지급과-착용)을 참고하세요. 특수 특전의 조건은 서버가 해당 회원의 `perkConditions`에 반환한 경우에만 표시하세요.

| 수령 및 보유 ID | 선물 키 | Avatar 필드 | 값 |
| --- | --- | --- | --- |
| `quick10` | `head:trophy` | `head` | `trophy` |
| `wins100` | `neck:medal` | `neck` | `medal` |
| `wins200` | `glasses:comet` | `glasses` | `comet` |
| `wins500` | `effect:fireworks` | `effect` | `fireworks` |
| `wins1000` | `head:laurel` | `head` | `laurel` |
| `decoration:robot` | `decoration:robot` | `decoration` | `robot` |
| `decoration:demon` | `decoration:demon` | `decoration` | `demon` |
| `decoration:angel` | `decoration:angel` | `decoration` | `angel` |
| `dollar` | `glasses:dollar` | `glasses` | `dollar` |
| `detector` | `hand:detector` | `left` / `right` | `detector` |
| `laser` | `glasses:laser` | `glasses` | `laser` |
| `comeback` | `head:comeback` | `head` | `comeback` |
| `ghost` | `fur:ghost` | `fur` | `ghost` |
| `superghost` | `fur:superghost` | `fur` | `superghost` |
| `scope` | `glasses:scope` | `glasses` | `scope` |
| `cosmos` | `effect:cosmos` | `effect` | `cosmos` |
| `hourglass` | `hand:hourglass` | `left` / `right` | `hourglass` |
| `battlefield` | `effect:battlefield` | `effect` | `battlefield` |

일반 회원은 `decoration:early`를 선물로만 얻을 수 있습니다. `decoration:admin`은 관리자 역할 전용이며 선물할 수 없습니다. 둘 다 업적 수령 ID가 없습니다. 착용 가능한 등 장식을 확인할 때는 [프로필](profile.kr.md)의 `decorations` 배열을 이용하세요.

## POST /api/auth/avatar

**권한** — 로비 이용 권한이 있는 게스트 또는 회원입니다. 서버는 현재 코디 전체와 전송된 모든 저장 코디를 함께 확인합니다. 관리자 권한이 있는 회원은 유효한 디자인을 모두 착용할 수 있습니다.

```json
{
  "avatar": {
    "fur": "tabby", "mark": "freckle", "mood": "smile",
    "head": "cap", "hat": "mint", "glasses": "round", "frame": "gold",
    "lens": "ice", "neck": "scarf", "accent": "coral",
    "left": "pick", "right": "flag", "effect": "stars"
  },
  "wardrobe": [null, {"fur": "calico", "head": "bare"}, null, null]
}
```

- 유지할 `avatar` **전체**를 보내세요. 이 동작은 현재 외형을 교체합니다. `{"avatar":{}}`는 기본 외형으로 복원합니다. `avatar`를 생략하고 `wardrobe`만 보내도 현재 착용 코디가 초기화됩니다.
- `wardrobe`를 생략하거나 `null`로 보내면 기존 회원 코디 목록을 보존합니다. 배열을 보내면 전체 목록을 교체합니다. 비울 때는 `[]`를 사용합니다. 중간의 빈자리는 `null`로 유지하세요. 최대 4칸까지 허용합니다.
- 착용 중인 외형과 같아도 아이템 사용 권한을 다시 확인합니다. 외형이 같으면 회원 계정 문서 갱신을 생략하며 함께 보낸 `wardrobe`는 전적 문서에 저장합니다.
- 게스트는 착용 중인 코디를 세션에 저장할 수 있습니다. 함께 보낸 저장 코디는 게스트 권한으로 검사하지만 서버에 저장하지 않습니다. 브라우저에서 게스트 코디를 로컬로 보관하고 [가입](auth.kr.md#post-apiauthsignup)할 때 함께 보낼 수 있습니다.
- 보낸 슬롯 중 하나라도 만료되거나 사용할 수 없는 아이템을 포함하면 전체 변경을 거절합니다. 예전 코디를 다시 쓰기 전에 현재 프로필을 읽으세요. 이미 입장한 방에서는 입장 시 복사한 외형을 유지합니다.

**성공** — `{"ok":true}`입니다. 현재 외형은 세션에서, 저장 코디는 프로필에서 다시 읽으세요.

**주요 오류** — 유효하지 않은 값이나 슬롯 수 초과는 `avatar`, 접근할 수 없는 디자인은 `locked`, 권한 오류는 `session` 또는 `suspended`입니다.

### Ownership

보유 목록의 각 값은 소유 기록입니다. 시각 단위는 Unix 밀리초입니다.

```json
{"grantedAt":1798694212732,"gift":"head:trophy"}
```

| 필드 | 의미 |
| --- | --- |
| `grantedAt` | 양수인 지급 시각입니다. 이 시점부터 아이템이 활성화됩니다. |
| `expiresAt` | 선택 항목입니다. 이 종료 시각부터 사용할 수 없습니다. 0 또는 생략은 영구입니다. |
| `gift` | 선물에 사용한 카탈로그 키입니다. 구매와 일반 획득은 보통 생략합니다. 선물이 활성화된 동안 나중에 업적을 수령하면 선물 출처가 보존될 수 있습니다. |

지급 가능 기간은 새로 받을 수 있는지를 결정합니다. 사용 기간은 개별 지급 건을 얼마나 오래 착용할 수 있는지 결정합니다. 이미 획득한 업적은 지급 가능 기간이 끝난 뒤에도 수령할 수 있습니다. 코디를 불러올 때 만료된 아이템은 기본값으로 복원합니다.

## POST /api/shop/buy

**권한** — 로비 이용 권한이 있는 회원입니다. 관리자는 모든 디자인에 접근할 수 있으므로 유효한 상품을 올바른 가격으로 구매하려 하면 `shop_owned`를 받습니다.

```json
{"item":"mark:cherry","expectedPrice":10}
```

`item`은 필수입니다. 최신 판매 목록의 키를 사용하세요. 확인 화면의 가격과 일치할 때만 결제하려면 정수 `expectedPrice`를 보내세요. 생략하거나 `null`이면 가격 대조를 건너뜁니다. 실제 차감액은 서버의 현재 가격으로 결정합니다.

**성공** — `coins`와 갱신한 `inventory`를 반환합니다. 아래는 신규 회원의 10코인을 모두 쓴 예입니다. 잔액이 0이어도 표시하세요.

```json
{"coins":0,"inventory":{"mark:cherry":{"grantedAt":1798694212732}}}
```

차감과 영구 지급은 함께 확정됩니다. 구매 후에도 착용한 외형은 그대로입니다. 적용하려면 [코디 저장](#post-apiauthavatar)을 별도로 호출하세요. 응답을 받지 못한 경우 재시도 전에 프로필을 확인하세요.

**주요 오류** — 판매 목록에 없으면 `shop_item`, 이전 가격이면 `price_changed`가 발생합니다. `insufficient_coins`, `shop_owned`, `limited`도 확인하세요. 일반 회원은 최종 지급 단계보다 잔액을 먼저 검사하므로 잔액이 적으면 재구매 시도에도 잔액 부족 오류가 발생할 수 있습니다.

## POST /api/perks/ack

**권한** — 로비 이용 권한이 있는 회원입니다. 실제로 표시한 알림만 확인 처리하세요. 비어 있지 않은 ID와 `pendingPerks`에서 받은 **원래 양수 시각**으로 구성한 객체를 한 항목 이상 보냅니다.

```json
{"pendingPerks":{"wins100":1798694212732,"decoration:robot":1798694212732}}
```

**성공** — `{"ok":true}`입니다. ID와 시각이 모두 일치하는 항목만 지웁니다. 알 수 없는 ID나 이전의 양수 시각은 무시합니다. 올바른 확인 요청을 반복해도 업적을 획득하거나 보상을 수령하지 않습니다.

**주요 오류** — 빈 객체, 빈 ID, 양수가 아닌 시각이나 다른 자료형은 `invalid`입니다. 공통 세션 오류도 발생할 수 있습니다.

## POST /api/perks/claim

**권한** — 로비 이용 권한이 있는 회원입니다. 획득한 업적을 사용자가 클릭하면 `id`에 수령 ID를 보냅니다.

```json
{"id":"wins100"}
```

**성공** — [갱신한 프로필](profile.kr.md#get-apiprofile) 전체를 돌려줍니다. 업적 달성 시 `earnedAt`과 수령 예정인 `coins`가 기록됩니다. 첫 수령에 성공하면 `claimedAt`을 추가하고 아이템을 영구 해금하며 최대 5코인을 지급합니다. 수령한 업적의 `coins`에는 실제 지급액이 반영됩니다. 같은 ID로 재요청하면 중복 지급 없이 프로필만 반환합니다.

- 달성 전에 선물로 아이템을 받아 착용할 수 있습니다. 그 뒤 업적을 달성해도 코인 보상을 받을 수 있습니다.
- 구형 데이터 변환 시 이전에 달성한 것으로 인정되는 보상은 추가 코인 0개로 수령 완료 처리합니다.
- [로비 알림 표시 확인](#post-apiperksack)은 별도로 처리합니다. 알림만 지우면 보상을 받지 못합니다.

**주요 오류** — 수령할 수 없거나 알 수 없는 ID는 `achievement`, 아직 달성하지 않은 업적은 `achievement_locked`입니다.

## POST /api/auth/recipient

**권한** — 관리자입니다. 개인 메시지, 아이템, 코인 선물을 보내기 전에 사용합니다.

```json
{"name":"PineCat"}
```

`name`에는 회원 닉네임 또는 대소문자를 구분하는 계정 ID를 넣습니다. 서버는 공백을 제거하고 NFC 정규화를 적용합니다. 유효한 2–16자 닉네임 형식이면 닉네임으로 먼저 조회합니다. 그 외의 계정 ID에는 영문자, 숫자, 밑줄과 하이픈을 사용한 16–128자를 허용합니다. 수신자의 계정 화면에서 전체 ID를 복사해 사용하세요.

**성공** — 프로필 정보 없이 `{"ok":true}`를 돌려줍니다. 조회만으로 이름을 예약하지 않습니다. 실제 발송 트랜잭션에서 수신자를 다시 찾습니다. 사용자가 로그인 이름을 설정하면서 이름이 바뀔 수 있다면 고유 계정 ID를 사용하세요.

**주요 오류** — `name`, `gift_self`, `gift_recipient`, `admin_required`, `session`입니다. 게스트 이름으로 게스트에게 보낼 수 없습니다. 같은 이름의 가입 회원이 있으면 해당 회원이 선물을 받을 수 있습니다.

## POST /api/auth/gift

**권한** — 관리자입니다. `name`과 선물 키 `item`이 필요합니다. 발송 전 수신자와 아이템을 확인하세요.

```json
{"name":"PineCat","item":"decoration:early"}
```

**성공** — `{"ok":true}`입니다. 서버는 아이템 지급과 [메시지함 항목](inbox.kr.md) 생성을 하나의 트랜잭션에서 처리합니다. 수신자가 착용 중인 코디와 달성 업적은 그대로입니다. 지급에 실패하면 메시지를 만들지 않습니다.

- 양손에는 `hand:fish`, 네 색상 필드에는 `palette:blue`, 주변 효과에는 `effect:cosmos` 같은 키를 사용합니다. 이전의 `left:`, `right:`와 부위별 무료 색상 키가 기존 기록에 남아 있을 수 있습니다. 유료 팔레트는 공용 키만 사용합니다.
- `decoration:cosmos`는 `effect:cosmos`의 이전 표기입니다. 구형 코디를 복원할 때 활성화된 우주의 지배자는 주변 효과 필드로 옮깁니다.
- 이름이 있는 기본 아이템의 선물 키는 `head:default`, `fur:default`, `mark:default`, `mood:default`입니다. 착용할 때는 빈 문자열입니다. 장비 해제, `head:bare`와 자동 색상은 편집기에서만 선택합니다.
- 이미 활성화된 아이템이나 같은 권한의 공용 부위 아이템이 있으면 중복 지급을 거절할 수 있습니다. 달성 후 미수령 상태인 업적만으로 선물을 막지는 않습니다.

**주요 오류** — 수신자 오류, 잘못됐거나 금지된 아이템을 뜻하는 `avatar`, `gift_owned`, `gift_unavailable`, `inbox_full`입니다.

## POST /api/auth/gift-coins

**권한** — 관리자입니다. 지급 건마다 고유 요청 ID 하나를 사용합니다. 응답이 사라져 같은 지급을 재시도할 때는 그 ID를 유지하세요.

```json
{"name":"PineCat","amount":25,"requestId":"7cd836a5763149eaa29f240c875cee51"}
```

| 필수 입력 | 의미 |
| --- | --- |
| `name` | [수신자 조회](#post-apiauthrecipient)와 같은 수신자 값입니다. |
| `amount` | 1–100,000 사이의 정수입니다. 양 끝값을 허용합니다. |
| `requestId` | 영문자, 숫자, 하이픈 또는 밑줄을 사용한 16–64자입니다. 웹 클라이언트는 무작위 16바이트를 32자리 16진수로 변환합니다. |

**성공** — `{"ok":true}`입니다. 트랜잭션에서 잔액과 메시지함에 지급 내용을 반영하고 24시간짜리 지급 기록을 저장합니다. 수신자 잔액은 반환하지 않습니다. 지급 기록은 발송 관리자와 요청 ID를 기준으로 찾으며 실제 수신 계정 ID와 수량을 대조합니다.

| 재시도 | 결과 |
| --- | --- |
| 24시간 안에 같은 요청 ID, 같은 계정과 수량 | 여전히 수신자를 찾을 수 있으면 중복 지급이나 새 메시지 없이 성공합니다. |
| 지급 기록이 남아 있을 때 같은 요청 ID, 다른 계정이나 수량 | `409 coin_gift_conflict`입니다. |
| 새 요청 ID 또는 지급 기록 만료 | 새로 지급할 수 있습니다. 이전 지급 결과부터 확인하세요. |

**주요 오류** — 수신자 오류, `coin_gift_amount`, `coin_gift_request`, `coin_gift_conflict`, `coin_gift_balance`, `inbox_full`, `limited`입니다. 보유 한도를 넘는 선물은 전액 거절됩니다. 경기와 업적 보상은 남은 한도까지만 들어올 수 있습니다.

## 구현과 테스트

- [코디 검증](../../internal/account/avatar.go), [카탈로그와 공용 부위](../../web/cat-catalog.js), [저장 코디 테스트](../../internal/account/avatar_test.go)
- [구매](../../internal/account/shop.go), [잔액 갱신](../../internal/account/coins.go), [상점 API 테스트](../../internal/transport/shop_test.go)
- [특전 지급](../../internal/account/rewards.go), [보상 수령](../../internal/account/achievements.go), [알림 확인](../../internal/account/perk_notices.go), [수령 테스트](../../internal/transport/perks_test.go)
- [아이템 발송](../../internal/account/gifts.go), [코인 지급 기록](../../internal/account/coin_gifts.go), [아이템 선물 테스트](../../internal/transport/gifts_test.go), [코인 선물 테스트](../../internal/transport/coin_gifts_test.go)
