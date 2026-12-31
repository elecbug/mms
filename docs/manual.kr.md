# 오프라인에서 문서 읽고 검색하기

[전체 문서](README.kr.md) · [English](manual.md) · **한국어** · [개발](development.kr.md) · [문서 검사](api/contracts.kr.md#검사-실행)

문서 모음을 받았다면 **압축을 모두 푼 뒤** `index.kr.html` 또는 `index.html`을 여세요. 두 시작 파일과 같은 위치에 `assets`와 `docs` 폴더를 함께 두세요. 브라우저만 있으면 서버, 계정, 데이터베이스, 인터넷 연결 없이 읽을 수 있습니다. Git 작업 사본에서는 먼저 [문서 모음을 만드세요](#문서-모음-만들기).

## 문서와 절 찾기

| 할 일 | 방법 |
| --- | --- |
| API 한 개 찾기 | **문서 검색**을 누르거나 `/`, `Ctrl K`, `⌘ K` 중 하나를 입력합니다. `/api/auth/session`을 입력하고 Enter를 누르면 첫 결과가 열립니다. |
| 오류 원인 찾기 | `ACCESS_TOKEN_TYPE_UNSUPPORTED`처럼 오류 코드만 붙여 넣으세요. 방향키로 결과를 고르고 Enter를 누릅니다. 닫으려면 Esc를 누르세요. |
| 검색 범위 줄이기 | `roster settingsVersion`을 검색해 보세요. 모든 단어가 문서 제목이나 **같은 절의** 제목 또는 내용에 있어야 합니다. 대소문자를 구분하지 않습니다. 안 나오면 단어 일부만 입력해 보세요. |
| 번역 보기 | 상단의 **English** 또는 **한국어**로 같은 절의 번역을 엽니다. 검색은 현재 읽는 언어를 따릅니다. |
| 긴 글에서 이동하기 | **전체 문서**에서 다른 글을, **이 페이지**에서 현재 글의 목차를 볼 수 있습니다. 작은 화면에서는 두 목록이 처음에 접혀 있습니다. 넓은 표와 코드는 초점을 주고 좌우 방향키로 이동하거나 옆으로 밀어 보세요. |
| 원본 확인하기 | 각 글 아래에 Markdown 원본 링크가 있습니다. 브라우저가 [HTTP](api/openapi.yaml) 및 [게임](api/websocket.schema.json) 스키마를 내려받으면 텍스트 편집기로 여세요. |

검색 대상에는 제목, 본문, 표 내용과 예제 코드가 포함됩니다. 그림을 그리는 코드와 이미지 안의 글씨는 검색에서 제외됩니다. 검색어는 메모리에서 처리합니다. 외부 자료, 게임 또는 프로젝트 소스 링크를 직접 열면 네트워크를 사용할 수 있습니다. HTML에 있는 소스 링크는 GitHub의 `master` 브랜치를 열기 때문에 모음을 만든 뒤 코드가 바뀌었을 수 있습니다. 특정 버전은 해당 커밋의 로컬 작업 사본에서 확인하세요.

문서 모음에서 [점수 계산기](tools/score.html?lang=ko)와 [고양이 레이어 비교](tools/layers.html?lang=ko)를 사용해 보세요. 레이어 비교에는 모음을 만드는 시점의 렌더러와 아이템 정의가 들어갑니다. 저장소에서 직접 레이어 페이지를 사용하려면 [로컬 미리 보기](architecture/avatars.kr.md#레이어-비교)를 실행하세요.

## API 호출 살펴보기

문서를 만들 때 PyYAML이 설치돼 있으면 오프라인 모음에서 명세를 읽기 전용으로 펼쳐볼 수 있습니다. HTTP 제목 아래의 **필드와 예제** 또는 게임 메시지 아래의 **메시지 필드**를 선택하세요. 브라우저는 로컬 파일을 사용하며 로그인이나 서비스 요청이 필요 없습니다. 스키마 원문의 설명은 영어로 유지하고 제목과 조작 항목, 사용 설명은 페이지 언어에 맞게 표시합니다.

| 확인할 내용 | 살펴볼 곳 |
| --- | --- |
| `createMember SignupInput` 검색 | [회원가입](api/auth.kr.md#post-apiauthsignup)을 여세요. 필수 목록에 `proof`가 있습니다. **스키마**를 펼쳐 `name`과 `password`가 함께 있어야 하는 조건을 확인하세요. **정의 선택**에서 `Language`를 고르면 허용하는 값을 볼 수 있습니다. |
| `getProfile view=perks quickStreak` 검색 | [프로필](api/profile.kr.md#get-apiprofile)을 열어 선택 쿼리 매개변수를 확인하세요. **정의 선택**에서 `PerkSummary`를 선택하면 로비용 요약 응답 구조가 보입니다. |
| [계정 삭제](api/auth.kr.md#post-apiauthdelete) 방법 비교 | `password`와 `google` 예제를 각각 여세요. `oneOf` 분기마다 허용되는 본문이 다릅니다. |
| [공지](api/inbox.kr.md#post-apiauthannouncement) 요청이 거절된 이유 확인 | `standard`, `live`, `timed` 요청을 비교합니다. 스키마에서 `deliveryUntil`에 걸린 조건을 확인한 뒤 받은 응답의 상태 코드와 미디어 유형을 선택하세요. |
| [메시지함 구독](api/streams.kr.md#get-apiinboxevents) 확인 | 200 응답 두 가지를 비교하세요. NDJSON은 빈 줄을 제외한 각 줄에 스키마가 적용됩니다. JSON 응답에는 객체 하나가 있습니다. |
| [게임 입장](api/websocket.kr.md#join) 추적 | 입장 방식 여섯 개 중 하나를 고르세요. 방 정보는 [state](api/websocket.kr.md#state) → `Snapshot`에서 확인합니다. [ping](api/websocket.kr.md#ping)에는 클라이언트 요청과 서버 응답이 함께 있습니다. |

**최상위 필수 필드**는 선택한 정의에 직접 선언된 `required` 목록입니다. **나머지 선언 필드**도 특정 분기나 게임 단계에서는 필수일 수 있습니다. 전체 조건과 해당 절의 설명도 읽어 주세요. 같은 상태 코드에 여러 본문 형식이 있을 수 있습니다. 공통 오류 스키마에는 여러 동작이 공유하는 코드가 있습니다. 해당 사례는 [오류 처리](api/errors.kr.md)에서 찾고 실제 요청은 [로컬 프로토콜 실습](api/integration.kr.md)으로 확인하세요.

## 문서 모음 만들기

신뢰할 수 있는 작업 사본과 Python 3.10 이상을 사용하세요. 이미 [문서 검사 패키지](../tests/docs-requirements.txt)를 설치했다면 `make docs-manual`만 실행합니다. 아래 방법은 Markdown 파서와 API 명세를 표시할 PyYAML을 임시 폴더에 설치합니다. PyYAML을 빼면 기본 문서와 원본 명세만 제공하고 필드 보기를 생략합니다. 저장소 루트에서 같은 셸로 실행하세요.

```bash
reader_tools="$(mktemp -d)"
python3 -m pip install --target "$reader_tools" 'markdown-it-py>=3,<5' 'PyYAML>=6,<7'
export PYTHONPATH="$reader_tools"
make docs-manual
```

[생성 도구](tools/manual.py)가 새 임시 폴더를 만들고 `file:` 주소 두 개를 출력합니다. 보관용 경로를 직접 고를 때는 상위 폴더가 있는 **새 경로**를 지정하세요. 빈 폴더라도 이미 있으면 중단합니다. 도중에 실패하면 일부 파일만 남을 수 있으니 다시 시도할 때 새 경로를 사용하세요.

```bash
bundle="$(mktemp -d)"
python3 -B docs/tools/manual.py --output "$bundle/manual"
python3 -m zipfile -c "$bundle/manual.zip" "$bundle/manual"
python3 -m zipfile -t "$bundle/manual.zip"
printf '%s\n' "$bundle/manual.zip"
```

보관할 압축 파일은 임시 폴더 밖으로 옮기세요. 모음에는 루트와 `docs/`의 한영 Markdown 파일, 화면 사진, 스키마 두 개, 실습 두 개와 [라이선스](../LICENSE)가 들어갑니다. 원본 Markdown 덕분에 `externalDocs`의 상대 경로도 유지됩니다. 작업 중인 내용을 그대로 읽으므로 다른 사람에게 보낼 때는 로컬 수정분과 아직 Git에 추가하지 않은 문서나 화면 사진도 확인하세요.

## 그림 포함과 브라우저 검사

기본 설정에서는 Mermaid 그림을 읽을 수 있는 원본 코드로 보여 줍니다. 모음을 만들 때 SVG로 변환하려면 선택 사항인 브라우저 도구를 설치하세요. 아래 명령은 Node.js 24와 [프로젝트 테스트](development.kr.md#개발과-검증)에서 쓰는 Chromium 환경을 이용합니다. 위에서 설정한 Python 환경을 유지하세요. 설치 단계에서 패키지를 내려받습니다.

```bash
reader_node="$(mktemp -d)"
npm install --prefix "$reader_node" --no-save playwright@1.64.1 mermaid@11.17.2 axe-core@4.14.1
"$reader_node/node_modules/.bin/playwright" install chromium
export NODE_PATH="$reader_node/node_modules"
MMS_DIAGRAMS=1 make docs-manual
MMS_DIAGRAMS=1 MMS_A11Y=1 make docs-manual-test
```

폴더를 지정할 때는 Python 명령에 `--diagrams`를 붙입니다. [그림 생성 도구](tools/diagrams.cjs)는 네트워크가 차단된 Chromium 페이지 안에서 로컬 Mermaid를 실행합니다. 그림을 누르면 SVG를 크게 열 수 있습니다. **그림 원본 코드**를 펼치면 텍스트를 볼 수 있습니다. 모음을 다 만들면 읽는 쪽은 Mermaid를 설치할 필요가 없습니다.

[브라우저 검사](../tests/manual.cjs)는 별도로 임시 모음을 만들어 내부 페이지와 절 링크를 따라가고, 이미지를 열고, 모바일 화면 넘침을 확인합니다. 키보드 검색, 언어 전환과 실습 두 개도 확인합니다. 명세 보기가 포함되면 요청, 응답과 메시지 선택을 모두 실행하고 표시된 예제와 정의를 대조합니다. 외부 HTTP 요청, 스크립트 오류 또는 브라우저 콘솔 오류가 발생하면 실패합니다. `MMS_A11Y=1`로 일부 화면의 axe-core 검사를 추가할 수 있습니다. 그림 원본 코드 버전을 검사하려면 `MMS_DIAGRAMS=1`을 빼세요. [스키마와 번역 검사](api/contracts.kr.md#검사-실행)는 별도로 실행합니다.

## 문제 해결

| 증상 | 확인할 내용 |
| --- | --- |
| 스타일, 검색 또는 사진이 보이지 않음 | 압축을 모두 풀고 상대 경로를 유지한 채 브라우저에서 시작 파일을 여세요. 일부 파일 미리 보기는 선택한 문서만 엽니다. JavaScript를 끄면 탐색 링크와 브라우저의 찾기 기능을 사용하세요. |
| 있는 단어를 검색해도 결과가 없음 | 현재 언어를 확인하고 문장부호나 다른 절에만 있는 단어를 빼세요. 가이드를 수정했으면 모음을 새로 만드세요. |
| 소스 링크를 누르면 다른 버전이 열림 | 같은 Git 커밋의 원본 Markdown과 코드를 대조하세요. 문서 모음에는 전체 앱 소스가 들어 있지 않습니다. |
| 그림 생성 실패 | `NODE_PATH`와 로컬 Chromium 설치를 확인합니다. 그림 없이 한 번 빌드하여 Markdown, 경로 및 번역 관련 오류와 그림 오류를 구분하세요. |
| 번역이나 이미지 누락 | `make docs-check`를 실행합니다. 상대 언어 파일명, 제목 순서와 대상 경로를 확인하고 두 언어가 모두 통과한 뒤 다시 만드세요. |
