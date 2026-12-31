# 브라우저 설정과 번역

[아키텍처](README.kr.md) · [English](preferences.md) · **한국어** · [계정 수명](accounts.kr.md) · [언어 API](../api/auth.kr.md#post-apiauthlanguage) · [조작](controls.kr.md) · [알림](notifications.kr.md)

회원이 고른 언어는 계정을 따라갑니다. 방문자가 고른 언어는 로컬에 남습니다. 소리, 밀기와 직전에 선택한 매칭 설정은 다른 계정으로 로그인해도 같은 브라우저에 남습니다. 서로 다른 기기에서 같은 상황을 재현할 때 이 차이를 고려하세요.

[저장 키](#저장-키) · [언어 선택](#언어-선택) · [기기 두 대](#기기-두-대) · [문구 추가](#문구-추가) · [사전 검사](#사전-검사) · [브라우저 테스트](#브라우저-테스트)

## 저장 키

[setting](../../web/ui.js)은 키에 `mms:`를 붙이고 두 번째 인수가 undefined면 읽고 null이면 삭제하며 나머지 값은 저장합니다. 언어 헬퍼도 같은 접두사를 직접 사용합니다. 브라우저 설정은 포트를 포함하는 출처별로 저장합니다. 탭의 세션 저장소와 출처의 로컬 저장소는 별개입니다. 인증과 접속자 정보는 [HTTP 쿠키](../api/http.kr.md#쿠키)에서 각각의 수명을 참고하세요.

| 저장 위치 | 키 또는 필드 | 내용과 용도 |
| --- | --- | --- |
| 계정 | `language` | `auto`, `en` 또는 `ko`입니다. 기존 데이터에 없으면 `auto`입니다. 세션 조회 때 읽습니다. |
| 로컬 | `mms:language` | 게스트 또는 로그인 전의 선택입니다. 회원이 언어를 바꿔도 이 값은 유지합니다. |
| 로컬 | `mms:avatar`와 `mms:wardrobe` | 게스트 코디와 순서가 정해진 보관 칸 네 개의 JSON입니다. 빈 위치는 null입니다. [편집기](../../web/closet.js)는 아이템 형식을 맞추고 게스트가 사용할 수 없는 선택을 지웁니다. |
| 로컬 | `mms:swipe` | 문자열입니다. `"true"`일 때만 [밀기](controls.kr.md#밀기)를 켜고 시작합니다. |
| 로컬 | `mms:muted`와 `mms:audio` | 전체 음소거와 사운드 설정 JSON입니다. [sound.js](../../web/sound.js)는 다른 탭에서 이 키들이 바뀌는 것도 감지합니다. |
| 로컬 | `mms:quick:rules`, `mms:create:rules`, `mms:practice:rules` | 각 진입 경로에서 마지막으로 제출한 모드입니다. `hardcore`를 인식하고 그 외에는 `normal`입니다. |
| 로컬 | `mms:quick:level`, `mms:create:level`, `mms:practice:level` | 각 경로에서 마지막으로 제출한 크기입니다. 없거나 알 수 없는 값이면 연습은 `easy`, 대전은 `normal`입니다. |
| 로컬 | `mms:quick:players`, `mms:create:players` | 마지막으로 제출한 정원 2, 3, 4입니다. 없거나 유효하지 않으면 2입니다. 연습에서는 정원 필드가 꺼집니다. |
| 로컬 | `mms:guest-live-shown` | 마지막으로 표시한 기한 있는 게스트 공지의 번호입니다. [inbox.js](../../web/inbox.js)는 본문을 저장하지 않고 번호만 기억합니다. |
| 탭 세션 | `mms:room` | 소켓의 welcome에서 확정된 방 ID입니다. [app.js](../../web/app.js)가 새로고침 후 복귀를 시도할 수 있습니다. 번호만으로 좌석을 얻을 수는 없습니다. |
| 탭 세션 | `mms:practiceVersion` | [연습 연결을 끊을 때](../api/websocket.kr.md#연습-화면을-숨겼을-때) 저장하고 welcome 또는 로비 복귀 시 지웁니다. 다른 탭이 먼저 이어 하면 이 버전은 무효가 됩니다. |
| 탭 세션 | `mms:resultSeq` | 혼자 보는 결과 화면을 [숨기거나](../api/websocket.kr.md#혼자-보는-결과-화면을-숨겼을-때) [입력 없이 열어 둬서](../api/websocket.kr.md#입력-없이-열어-둔-결과-화면) 소켓을 닫을 때 저장한 마지막 순번입니다. 다음 welcome을 받거나 로비로 돌아가면 지웁니다. |

대전 설정 폼은 입장에 성공하기 전인 제출 시점에 값을 저장합니다. 실제로 방에 들어가지 못했어도 다시 폼을 열면 방금 선택한 값이 보일 수 있습니다. 열린 방 바로 입장으로 찾은 방의 설정은 세 경로의 선택을 덮어쓰지 않습니다.

헬퍼들은 브라우저 저장소 오류를 처리합니다. 쿠키를 사용할 수 있고 JavaScript 저장소만 막힌 상태에서 게스트 연습을 시작하고 현재 페이지의 설정을 바꿀 수 있습니다. 새로고침하면 선택과 저장한 방을 잃을 수 있습니다. 쿠키 접근과 웹 저장소 접근은 별개입니다. 현재 사용자와 세션 표시값은 [세션 프로토콜](../api/http.kr.md#세션-표시값)로 얻습니다.

## 언어 선택

1. [i18n.js](../../web/i18n.js)는 로컬에 저장한 언어 또는 `auto`로 시작합니다. 저장된 값이 `ko`와 `en` 이외의 값이면 자동 선택으로 표시합니다.
2. 자동 모드는 `navigator.languages`를 순서대로 확인한 후 `navigator.language`를 확인합니다. 언어 태그를 소문자로 바꾸고 하이픈이나 밑줄 앞의 주 언어를 사용합니다. 지원하는 언어가 처음 나오면 선택합니다. 마지막 기본값은 영어입니다.
3. [account.js](../../web/account.js)가 세션을 조회합니다. 회원이면 해당 페이지의 초기 선택을 회원의 저장값으로 바꿉니다. 방문자와 게스트 세션은 로컬 게스트 선택을 사용합니다. 선택한 **설정**은 `auto`이고 실제 **언어**는 `ko`일 수 있습니다.
4. 언어 대화 상자에서 자동 감지한 언어를 보여 주고 명시적인 설정을 저장합니다. 회원은 [`POST /api/auth/language`](../api/auth.kr.md#post-apiauthlanguage)를 호출하고 성공한 뒤 적용합니다. 게스트는 로컬에 저장합니다. 다른 기기에서 같은 회원으로 로그인한 경우 다음 세션 갱신 때 새 설정을 받습니다.
5. 브라우저의 `languagechange` 이벤트로 현재 설정을 다시 해석합니다. 로컬 게스트 설정은 시작 시 읽어 해당 탭에 유지합니다. 계정 세션 채널로 게스트의 언어 변경을 전파하지 않습니다.

| 순서대로 나열한 브라우저 언어 | 설정 | 표시 언어 |
| --- | --- | --- |
| `fr-CA`, `ko_KR`, `en-US` | `auto` | 한국어 |
| `en-GB`, `ko-KR` | `auto` | 영어 |
| `ja-JP`, `fr-CA`이고 `navigator.language = "ja-JP"` | `auto` | 영어 |
| 목록이 비어 있고 `navigator.language = "KO-kr"` | `auto` | 한국어 |
| `ko-KR` | `en` | 영어 |

브라우저는 게스트 이름을 자동 생성해 달라고 요청할 때 **해석된 언어**를 보냅니다. 이 값이 이름 접두사를 결정합니다. [가입](../api/auth.kr.md#post-apiauthsignup)할 때는 **설정**을 보냅니다. 따라서 자동 감지를 선택한 신규 회원은 두 기기에서 서로 다른 언어로 화면을 볼 수 있습니다.

## 기기 두 대

브라우저 언어가 일본어인 휴대폰과 영어인 노트북을 가정합니다. 두 기기 모두 저장한 선택이 없습니다.

| 단계 | 휴대폰 | 노트북 | 계정 값 |
| --- | --- | --- | --- |
| 휴대폰에서 방문해 한국어를 선택 | 한국어, 로컬 `ko` | 기본 영어 | 계정 없음 |
| 휴대폰에서 Google로 가입 완료 | 한국어 | 로그인 전 | `ko` |
| 노트북에서 같은 계정으로 로그인 | 한국어 | 한국어 | `ko` |
| 노트북에서 영어 선택 | 다음 세션 갱신까지 한국어 | 영어 | `en` |
| 휴대폰 새로고침 | 영어, 로컬 `ko`는 유지 | 영어 | `en` |
| 휴대폰 로그아웃 | 한국어 | 그대로 로그인 상태, 영어 | `en` |

이 순서에서는 게스트 언어를 명시적으로 저장했습니다. 회원이 자동을 선택하면 계정에 `auto`를 저장하고 각 기기가 자신의 선호 언어 목록을 사용합니다. 회원 세션을 다 불러오기 전에 잠시 게스트 언어가 보일 수 있습니다.

## 문구 추가

클라이언트는 한국어 원문과 [영어 사전](../../web/en.js)을 사용합니다. 사전에 없는 키는 원문 그대로 보입니다. 구두점이나 띄어쓰기를 바꿔도 번역에 영향을 줄 수 있습니다.

- 원래 템플릿의 고정 문구는 모듈 초기화 때 사용자 데이터가 들어오기 전에 한 번 수집합니다. 한글 음절이 있는 텍스트 노드와 `title`, `aria-label`, `alt`, `placeholder`, 페이지 설명 등의 속성이 대상입니다. 원래 언어로 돌아갈 수 있도록 원문을 유지합니다.
- 동적 문구는 그릴 때 `t(source, values)`를 호출합니다. `{count}`와 같이 이름을 붙인 자리표시자의 순서는 바꿀 수 있습니다. 두 언어의 이름을 같게 하고 모든 값을 공급하세요. 포매터는 단수와 복수를 자동으로 판단하지 않습니다. [coinLabel](../../web/i18n.js)은 코인 한 개를 명시적으로 구분합니다.
- 이름, 직접 입력한 메시지와 폼 값은 데이터로 유지합니다. 번역한 문장 안에 표시 이름을 끼워 넣는 방식이 한 예입니다. 이름이 `채팅`인 플레이어는 영어 화면에서도 이 이름을 유지해야 합니다. 시작 후 추가된 임의의 DOM 텍스트를 일괄 번역하지 마세요.
- 동적 화면을 담당하는 코드는 `mms-language`를 구독할 수 있습니다. 먼저 `document.documentElement.lang`과 언어 표시를 갱신합니다. [game.js](../../web/game.js)는 이벤트 유형, 플레이어 ID, 칸 수와 점수로 대전 문구를 다시 만듭니다. 번역된 문장을 해석해 게임 상태를 복원하지 않습니다.
- 숨겨진 특전 설명은 보유자에게 공개된 [프로필](../api/profile.kr.md)에서 받습니다. [perk-conditions.js](../../web/perk-conditions.js)는 설명이 있으면 현재 언어로 고르고 그 외에는 `???`를 유지합니다. 공개 사전과 가이드에는 숨긴 조건을 싣지 마세요.
- 동작, 레이블이나 예제가 바뀌면 영문과 한국어 문서를 함께 갱신합니다. 좁은 대화 상자에서 한국어와 긴 영어 동사를 모두 확인합니다.

## 사전 검사

아래 로컬 검사에는 Python 3.9 이상이 필요합니다. 현재 사전처럼 한 줄에 큰따옴표로 감싼 키와 값 한 쌍을 기대합니다. 중복 원문 키, 자리표시자 이름과 원래 템플릿의 서로 다른 한글 문구를 확인합니다. 사용자 콘텐츠를 실행하거나 번역하지 않습니다.

```bash
python3 - <<'PY'
import json
import re
from html.parser import HTMLParser
from pathlib import Path

web = Path("web")
dictionary = {}
tokens = re.compile(r"\{([a-zA-Z0-9_]+)\}")
for line in (web / "en.js").read_text(encoding="utf-8").splitlines():
    if not line.lstrip().startswith('"'):
        continue
    pair = json.loads("{" + line.strip().removesuffix(",") + "}")
    (source, translation), = pair.items()
    if source in dictionary:
        raise SystemExit(f"Duplicate source: {source}")
    if set(tokens.findall(source)) != set(tokens.findall(translation)):
        raise SystemExit(f"Different placeholders: {source}")
    dictionary[source] = translation

class Template(HTMLParser):
    def __init__(self):
        super().__init__()
        self.keys = set()

    def handle_data(self, value):
        if re.search("[가-힣]", value):
            self.keys.add(value.strip())

    def handle_starttag(self, tag, attrs):
        names = {"title", "aria-label", "alt", "placeholder"}
        if tag == "meta" and dict(attrs).get("name") == "description":
            names.add("content")
        for name, value in attrs:
            if name in names and value:
                self.handle_data(value)

page = Template()
page.feed((web / "index.html").read_text(encoding="utf-8"))
page.close()
missing = page.keys - dictionary.keys()
if missing:
    raise SystemExit(f"Missing template labels: {sorted(missing)}")
print(len(dictionary), "translations,", len(page.keys), "unique Korean template labels")
PY
```

이 검사는 모든 동적 표현을 찾거나 번역의 뜻을 판정할 수는 없습니다. 사전 형식을 바꾸면 읽는 부분을 먼저 수정하세요.

## 브라우저 테스트

[브라우저 검사 환경](../development.kr.md#개발과-검증)에서 기기별로 다른 브라우저 컨텍스트를 사용합니다. [browser.cjs](../../tests/browser.cjs)는 영어 휴대폰, 언어 대화 상자, 게스트 언어 지정, 새로고침, 계정 동기화, 상점 문구, 게임과 연결 해제를 다룹니다. Google 상호작용은 로컬에서 모의합니다.

언어 처리를 바꾸면 위 표, 자동 감지의 기본값과 UI 문구와 같은 이름을 가진 사용자를 시험합니다. 320px 세로 화면과 가로 화면을 사용하세요. 숨겨진 대화 상자를 다시 열고 현재 보이는 대전 기록, 버튼의 접근성 이름과 검증 오류도 봅니다. 세션 조회에서 저장한 회원 언어를 확인하고 로그아웃 후 로컬의 게스트 언어도 다시 확인합니다.
