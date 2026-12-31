# API 스키마 사용법

[API 목록](README.kr.md) · [English](contracts.md) · **한국어** · [HTTP 스키마](openapi.yaml) · [게임 스키마](websocket.schema.json) · [개발](../development.kr.md)

클라이언트 메시지를 보내기 전에 형식을 검사하거나, 응답을 확인하거나, 서버 변경 내용을 검토할 때 사용합니다. 이 페이지의 예제는 저장소 루트에서 실행하세요. 로컬 파일과 가상 데이터만 사용하며 서버를 시작하거나 요청을 보내지 않습니다.

| 확인할 내용 | 시작 위치 | 추가로 확인할 내용 |
| --- | --- | --- |
| HTTP 요청과 응답 형식 | [OpenAPI 3.1](openapi.yaml)의 `paths` → URL → 소문자 메서드 | 스키마 디렉터리를 기준으로 `externalDocs.url`이 가리키는 동작별 설명을 봅니다. |
| 현재 브라우저에서 허용되는 동작 | `security`, `parameters`, `x-access` | [쿠키, 출처, 세션 표시값](http.kr.md)과 [역할별 접근 권한 및 제재](README.kr.md#접근-권한)를 확인합니다. |
| 구독 중 도착하는 데이터 | `responses` → `'200'` → `content`에서 실제로 받은 미디어 유형을 선택합니다. | [레코드 구분, 연결 유지 신호, 변경 알림](streams.kr.md)을 확인합니다. |
| 게임 연결에서 주고받는 데이터 | [JSON Schema 2020-12](websocket.schema.json)의 `$defs` → `Join`, `Action`, `ServerFrame` | [메시지 순서](websocket.kr.md)와 [플레이어별 상태 복원](state.kr.md)을 확인합니다. |
| 실제 계정에 영향 없이 검증하는 방법 | [문서 검사](#검사-실행) | [로컬 게스트 세션](http.kr.md#첫-요청), [연습 예제](websocket.kr.md#브라우저-검증), [프로젝트 테스트](../development.kr.md#개발과-검증)를 이용합니다. |

[오프라인 명세 보기](../manual.kr.md#api-호출-살펴보기)에서 호출과 연결된 정의를 확인할 수 있습니다. `$ref`로 가리키는 다른 정의도 펼쳐보세요.

## 검사 실행

pip를 사용할 수 있는 Python 3.10 이상, ES 모듈을 자동으로 인식하는 Node.js, Bash, Make가 필요합니다. 예제는 Python 3.14와 Node.js 24에서 검증했습니다. 아래 명령은 [문서 검사 패키지](../../tests/docs-requirements.txt)를 임시 디렉터리에 설치하고 현재 셸에서 사용합니다. 환경 설정을 격리하려면 별도 터미널에서 실행하세요.

```bash
tools_dir="$(mktemp -d)"
python3 -m pip install --target "$tools_dir" -r tests/docs-requirements.txt
export PYTHONPATH="$tools_dir"
make docs-check
python3 tests/docs.py --require-openapi
```

`make docs-check`는 [tests/docs.py](../../tests/docs.py)를 실행합니다. PyYAML, jsonschema, markdown-it-py만 설치된 경우에는 전체 OpenAPI 문서 형식 검사를 건너뛰었다고 알립니다. 스키마, 예제, 소스 대조, 링크 검사는 그대로 실행합니다. 배포 전 검사에서 추가 검증기를 필수로 사용하려면 `--require-openapi`를 붙입니다. 이 명령은 `make check`, `make browser-test`와 별도로 실행하며 게임 서버를 구동할 때는 Python이 필요 없습니다.

실행 중인 서버를 확인하려면 `make docs-protocol`로 [모든 경로와 소켓 메시지 종류](integration.kr.md)를 검사하세요. 명세의 예제로 요청을 만들고 실제 로컬 응답을 검증한 뒤 문서에 있는 JavaScript 함수로 처리합니다.

### 실패 원인 찾기

| 검사 | 확인할 내용 |
| --- | --- |
| 내부 링크, 제목, 화면 사진 | 대상 언어의 실제 경로와 대소문자, 제목을 확인합니다. 이미지를 [docs/screenshots](../screenshots)에 모으고 모든 사진에 연결된 문서가 있게 합니다. |
| 한영 문서 쌍과 예제 | 영어 문서마다 `.kr.md`가 있어야 합니다. 모든 문서의 코드 블록 순서와 언어 태그를 맞춥니다. 코드와 예제 데이터는 동일하게 유지하고 주변 설명, 그림 문구와 일반 텍스트 판의 범례를 번역합니다. |
| 경로, 동작별 제목, 오류 코드 | [경로 등록](../../internal/transport/http.go), 세부 동작 분기와 [오류 응답](errors.kr.md)을 봅니다. 두 언어의 API 목록과 상세 제목을 함께 고칩니다. |
| JSON 필드, 메시지 종류 | Go의 JSON 태그와 포함된 구조체, `omitempty`와 `omitzero`를 봅니다. [송신 메시지](../../internal/transport/ws.go)와 [플레이어에게 보이는 형식](../../internal/game/types.go)을 확인합니다. |
| 상품, AI 단계 | [클라이언트 아이템 ID](../../web/cat-catalog.js), [서버 가격](../../internal/account/shop.go), [아이템 표](inventory.kr.md), 세션 예제의 [AI 단계별 값](../../internal/game/bots.go)을 대조합니다. |
| 보드나 AI 수치 | [게임 가이드](../guide.kr.md#보드와-조작), [추론 한도](../architecture/bots.kr.md#단계-선택), 세션 예제와 [보드 설정](../../internal/game/types.go)을 대조합니다. Go와 Node.js가 있으면 `make docs-examples`로 [게임판 예제](../architecture/board.kr.md#검증), 추론과 점수를 별도 검증합니다. |
| 컬렉션이나 만료 정책 | [저장소 이름과 기한](../architecture/storage.kr.md#컬렉션)을 [배포 도구](../../mms-cloudrun.sh)와 [Cloud Run 설정](../cloud-run.kr.md)에서 대조합니다. 이 검사는 로컬 코드를 읽으며 클라우드 계정에 접속하지 않습니다. |
| 배포 명령이나 상태 확인 | [명령 목록](../operations/commands.kr.md#명령)을 도움말과 허용하는 이름에 대조하고 [HTTP 점검](../operations/commands.kr.md#http-점검)의 상태, 제한 시간과 순서를 확인합니다. |
| 서버 설정 | [설정 표](../operations/configuration.kr.md#서버-변수)와 [서버 코드](../../cmd/server/config.go), [기본 게임 설정](../../internal/game/types.go), [Compose 환경](../../docker-compose.yml)의 키와 기본값을 확인합니다. |
| 셸 테스트 예제 | [Make 대상](../../Makefile), Go 패키지, `-tags=mmsdocs`, 최상위 테스트 이름을 확인하세요. 검사기는 `-run`에 나열된 각각의 이름이나 접두사를 따로 확인합니다. `-run '^ 이름이 맞아도 실행 시 생략될 수 있습니다. `go test -count=1 -v` 출력에서 실제로 어떤 저장소가 실행됐는지 확인하세요. |`와 `-bench`를 함께 쓰면 해당 패키지에 요청한 벤치마크가 있는지 확인합니다. 이름이 맞아도 실행 시 생략될 수 있습니다. `go test -count=1 -v` 출력에서 실제로 어떤 저장소가 실행됐는지 확인하세요. |
| 예제 값이나 참조 오류 | 오류가 가리키는 동작이나 문서 줄 번호, JSON 경로를 찾습니다. 스키마에 값을 추가하기 전에 참조 대상과 필드 조합 규칙을 확인합니다. |

검사기는 저장소 루트 및 `docs/` 아래 Markdown의 내부 링크와 제목, 스크린샷, 의도하지 않은 취소선을 검사합니다. HTTP 경로, Go의 주요 공개 필드, 메시지 종류, 오류 코드, 상품 목록을 문서와 대조합니다. 소스 검사는 현재 저장소의 Go 선언과 분기 형태를 이용하므로 프로토콜이 같아도 코드를 정리하면서 검사 부분을 함께 바꿔야 할 수 있습니다.

번역한 링크가 열리더라도 엉뚱한 절로 이동할 수 있습니다. 검사기는 제목 순서와 단계를 맞춘 뒤 **각 절 안에서** 링크 대상을 대조합니다. 문장 순서는 달라도 됩니다. 번역할 때 영어 제목을 가리키는 링크는 대응하는 한국어 제목에 연결하세요. 소스 파일과 외부 자료는 같은 대상을 유지하세요. 로컬 도구에는 `lang=ko`와 `lang=en`을 씁니다. `.en.png` 또는 `.en.jpg`로 끝나는 화면 사진은 `.en`을 뺀 이름과 짝을 이룹니다. 공통 이미지는 두 언어에서 같이 씁니다. 번역문과 제목 각각의 의미는 직접 검토해야 합니다.

전체 가이드에서 JSON을 파싱하고 Bash, JavaScript와 Python 문법을 검사합니다. [웹 자산 대조](../architecture/assets.kr.md#로컬-대조)와 [사전 검사](../architecture/preferences.kr.md#사전-검사)의 셸 안에 있는 Python 코드도 포함합니다. API 문서는 JSON 본문, NDJSON 레코드와 HTTP 오류 예시를 명세에 맞춰 추가로 검사합니다. 세션 점수와 제재 정보만 발췌한 두 예제는 가장 바깥쪽 필수 필드 목록만 완화합니다. 문서 속 코드를 실제로 실행하거나 외부 링크를 열거나 그림을 렌더링하거나 로그인을 시뮬레이션하는 검사는 포함하지 않습니다. Node.js로 저장소의 아이템 목록 모듈을 불러오므로 신뢰할 수 있는 작업 사본에서 실행하세요.

## HTTP 동작

[OpenAPI 문서](openapi.yaml)는 `/api` 아래 동작 45개와 상태 확인 경로 2개를 설명합니다. 게임 소켓은 별도 프로토콜입니다. 기준 URL `/`는 현재 출처를 가리킵니다. `info.version`은 명세서 자체의 버전입니다. 웹 자산 버전, 게임 라운드, 참가자 구성, 방 설정 버전과 독립적입니다. URL에 `/v1`을 추가하지 않습니다.

- `operationId`는 문서 안에서 동작을 식별하는 이름입니다. 확장 필드 `x-access`에 사용 권한을 요약합니다. 요청의 목적에 따라 로그인 필요 여부가 달라지는 경우도 있습니다.
- `security` 배열의 객체 하나가 쿠키 조건을 만족하는 한 가지 방법입니다. 같은 객체 안의 키는 함께 필요합니다. 서버 설정에 따라 로컬 또는 보안 쿠키 묶음을 사용합니다. 공개 동작에도 출처, 세션 표시값, 인증 증명이나 요청 필드가 필요할 수 있습니다.
- Google 증명은 인증 목적 및 인증을 시작한 브라우저와 연결됩니다. 스키마는 형식을 확인하고, 실제 인증 여부와 남은 유효 기간, 일회성 사용 여부는 애플리케이션이 판정합니다. [전체 순서](auth.kr.md#google-인증)를 따라야 합니다.
- 응답의 `$ref`가 가리키는 객체에서 미디어 유형을 찾습니다. HTTP 상태와 `Content-Type`을 함께 봅니다. 같은 경로에서 실패 원인에 따라 JSON 또는 일반 텍스트가 올 수 있습니다. 재사용하는 상태별 스키마에는 서비스 전체에서 해당 상태에 사용하는 코드들이 있습니다. [실제 오류 조건](errors.kr.md)은 동작마다 다릅니다.
- 요청 스키마는 클라이언트가 전송할 권장 필드 조합을 다룹니다. 공용 Go 입력 구조체는 일부 예전 필드나 해당 동작과 무관한 값도 받아들입니다. 명세 검사에서는 응답 필드를 엄격하게 확인합니다. 운영 클라이언트에서는 새 필드를 수용하고 필드 누락, 빈 배열, `null`을 구분하세요.
- 스키마로는 전체 요청 바이트 제한, 잔액, 소유권, 최신 시각, 현재 좌석, 관리자 권한을 확인할 수 없습니다. 재시도할 때 상태가 다시 변경될 수 있는 동작은 [응답 유실 시 복구 방법](errors.kr.md#응답을-받지-못했을-때)을 따릅니다.

### 구매 요청 검증

로컬 참조가 정상적으로 연결되도록 검증 루트에 `components`를 유지합니다. 아래 예제는 `buyItem Member`를 출력합니다. 클라이언트가 표시한 가격을 보내면 서버가 최신 가격을 확인하고 코인을 차감합니다.

```python
from pathlib import Path
import yaml
from jsonschema import Draft202012Validator

api = yaml.safe_load(Path("docs/api/openapi.yaml").read_text(encoding="utf-8"))
op = api["paths"]["/api/shop/buy"]["post"]
media = op["requestBody"]["content"]["application/json"]
schema = {"components": api["components"], **media["schema"]}
purchase = Draft202012Validator(schema)

purchase.validate(media["example"])
assert purchase.is_valid({"item": "mark:cherry", "expectedPrice": 10})
assert not purchase.is_valid({"item": "mark:cherry", "expectedPrice": -1})
assert not purchase.is_valid({"item": "mark:cherry", "coins": 10})
print(op["operationId"], op["x-access"])
```

음수가 아닌 과거 가격은 형식 검사를 통과해도 `409 price_changed`가 발생할 수 있습니다. 상품을 미리 본 이후 구매 전까지 선물 등으로 이미 받았을 수도 있습니다. [프로필](profile.kr.md)을 다시 읽은 뒤 화면을 갱신하세요. 예상 가격을 생략하면 서버에서 가격 일치 검사를 건너뜁니다.

### 구독 레코드 검증

`application/x-ndjson` 응답은 텍스트입니다. 이 문서의 확장 필드 `x-ndjson-item-schema`는 **비어 있지 않은 완전한 한 줄**의 형식을 설명합니다. 범용 OpenAPI 도구는 이 확장 필드를 무시할 수 있습니다. 스트림을 읽을 때는 개별 레코드의 스키마를 사용합니다. 아래 예제는 완성된 로컬 문자열에서 한 줄씩 읽습니다.

```python
import json
from pathlib import Path
import yaml
from jsonschema import Draft202012Validator

api = yaml.safe_load(Path("docs/api/openapi.yaml").read_text(encoding="utf-8"))
op = api["paths"]["/api/inbox/events"]["get"]
stream = op["responses"]["200"]["content"]["application/x-ndjson"]
check = Draft202012Validator({"components": api["components"], **stream["x-ndjson-item-schema"]})
for line in stream["example"].splitlines():
    if line.strip():
        check.validate(json.loads(line))
```

실제 수신 시에는 [점진적으로 읽는 코드](streams.kr.md#브라우저-예제)를 사용해 데이터 조각 사이에서 나뉜 UTF-8 문자도 처리합니다. 빈 줄은 연결 유지 신호입니다. 공개 스트림의 빈 JSON 객체에는 별도 의미가 있습니다. `accessChanged`가 담긴 단일 `application/json` 응답을 받으면 세션을 다시 조회합니다.

## 게임 메시지

루트 스키마는 클라이언트나 서버의 JSON 메시지 하나를 받습니다. 연결 단계와 방향을 알 때는 더 구체적인 형식을 선택하세요. WebSocket 제어용 핑, 퐁, 종료 프레임은 전송 계층에서 처리합니다. JSON 검증기에 넘기지 않습니다.

```python
import json
from pathlib import Path
from jsonschema import Draft202012Validator

path = Path("docs/api/websocket.schema.json")
protocol = json.loads(path.read_text(encoding="utf-8"))

def validator(name):
    return Draft202012Validator({"$defs": protocol["$defs"], "$ref": f"#/$defs/{name}"})

join = validator("Join")
action = validator("Action")
reply = validator("ServerFrame")

join.validate({"type": "join", "mode": "any"})
action.validate({"type": "ping"})
reply.validate({"type": "pong"})
assert not join.is_valid({"type": "ping"})
assert not action.is_valid({"type": "pong"})
assert not reply.is_valid({"type": "join", "mode": "any"})
```

| 시작점 | 적용 시점 | 추가 확인 사항 |
| --- | --- | --- |
| `Join` | 첫 텍스트 메시지, 입장 방식 6개 중 하나 | 현재 세션 표시값을 유지하고 필요한 방 코드나 설정을 보냅니다. 좌석이 확정될 때까지 기다립니다. |
| `Action` | 입장 후 요청, 대기방 전환용 `any` 포함 | 동작에 필요한 최신 방 코드, 라운드, 단계, 참가자 구성, 설정 버전을 사용합니다. 좌표를 현재 판의 크기로 제한합니다. |
| `ServerFrame` | 최초 오류를 포함한 모든 JSON 응답 | `welcome`과 전체 상태를 기다립니다. 재연결이나 방 전환으로 기준이 바뀌면 모델을 새로 구성합니다. |
| `Snapshot` | 응답 안의 `state` 속성만 검증 | 칸과 표시의 변경분을 합칩니다. 채팅을 덧붙이기 전에 `keepChat`을 적용합니다. 교체, 초기화, 생략은 [상태 갱신 규칙](state.kr.md#갱신-적용)을 따릅니다. |

형식이 유효한 `mark` 메시지도 열린 칸을 가리키면 거절될 수 있습니다. 응답 형식만으로는 수신자가 각 필드를 볼 권한까지 판정할 수 없습니다. 지뢰 위치, 개인 표시, 비공개 데이터, 늦게 입장한 사용자의 이전 채팅 차단은 독립된 세션 두 개로 검증하세요.

## 명세 변경 절차

1. 서버 핸들러, Go 입력 또는 공개 응답 타입, 권한 검사, 호출부를 찾습니다. 게임 동작은 방의 상태 변화와 수신자별 스냅샷까지 추적합니다.
2. 생략 가능한 필드, 오류 상태, 제한, 예제까지 스키마에 반영합니다. 바뀌지 않은 동작의 ID를 유지합니다. 로컬 참조는 같은 문서 안에서 연결합니다.
3. 양쪽 언어의 [경로 목록](README.kr.md#http-목록), 연결한 상세 설명과 예제를 고칩니다. 관련된 경우 응답이 유실되거나 세션이 바뀌었을 때의 처리도 기록합니다.
4. 위의 엄격한 검사를 실행합니다. [Go 및 브라우저 테스트](../development.kr.md#개발과-검증)로 성공과 거절 경로를 확인합니다. 임시 로컬 저장소에 가상 사용자를 만드세요. 공유할 테스트 자료에서 쿠키, 인증 증명, 실제 메시지 내용, 계정 식별자를 제거합니다.
5. 기존 클라이언트에 영향을 주는 변경이면 새 연결과 방 복구를 모두 확인합니다. 저장 구조를 바꿨다면 기존 레코드와 신규 레코드를 함께 검사합니다. 배포 후에는 클라이언트 버전까지 확인합니다.
