# 어떤 클라이언트가 실행 중인가요?

[아키텍처](README.kr.md) · [English](assets.md) · **한국어** · [개발](../development.kr.md) · [HTTP 헤더](../api/http.kr.md) · [배포](../cloud-run.kr.md#업데이트와-운영)

새 게임 서버가 시작되어도 플레이어의 탭은 이전 상태로 열려 있을 수 있습니다. 브라우저가 불러온 코드, 응답한 서버가 알리는 웹 자산 묶음, 현재 작업 사본에서 만들 웹 자산 묶음의 세 버전을 구분해서 확인하세요.

[첫 점검](#첫-점검) · [묶음 생성](#묶음-생성) · [HTTP 캐시](#http-캐시) · [열린 탭](#열린-탭) · [로컬 대조](#로컬-대조) · [릴리스 검사](#릴리스-검사)

## 첫 점검

밀기 원반이 예전 모습이거나 새 UI가 보이지 않으면 경기를 마치고 로비에서 갱신 버튼이 나타날 때 누르세요. 버튼이 나타나지 않으면 탭을 앞으로 가져와 로비에서 새로고침합니다. 사이트 데이터를 전부 지우면 로컬 설정, 게스트 코디와 세션 쿠키까지 사라집니다. 구버전 원인을 확인할 때는 이 데이터를 유지하세요.

개발자는 테스트 프로필의 네트워크 패널에서 아래 값만 비교합니다. 전체 세션 응답이나 요청 헤더를 복사할 필요가 없습니다.

| 위치 | 확인할 값 | 의미 |
| --- | --- | --- |
| 열린 문서 | `/app.js`로 끝나는 스크립트 URL | 이 탭이 사용 중인 디렉터리입니다. 버전 없는 이전 URL이면 버전 관리 도입 전에 연 탭일 수 있습니다. |
| 최근 성공한 `GET /api/auth/session` 또는 `POST /api/presence` | 응답 헤더 `X-MMS-Client-Version` | **해당 요청**을 처리한 프로세스에 포함된 웹 묶음입니다. |
| 필요한 CSS, 글꼴 또는 모듈 | 요청 경로, 응답 상태와 `Cache-Control` | 예상 디렉터리의 파일을 사용했는지, 응답한 서버가 그 버전을 인식했는지 확인합니다. |
| 소스 트리 | [로컬 대조](#로컬-대조) | 현재 수정한 내용까지 포함해 이 작업 사본의 웹 파일에서 기대하는 버전입니다. |

아래 읽기 전용 콘솔 예제는 시작 스크립트의 경로와 두 버전 값만 출력합니다. 같은 출처의 일반 세션 조회를 한 번 실행합니다. 로컬 테스트 탭에서 사용하세요.

```js
(async () => {
  const entry = document.querySelector('script[src$="/app.js"]');
  if (!entry) throw new Error("No game entry script");
  const path = new URL(entry.src).pathname;
  const response = await fetch("/api/auth/session", {cache: "no-store"});
  if (!response.ok) throw new Error("Session status " + response.status);
  const server = response.headers.get("X-MMS-Client-Version");
  const tab = path.match(/^\/static\/([0-9a-f]{32})\/app\.js$/)?.[1];
  console.table({path, tab, server});
})();
```

- **탭만 다르고 서버와 소스가 일치함.** 탭에서 이전 JavaScript가 계속 실행 중일 수 있습니다. 로비에서 갱신한 뒤 새 시작 경로를 확인합니다.
- **탭과 서버가 같고 소스가 다름.** 빌드에 포함한 파일, 바이너리, 컨테이너 이미지와 트래픽 목적지를 확인합니다. 파일 수정 전에 시작한 프로세스는 기존 내용을 제공합니다.
- **서버 값이 번갈아 나타남.** 트래픽을 받는 빌드들이 무엇인지 봅니다. 여러 요청을 비교한 뒤 브라우저 캐시 문제인지 판단합니다.
- **세 값이 같음.** [실제 입력 순서](controls.kr.md#터치-입력-예제), 활성 모드, 확대 배율, 조작 설정과 화면 크기를 재현합니다. 버전이 맞더라도 선택한 도구나 대상이 동작 조건을 만족하지 않을 수 있습니다.

## 묶음 생성

1. [assets.go](../../web/assets.go)는 `index.html`, `google.html`, 최상위 JS와 CSS, `assets/` 아래에 지정한 WebP, WOFF2, SVG와 글꼴 라이선스 파일을 내장합니다. 로컬에서도 Go 빌드 시점에 포함합니다. 실행 중인 프로세스의 작업 폴더에 있는 파일을 바꿔도 제공하는 내용은 그대로입니다.
2. 프로세스 초기화 때 `buildBundle`이 내장 파일을 상대 경로의 사전순으로 읽습니다. 각 항목의 상대 경로, 값이 0인 바이트 한 개, 십진수로 쓴 바이트 길이, 값이 0인 바이트 한 개와 정확한 원본 내용을 SHA-256에 넣습니다. 결과의 앞 16바이트를 소문자 16진수 32자로 표현합니다. 파일 수정 시각은 포함하지 않습니다.
3. HTML도 URL을 바꾸기 **전**에 계산에 참여합니다. HTML 안에서 큰따옴표로 감싼 알려진 자산의 절대 경로를 `/static/<version>/` 아래로 바꿉니다. 일반 탐색 링크, 외부 주소와 `/google.html` 페이지 경로는 유지합니다. 문자열 그대로 치환하므로 작은따옴표를 사용한 새 경로나 JavaScript에서 직접 조합하는 경로는 별도로 처리해야 합니다.
4. `app.js`와 `google-button.js`는 전체 릴리스 버전을 유지합니다. 그 외 파일은 로컬 참조를 바꾼 결과의 SHA-256 앞 16바이트를 사용합니다. 프로젝트 형식에 맞춘 한 줄짜리 ES 모듈 가져오기·다시 내보내기와 CSS `url(./assets/...)` 참조를 따라가므로 하위 파일이 바뀌면 이를 쓰는 상위 파일 주소도 바뀝니다. 순환 참조가 있으면 순환 지점의 모듈에 릴리스 버전을 사용합니다. 로컬 import 선언은 줄 맨 앞에 놓고 문법을 바꾸면 URL 테스트를 실행하세요. [ui.js](../../web/ui.js)는 문서의 시작 스크립트에서 릴리스 버전을 읽습니다. 공유 모듈은 이전 버전부터 재사용한 파일일 수 있습니다. 코인, 깃발, 지뢰, 트로피를 동적으로 그릴 때는 최초 HTML에서 읽어 둔 같은 출처의 SVG 주소를 재사용합니다. 문서에 없는 아이콘은 시작 스크립트의 릴리스 경로를 사용합니다.
5. [Dockerfile](../../Dockerfile)은 웹 소스를 빌드 단계로 복사합니다. [.dockerignore](../../.dockerignore)가 허용하는 입력을 나열하고 [.gcloudignore](../../.gcloudignore)가 해당 목록과 소스 디렉터리를 포함합니다. 파일 형식이나 하위 디렉터리를 추가하면 업로드 규칙과 Go 내장 규칙에 모두 포함하세요. 배포 전 [두 목록을 대조](../operations/packaging.kr.md#빠른-점검)할 수 있습니다.

`web` 밖의 문서만 바꾸면 보통 클라이언트 버전이 그대로입니다. 서버 코드, 런타임 환경, Google 설정과 기능 제공 여부는 독립적으로 바뀔 수 있습니다. 클라이언트 버전은 웹 파일 내용을 식별하는 데 유용합니다. 서버 릴리스를 구분할 때는 Git 커밋과 컨테이너 다이제스트를 따로 사용합니다.

## 글꼴 다운로드

첫 화면에서 **MMS Interface** 두 굵기를 미리 받습니다. 함께 배포하는 Galmuri11에서 필요한 글자만 추린 글꼴로 [SIL Open Font License](../../web/assets/LICENSE.txt)를 따릅니다. 각 원본이 지원하는 화면 문구와 자주 쓰는 한글 음절을 포함합니다. 이름이나 채팅에 다른 글자가 나오면 브라우저가 해당 굵기의 원본도 받을 수 있습니다. 원본 두 개를 모두 받으면 전체 전송량이 원본만 받던 때보다 커질 수 있습니다. 굵기마다 각 파일을 별도로 캐시합니다.

저장소에 생성된 WOFF2 파일이 들어 있으며 서버 빌드에는 Python이 필요 없습니다. 새 문구를 추가해 [글꼴을 다시 생성](../../web/subset_fonts.py)할 때는 저장소 루트에서 일회용 Python 환경을 사용합니다.

```sh
python3 -m pip install 'fonttools[woff]==4.69.1' 'Brotli==1.2.1'
python3 web/subset_fonts.py
python3 web/subset_fonts.py --check
```

`--check`는 메모리에서 다시 만든 바이트를 저장소의 파일과 대조하고 글자 범위, 윤곽선, 글자 너비, 줄 배치 지표와 라이선스 정보를 확인합니다. [모바일 브라우저 테스트](../../tests/browser.cjs)에서는 첫 화면의 요청을 확인한 뒤 드문 글자가 든 이름으로 원본 두 굵기를 모두 불러옵니다.

## HTTP 캐시

[바깥쪽 핸들러](../../internal/transport/http.go)가 기본 정책을 설정합니다. [묶음 핸들러](../../web/assets.go)가 아는 리소스를 제공할 때 이를 바꿉니다. 아래 표는 일반적인 GET 성공과 대표적인 404 응답입니다. `V`는 정확한 현재 버전입니다.

| 요청 | 상태 | `Cache-Control` |
| --- | ---: | --- |
| `/`, `/index.html`, `/google.html` | 200 | `no-store` |
| `/static/V/board.js` 또는 해당 릴리스에서 아는 자산 | 200 | `public, max-age=31536000, immutable` |
| `/static/<파일 해시>/<이름>`의 해시가 일치하는 의존 파일 | 200 | `public, max-age=31536000, immutable` |
| `/board.js` 또는 버전 없는 기존 자산 | 200 | `no-cache` |
| 형식이 맞는 16진수 32자리 다른 버전 아래의 기존 파일 | 200 | `no-store` |
| 잘못된 버전, 없는 파일, 정적 파일 경로 아래의 HTML 또는 내장 디렉터리 이름 | 404 | `no-cache` |
| `/api/auth/session`과 다른 API, `/healthz` | 성공 시 200 | `no-store` |
| `/livez` | 200 | `no-cache` |

프로세스는 시작할 때 512바이트 이상인 내장 텍스트 파일의 gzip 사본을 만들고 더 작을 때만 보관합니다. 해당 응답에 `Vary: Accept-Encoding`을 붙이며 클라이언트가 gzip을 명시적으로 허용하고 원본을 더 선호하지 않을 때 압축본을 보냅니다. `Range` 요청은 원본 바이트 기준입니다. 이 처리는 공개 정적 파일과 HTML에만 적용합니다. API와 게임 데이터는 포함하지 않습니다.

### 여러 리비전이 응답하는 경우

버전 A가 HTML을 주고 `/static/A/controls.css` 요청은 버전 B에 도착했다고 가정합니다. B에 그 파일이 있으면 **현재 B의 내용**을 `no-store`로 제공합니다. A의 URL에 B의 내용이 계속 저장되는 것을 방지합니다. 이 경로로 A 버전의 파일을 재구성하지는 않습니다. B에 파일이 없다면 404를 반환합니다. 배포 도중 한 탭에서 서로 다른 버전의 파일을 잠시 사용할 수 있습니다.

예전 탭과 혼합 트래픽이 예상되는 기간에는 이름을 바꾼 시작 파일이나 모듈 경로의 호환성을 유지하세요. 롤백도 양방향에서 시험합니다. 중간 캐시가 헤더를 바꾸면 실제 응답 프로세스의 정책을 확인하세요. 각 프로세스는 자신의 바이너리에 내장한 파일만 보유합니다.

## 열린 탭

- [presence.js](../../web/presence.js)는 탭이 보일 때 접속 신호를 갱신합니다. 약 30초마다 갱신하며 알림 조회에 접속자 수 요청을 함께 보낼 수 있습니다. 표시 상태 변경, 네트워크 연결 복구와 페이지 복원도 계기가 됩니다. 문서가 숨겨져 있거나 요청이 진행 중이면 다음 조회를 건너뛸 수 있습니다.
- [app.js](../../web/app.js)는 로비 탭이 다시 보일 때 세션도 조회합니다. 버전이 있는 성공 응답을 처리하는 [ui.js](../../web/ui.js)가 서버가 알린 디렉터리와 시작 스크립트의 디렉터리를 비교합니다. 나중에 같은 버전의 응답이 오면 안내가 사라질 수 있습니다.
- 갱신 버튼은 로비 안에 있습니다. 진행 중인 경기나 검색을 중단하거나 이미 실행 중인 코드를 교체하지 않습니다. 로비에서 연결과 검색을 하지 않을 때 버튼을 누르면 일반적인 나가기 확인 핸들러를 제거한 뒤 `location.reload()`를 실행합니다. 보통의 브라우저 종료는 `beforeunload`와 `pagehide`를 각각 거칩니다.
- 같은 출처에서 새로고침하면 일반적으로 쿠키와 저장한 조작 설정이 유지됩니다. 저장소를 막은 브라우저도 방문 중에는 메모리의 설정을 사용할 수 있습니다. 다른 탭을 닫거나 세션 저장소를 지우는 동작은 웹 클라이언트를 교체할 때와 영향이 다릅니다.

## 로컬 대조

저장소 루트에서 루프백 주소에 [로컬 서버](../../README.kr.md#바로-실행하기)를 시작합니다. 같은 작업 사본의 다른 셸에서 Go와 Python 3으로 아래를 실행합니다. 기본 주소는 `127.0.0.1:8080`입니다. 다른 로컬 포트라면 검사하는 셸에 `DOC_PORT`를 설정하세요. 파일과 인증 없는 페이지만 읽으며 쿠키, 세션 본문과 계정 정보를 출력하지 않습니다.

```bash
python3 - <<'PY'
import hashlib
import http.client
import json
import os
import pathlib
import subprocess

files = json.loads(subprocess.check_output(
    ["go", "list", "-json", "./web"]
))["EmbedFiles"]
digest = hashlib.sha256()
for name in sorted(files):
    content = (pathlib.Path("web") / name).read_bytes()
    digest.update(name.encode("utf-8") + bytes(1))
    digest.update(str(len(content)).encode("ascii") + bytes(1))
    digest.update(content)
local = digest.hexdigest()[:32]
print("source", local, len(files), "files")

connection = http.client.HTTPConnection(
    "127.0.0.1", int(os.environ.get("DOC_PORT", "8080")), timeout=5
)
def get(path, status, policy):
    connection.request("GET", path)
    response = connection.getresponse()
    body = response.read()
    actual = response.getheader("Cache-Control")
    if (response.status, actual) != (status, policy):
        raise SystemExit(f"{path} returned {response.status} with {actual}")
    return response, body

session, _ = get("/api/auth/session", 200, "no-store")
live = session.getheader("X-MMS-Client-Version")
print("server", live)
if live != local:
    raise SystemExit("The running client and working tree differ")
prefix = f"/static/{live}/"
immutable = "public, max-age=31536000, immutable"
for page, entry in [("/", "app.js"), ("/google.html", "google-button.js")]:
    _, html = get(page, 200, "no-store")
    if (prefix + entry).encode() not in html:
        raise SystemExit(f"Wrong entry in {page}")
bodies = {}
paths = {}
for name in files:
    if name.endswith(".html"):
        continue
    _, bodies[name] = get(prefix + name, 200, immutable)
    token = hashlib.sha256(bodies[name]).hexdigest()[:32]
    if name in ("app.js", "google-button.js"):
        token = live
    paths[name] = f"/static/{token}/{name}"
for name, body in bodies.items():
    _, direct = get(paths[name], 200, immutable)
    expected = (pathlib.Path("web") / name).read_bytes()
    if name.endswith((".js", ".css")):
        for asset, path in paths.items():
            expected = expected.replace(f"./{asset}".encode(), path.encode())
    if direct != body or body != expected:
        raise SystemExit(f"Unexpected bytes for {name}")
other = ("1" if live[0] == "0" else "0") + live[1:]
get(f"/static/{other}/board.js", 200, "no-store")
get("/board.js", 200, "no-cache")
get("/static/invalid/board.js", 404, "no-cache")
connection.close()
print("Bundle and cache checks passed")
PY
```

소스 버전이 다르면 다른 빌드를 현재 빌드로 잘못 판단하지 않도록 검사를 중단합니다. 로컬 바이너리와 비교할 때는 같은 빌드 설정과 소스 트리를 쓰세요. 필터를 적용한 소스 트리에서 만든 컨테이너는 빠진 파일이 있을 때 값이 다를 수 있습니다.

## 릴리스 검사

```bash
go test -count=1 ./web -run '^Test(BundleVersion|IndependentMediaVersions|DependencyVersions|EmbeddedAssetURLs|CompressedAssets)$'
go test -count=1 ./internal/transport -run 'Test(ClientAssetCaching|PublicBundleAndSession|GoogleButtonPolicy)'
```

[묶음 테스트](../../web/assets_test.go)는 수정 시각과 내용 변경을 구분합니다. [전송 테스트](../../internal/transport/assets_test.go)는 두 HTML 문서, 기존 자산, 다른 버전과 유효하지 않은 경로를 검사합니다. [브라우저 테스트](../../tests/browser.cjs)는 불러온 모듈, 글꼴과 CSS 경로를 확인하고 경기 진행 중 서버가 바뀐 상황을 모의합니다.

외부 배포 없이 실제 교체를 확인하려면 내장 스타일시트 하나만 다른 두 로컬 임시 빌드를 사용합니다. A를 시작하고 로비를 연 뒤 시작 파일의 버전을 확인합니다. A를 중지하고 같은 루프백 주소에서 B를 시작한 뒤 탭을 앞으로 가져옵니다. 로비 갱신을 누르기 전에는 실행 중인 스크립트가 A에 머무르는지 확인합니다. 갱신 후 B의 경로와 유지된 조작 설정을 확인합니다. B에서 A로 돌아가는 방향도 반복합니다. 처음부터 끝까지 같은 출처와 일회용 데이터를 쓰세요.
