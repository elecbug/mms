# Multi Minesweeper API

[README](../../README.kr.md) · [전체 문서](../README.kr.md) · [English](README.md) · **한국어** · [개발](../development.kr.md) · [Cloud Run](../cloud-run.kr.md)

저장소의 브라우저 클라이언트와 Go 서버를 기준으로 작성했습니다. **`/api` 아래 HTTP 동작은 45개**이며 그 안에 이벤트 스트림 3개가 포함됩니다. 별도로 상태 확인 경로 2개와 `/ws` 게임 소켓이 있습니다. 연결 내내 같은 출처를 사용합니다. 예제는 로컬 임시 계정과 가상 식별자를 사용합니다.

[접근 권한](#접근-권한) · [HTTP 목록](#http-목록) · [게임 소켓](#게임-소켓) · [상태 확인](#상태-확인) · [오류와 제한](errors.kr.md)

[OpenAPI 3.1 명세](openapi.yaml)와 [WebSocket JSON 스키마](websocket.schema.json)를 내려받을 수 있습니다. [스키마 사용법](contracts.kr.md)에서 메시지 검증, 문서 검사와 결과 해석을 설명합니다.

[오프라인 문서의 API 보기](../manual.kr.md#api-호출-살펴보기)에서 동작 ID로 검색하고 필수 필드, 선택 가능한 요청 예제와 상태 코드별 응답을 살펴보세요.

## 시작하기

| 작업 | 먼저 읽을 내용 | 다음 단계 |
| --- | --- | --- |
| 로컬에서 게스트 사용 | [서버 실행](../../README.kr.md#바로-실행하기) | [curl 예제](http.kr.md#첫-요청), [콘솔에서 연습](websocket.kr.md#브라우저-검증) |
| 모든 경로 테스트 | [스키마 도구 설치](contracts.kr.md#검사-실행) | `make docs-protocol`로 [한 판을 진행하며 API 예제 검증](integration.kr.md) |
| 로그인이나 계정 복구 구현 | [쿠키와 세션 표시값](http.kr.md#쿠키) | [목적별 호출 순서](auth.kr.md#목적별-호출-순서), [Google 인증](auth.kr.md#google-인증) |
| 로비 구현 | [세션 응답](http.kr.md#get-apiauthsession) | [로비 알림 확인](notifications.kr.md), [일회성 팝업](inbox.kr.md#post-apiinboxclaim), [동접자 수](http.kr.md#post-apipresence) |
| 게임 입장과 복구 | [입장 방식](websocket.kr.md#join) | [대기방](websocket.kr.md#대기방), [상태 갱신](state.kr.md#갱신-적용), [재연결](websocket.kr.md#재연결) |
| 전적 및 꾸미기 표시 | [전적](profile.kr.md) | [아이템 키](inventory.kr.md#용도에-맞는-키-찾기), [수령](inventory.kr.md#post-apiperksclaim), [구매](inventory.kr.md#post-apishopbuy) |
| 공지 발송 | [전달 대상과 시점](inbox.kr.md#전달-대상과-시점) | [발송](inbox.kr.md#post-apiauthannouncement), [조회](inbox.kr.md#get-apiannouncements), [삭제](inbox.kr.md#post-apiannouncementsdelete) |
| 신고 처리 | [채팅 공개 범위](moderation.kr.md#방-채팅) | [검토](moderation.kr.md#post-apireportsreview), [당사자 안내](moderation.kr.md#당사자에게-전달되는-정보), [해제](moderation.kr.md#post-apirestrictionslift) |
| 실패한 요청 복구 | [HTTP 오류](errors.kr.md) 또는 [소켓 오류](websocket.kr.md#오류) | [재시도 판단](errors.kr.md#응답을-받지-못했을-때) |

### 첫 연결

1. `GET /api/auth/session`을 요청합니다. 현재 화면의 `X-MMS-Session` 응답 헤더를 저장하고 `user`와 사용 가능한 기능을 확인합니다. 방문자는 `user: null`일 수 있습니다.
2. 로컬에서 플레이하려면 필요에 따라 `POST /api/auth/guest`로 `{}`를 보냅니다. 회원은 [로그인 절차](auth.kr.md)를 따릅니다. 세션 쿠키는 브라우저에서 관리하고 세션 표시값이 바뀌면 교체합니다.
3. 변경 작업은 동일 출처 JSON [POST](http.kr.md#전송-규칙), 로비 알림은 [짧은 조회](notifications.kr.md), 실제 경기와 방 채팅은 [WebSocket](websocket.kr.md)을 사용합니다.
4. 세션이 바뀌면 이전 구독, 보류 중인 입력, 캐시한 개인 정보를 버립니다. 새 사용자로 동작하기 전에 세션을 다시 조회합니다.

## 접근 권한

| 목록의 표기 | 서버가 요구하는 조건 |
| --- | --- |
| 공개 | 기존 로그인이 없어도 됩니다. 출처, 가입 정책, 세션 일치 등 각 요청의 검사는 그대로 적용됩니다. |
| 용도별, 인증 요청, 인증 증명 | [Google 인증 용도](auth.kr.md#google-인증)에 따라 필요한 세션이 다릅니다. 검증에는 해당 인증 쿠키가 필요하며 Google 관련 최종 요청에는 이 쿠키와 일회용 증명이 필요합니다. |
| 세션 | 본인 상태를 확인하려는 제재 대상자를 포함해 유효한 게스트 또는 회원 세션이 필요합니다. |
| 공개 구독 | 일치하는 `X-MMS-Session`이 필요합니다. 쿠키가 없는 방문자는 `none`을 사용합니다. 유효한 영구 정지 세션은 구독할 수 없습니다. |
| 로비 | 게스트 또는 회원입니다. 일시 정지 중에도 허용된 로비 작업을 할 수 있습니다. |
| 회원 | 로비 이용 권한이 있는 정식 회원입니다. 동작에 따라 인증 정보나 새 증명을 추가 확인합니다. |
| 플레이어 | 게임을 할 수 있는 게스트 또는 회원입니다. 채팅 금지 중에는 플레이할 수 있습니다. 이용 정지 중에는 연습을 포함한 게임에 접근할 수 없습니다. |
| 방 참가자 | 해당 다인 대전 방에 연결된 플레이어입니다. 서버는 자리와 필요한 메시지 공개 범위를 확인합니다. |
| 관리자 | 로그인한 플레이어 중 대소문자를 구분하는 계정 ID가 `MMS_ADMIN_ID`와 일치하는 회원입니다. 서버는 각 관리자 작업의 권한을 확인합니다. |

일시 이용 정지 중에는 허용된 전적, 메시지함, 꾸미기 작업을 할 수 있습니다. 영구 정지 상태에서 로그인하면 앱은 당사자 안내 화면을 유지합니다. [제재 변경 확인](notifications.kr.md#post-apinotifications)으로 다시 조회할 시점을 확인합니다. 제재가 겹치는 경우와 개인 안내 보관 기준은 [신고와 제재](moderation.kr.md)를 참고하세요.

## HTTP 목록

Go의 공통 경로에서 처리하는 동작까지 개별 경로로 풀면 **GET 11개, POST 34개**입니다. 각 요청 링크에서 입력, 결과와 동작을 확인하세요. [HTTP 공통 규칙](http.kr.md)과 [오류 표](errors.kr.md)는 모든 그룹에 적용됩니다.

### 세션과 접속자 수

| 요청 | 접근 권한 | 용도 |
| --- | --- | --- |
| [`GET /api/auth/session`](http.kr.md#get-apiauthsession) | 공개 | 현재 사용자, 로그인 수단, 규칙, 판매 목록과 클라이언트 버전을 조회합니다. |
| [`POST /api/presence`](http.kr.md#post-apipresence) | 공개 | 브라우저 접속 상태를 갱신하고 대략적인 동접자 수를 받습니다. |

### 로그인과 계정 설정

| 요청 | 접근 권한 | 용도 |
| --- | --- | --- |
| [`POST /api/auth/guest`](auth.kr.md#post-apiauthguest) | 공개 | 게스트 신원을 발급하고 현재 브라우저 세션을 교체합니다. |
| [`POST /api/auth/login`](auth.kr.md#post-apiauthlogin) | 공개 | 기존 로그인 ID와 비밀번호로 로그인합니다. |
| [`POST /api/auth/google-nonce`](auth.kr.md#post-apiauthgoogle-nonce) | 용도별 | 용도에 맞는 Google 인증을 시작하고 nonce를 받습니다. |
| [`POST /api/auth/google-verify`](auth.kr.md#post-apiauthgoogle-verify) | 인증 요청 | Google 인증 정보를 검증해 일회용 증명을 받습니다. |
| [`POST /api/auth/google`](auth.kr.md#post-apiauthgoogle) | 인증 증명 | 이미 연결된 Google 계정으로 로그인합니다. |
| [`POST /api/auth/signup`](auth.kr.md#post-apiauthsignup) | 인증 증명 | Google 인증 후 회원가입합니다. 로그인 ID와 비밀번호는 선택 사항입니다. |
| [`POST /api/auth/setup`](auth.kr.md#post-apiauthsetup) | 회원 + 증명 | Google 전용 계정에 처음으로 로그인 ID와 비밀번호를 설정합니다. |
| [`POST /api/auth/link`](auth.kr.md#post-apiauthlink) | 회원 + 증명 | 기존 비밀번호를 확인한 뒤 Google 계정을 연결하거나 교체합니다. |
| [`POST /api/auth/password`](auth.kr.md#post-apiauthpassword) | 회원 | 현재 비밀번호를 바꾸고 세션을 해지합니다. |
| [`POST /api/auth/reset`](auth.kr.md#post-apiauthreset) | 인증 증명 | 연결된 Google 계정으로 비밀번호를 재설정합니다. |
| [`POST /api/auth/language`](auth.kr.md#post-apiauthlanguage) | 회원 | 여러 기기에서 사용할 언어를 저장합니다. |
| [`POST /api/auth/logout`](auth.kr.md#post-apiauthlogout) | 공개 | 현재 세션을 종료하고 쿠키를 지웁니다. |
| [`POST /api/auth/delete`](auth.kr.md#post-apiauthdelete) | 회원 | 비밀번호 또는 Google 재인증 후 회원 탈퇴합니다. |

### 전적, 코디와 보상

| 요청 | 접근 권한 | 용도 |
| --- | --- | --- |
| [`GET /api/profile`](profile.kr.md#get-apiprofile) | 회원 | 사람과 AI 대전 전적, 잔액, 보유 아이템 및 업적을 조회합니다. |
| [`POST /api/auth/avatar`](inventory.kr.md#post-apiauthavatar) | 로비 | 착용 중인 코디와 회원의 선택적 코디 슬롯을 저장합니다. |
| [`POST /api/shop/buy`](inventory.kr.md#post-apishopbuy) | 회원 | 확인한 가격으로 상품을 구매합니다. |
| [`POST /api/perks/ack`](inventory.kr.md#post-apiperksack) | 회원 | 지정한 로비 업적 알림을 확인 처리합니다. |
| [`POST /api/perks/claim`](inventory.kr.md#post-apiperksclaim) | 회원 | 달성한 업적의 아이템과 코인 보상을 받습니다. |

### 메시지함과 구독

| 요청 | 접근 권한 | 용도 |
| --- | --- | --- |
| [`POST /api/notifications`](notifications.kr.md#post-apinotifications) | 공개 | 세션에 따라 공개 공지, 메시지함 집계 또는 접근 변경만 짧게 확인합니다. |
| [`GET /api/inbox`](inbox.kr.md#get-apiinbox) | 회원 | 개인 메시지와 안 읽은 상태를 확인합니다. |
| [`POST /api/inbox/read`](inbox.kr.md#post-apiinboxread) | 회원 | 지정한 개인 메시지 번호까지 읽음 처리합니다. |
| [`POST /api/inbox/claim`](inbox.kr.md#post-apiinboxclaim) | 회원 | 이 기기에서 표시할 다음 팝업을 예약합니다. |
| [`POST /api/inbox/ack`](inbox.kr.md#post-apiinboxack) | 회원 | 예약한 팝업을 표시했다고 확인합니다. |
| [`GET /api/announcements/latest`](inbox.kr.md#get-apiannouncementslatest) | 회원 | 해당 회원에게 표시할 최신 공지를 조회합니다. |
| [`GET /api/inbox/events`](streams.kr.md#get-apiinboxevents) | 회원 | 메시지함 집계와 접근 변경을 구독합니다. 연결 중에 실시간 공지를 받을 수 있습니다. |
| [`GET /api/announcements/events`](streams.kr.md#get-apiannouncementsevents) | 공개 구독 | 공개 범위의 공지와 삭제 이벤트를 받습니다. |
| [`GET /api/restrictions/events`](streams.kr.md#get-apirestrictionsevents) | 세션 | 본인 세션의 제재 변경을 확인하거나 구독합니다. |

### 개인 채팅 관리

| 요청 | 접근 권한 | 용도 |
| --- | --- | --- |
| [`GET /api/chat/blocks`](moderation.kr.md#get-apichatblocks) | 플레이어 | 본인 차단 목록을 조회합니다. |
| [`POST /api/chat/block`](moderation.kr.md#post-apichatblock) | 방 참가자 | 현재 보이는 메시지를 보낸 사람을 차단합니다. |
| [`POST /api/chat/unblock`](moderation.kr.md#post-apichatunblock) | 방 참가자 | 개인 차단 ID로 차단을 해제합니다. |
| [`POST /api/chat/report`](moderation.kr.md#post-apichatreport) | 방 참가자 | 보이는 메시지를 신고하고 선택에 따라 작성자를 차단합니다. |

### 관리자 발송

| 요청 | 접근 권한 | 용도 |
| --- | --- | --- |
| [`POST /api/auth/recipient`](inventory.kr.md#post-apiauthrecipient) | 관리자 | 발송 전 회원 이름이나 계정 ID를 확인합니다. |
| [`POST /api/auth/gift`](inventory.kr.md#post-apiauthgift) | 관리자 | 꾸미기 아이템과 메시지함 알림을 전달합니다. |
| [`POST /api/auth/gift-coins`](inventory.kr.md#post-apiauthgift-coins) | 관리자 | 재시도를 위한 요청 ID로 코인을 지급합니다. |
| [`POST /api/auth/message`](inbox.kr.md#post-apiauthmessage) | 관리자 | 한 사람에게 개인 메시지를 보냅니다. |
| [`POST /api/auth/announcement`](inbox.kr.md#post-apiauthannouncement) | 관리자 | 기본 공지, 실시간 공지 또는 기한이 있는 실시간 공지를 발송합니다. |
| [`GET /api/announcements`](inbox.kr.md#get-apiannouncements) | 관리자 | 보관 중인 공지와 삭제용 키를 조회합니다. |
| [`POST /api/announcements/delete`](inbox.kr.md#post-apiannouncementsdelete) | 관리자 | 공지 키로 모든 수신자에 대한 공지를 철회합니다. |

### 관리자 신고 처리와 제재

| 요청 | 접근 권한 | 용도 |
| --- | --- | --- |
| [`GET /api/reports`](moderation.kr.md#get-apireports) | 관리자 | 대기 및 처리된 신고와 허용된 증거를 조회합니다. |
| [`POST /api/reports/review`](moderation.kr.md#post-apireportsreview) | 관리자 | 신고를 종결하거나 채팅 금지와 이용 정지를 적용합니다. |
| [`POST /api/reports/delete`](moderation.kr.md#post-apireportsdelete) | 관리자 | 신고와 일치하는 방 원문을 제거합니다. 기존 제재는 유지됩니다. |
| [`GET /api/restrictions`](moderation.kr.md#get-apirestrictions) | 관리자 | 신고 보관과 별개로 유효한 제재를 조회합니다. |
| [`POST /api/restrictions/lift`](moderation.kr.md#post-apirestrictionslift) | 관리자 | 확인한 채팅 금지나 이용 정지 또는 두 조치 모두를 해제합니다. |

## 게임 소켓

[GET /ws](websocket.kr.md#get-ws)로 시작합니다. [join](websocket.kr.md#join)을 한 번 보낸 뒤 현재 상태에서 허용되는 동작을 전송합니다.

| 방향 | 메시지 |
| --- | --- |
| 클라이언트 입장 | [`join`](websocket.kr.md#join)의 `quick`, `any`, `create`, `join`, `resume`, `practice` |
| 대기와 결과 | [`ready`](websocket.kr.md#ready), [`settings`](websocket.kr.md#settings), [`startAI`](websocket.kr.md#startai), [`any`](websocket.kr.md#any), [`returnWaiting`](websocket.kr.md#returnwaiting) |
| 게임판 | [`reveal`](websocket.kr.md#reveal), [`chord`](websocket.kr.md#chord), [`mark`](websocket.kr.md#mark), [`resign`](websocket.kr.md#resign) |
| 그 외 클라이언트 동작 | [`chat`](websocket.kr.md#chat), [`leave`](websocket.kr.md#leave), [`ping`](websocket.kr.md#ping) |
| 서버 | [`welcome`](websocket.kr.md#welcome), [`state`](state.kr.md), [`error`](websocket.kr.md#오류), [`left`](websocket.kr.md#leave), [`pong`](websocket.kr.md#ping) |

## 상태 확인

| 요청 | 접근 권한 | 의미 |
| --- | --- | --- |
| [`GET /livez`](http.kr.md#get-livez) | 공개 | 프로세스가 HTTP 요청에 응답할 수 있습니다. |
| [`GET /healthz`](http.kr.md#get-healthz) | 공개 | 프로세스가 설정한 저장소에도 접근할 수 있습니다. |

## 명세 유지 관리

[경로 등록](../../internal/transport/http.go), [구독 처리](../../internal/transport/inbox.go), [소켓 전송](../../internal/transport/ws.go), [사용자별 상태 생성](../../internal/game/snapshot.go)에서 실제 응답을 결정합니다. `/api/auth/{method}`와 같은 공통 경로 아래에 새 동작이 들어갈 수 있습니다. 라우터와 동작 분기 모두를 확인합니다. 영문 문서와 해당 `.kr.md` 문서, 관련 요청 또는 응답 테스트를 함께 갱신합니다. 예제에는 실제 쿠키, 계정, Google 인증 정보, 주소, 신고 증거를 넣지 않습니다.
