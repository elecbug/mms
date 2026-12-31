# 배포에 들어가는 파일

[Cloud Run](../cloud-run.kr.md) · [English](packaging.md) · **한국어** · [개발](../development.kr.md) · [웹 묶음](../architecture/assets.kr.md) · [Dockerfile](../../Dockerfile)

같은 작업 사본에서도 Go 직접 실행, 소스 업로드, 로컬 Docker 빌드가 선택하는 파일이 다를 수 있습니다. 배포본에서 그림이 누락되거나 뜻밖의 모듈이 들어갔거나 로컬 빌드와 동작이 다르다면 선택된 경로부터 확인합니다.

[빠른 점검](#빠른-점검) · [입력](#소스-선택) · [빌드 단계](#빌드-단계) · [Compose](#로컬-컨테이너) · [파일 추가](#파일-추가) · [문제 해결](#문제-해결)

## 빠른 점검

신뢰할 수 있는 Git 작업 사본에서 Google Cloud CLI, Go, Python 3를 `PATH`에 준비합니다. 첫 명령은 로컬 업로드 목록을 출력합니다. 나머지 두 명령은 목록을 대조하고, 마지막 명령은 임시 Linux 실행 파일까지 빌드합니다. 클라우드 빌드 제출, 이미지 푸시, DB 사용이나 배포는 수행하지 않습니다.

```bash
./mms-cloudrun.sh files
python3 tests/source_upload.py
python3 tests/source_upload.py --build
```

[대조 도구](../../tests/source_upload.py)는 `GOPROXY=off`, `GOWORK=off`와 `GOTOOLCHAIN=local`을 설정합니다. 필요한 Go 도구 모음과 프로젝트 모듈이 이미 로컬에 있어야 합니다. 필요하면 먼저 [개발 환경](../../README.kr.md#바로-실행하기)을 준비하고 `go mod download`를 실행하세요. 로컬 목록 명령에는 임시 Cloud SDK 설정을 사용합니다.

1. `CGO_ENABLED=0`, `GOOS=linux`, `GOARCH=amd64`로 `go list`를 실행해 `./cmd/server`가 사용하는 주 모듈 파일을 찾습니다. 가져오는 패키지의 Go 소스와 클라이언트에 내장하는 파일도 포함합니다.
2. 패키징 파일 다섯 개를 더해 `gcloud meta list-files-for-upload` 결과와 대조합니다. 업로드 경로가 Git 인덱스에 있는지, 필요한 파일이 심볼릭 링크를 거치지 않고 접근할 수 있는 일반 파일인지 확인합니다.
3. `--build`를 쓰면 같은 파일을 임시 디렉터리에 복사합니다. 모듈 정보를 읽기 전용으로 사용하고 경로와 심벌을 제거해 빌드합니다. 임시 디렉터리에는 프로젝트 Git 정보가 없어 VCS 정보 삽입을 끕니다. 종료할 때 임시 디렉터리를 정리합니다.

대조 통과는 파일 선정에 대한 결과입니다. 추적 중인 파일에도 로컬 변경이 있을 수 있습니다. 게시 전 `git status --short`, `git diff`와 `git diff --cached`를 검토하세요. 선택적인 빌드는 호스트의 Go 도구 모음과 모듈 캐시를 사용합니다. Docker 이미지 레이어, Alpine 패키지, Cloud Build 권한, 레지스트리 접근과 원격 리비전 준비 상태는 따로 확인해야 합니다.

## 소스 선택

| 실행 경로 | 선택 기준 | 차이가 생길 수 있는 지점 |
| --- | --- | --- |
| Go 직접 실행 | 작업 트리의 패키지 의존성과 [Go 내장 패턴](../../web/assets.go) | 추적하지 않는 모듈이나 자산도 로컬 빌드에 들어갈 수 있습니다. 내장 파일을 수정하면 다시 빌드해야 합니다. |
| `deploy`와 `deploy --source-only` | 스크립트가 `gcloud run deploy --source`에 저장소 루트를 전달 | [.gcloudignore](../../.gcloudignore)가 [.dockerignore](../../.dockerignore)를 포함하고 소스 디렉터리 안으로 진입할 수 있게 합니다. |
| `update-deploy` | 최신 소스를 당긴 뒤 루트를 제출하고 [mms-cloudbuild.yaml](../../mms-cloudbuild.yaml)을 별도 빌드 설정으로 지정 | 소스 묶음 안에 YAML 파일이 없어도 됩니다. 빌드가 해당 소스에서 Docker를 실행합니다. |
| `update-deploy-local`과 Compose | 작업 사본 루트를 기준으로 한 로컬 Docker 컨텍스트 | Docker는 `.dockerignore`를 읽습니다. 로컬 빌더는 Cloud Build YAML을 실행하지 않습니다. |
| `update-image` | 레지스트리에서 생성 시각이 가장 최근인 버전 | 로컬 소스를 빌드하지 않습니다. Git으로 최신 소스를 받아도 선택한 이미지 내용이 그와 같다고 판단할 수는 없습니다. |

### 대조한 목록 예제

한 리비전에서 검증한 경로는 **112개**였습니다. 현재 예상 수량은 위 명령으로 확인하세요. 소스 파일을 추가하면 수량이 달라질 수 있습니다.

| 영역 | Go 파일 | 내장 파일 | 기타 경로 |
| --- | ---: | ---: | ---: |
| `cmd/server` | 2 | 0 | 0 |
| `internal/account` | 18 | 0 | 0 |
| `internal/game` | 14 | 0 | 0 |
| `internal/storage` | 3 | 0 | 0 |
| `internal/transport` | 9 | 0 | 0 |
| `web` | 1 | 60 | 0 |
| `Dockerfile`, `.dockerignore`, `LICENSE`, `go.mod`, `go.sum` | 0 | 0 | 5 |

무시 규칙은 먼저 모든 경로를 제외하고 허용하는 빌드 파일, Go 패키지와 클라이언트 파일을 나열합니다. 테스트 소스, 문서, 검증 스크린샷, 로컬 DB, 프로젝트 선택 파일, `.image`와 `.env`는 업로드에서 제외됩니다. 문서 도구도 게임의 내장 자산과 분리합니다.

추적 파일에 변경이 없어도 목록을 확인할 필요가 있습니다. 업데이트 스크립트는 `git status --porcelain --untracked-files=no`로 확인합니다. 새로 만든 `web/preview_only.js`는 빌드 와일드카드와 Go 내장 패턴에 모두 들어갈 수 있습니다. 반대로 점으로 시작한 JS 파일은 로컬에서 `*.js`에 맞아도 숨김 파일 제외 규칙 때문에 업로드에서 빠질 수 있습니다. 개인 메모와 설정은 클라이언트 소스 트리 밖에 두세요.

## 빌드 단계

1. [빌드 단계](../../Dockerfile)는 다이제스트로 고정한 Go Alpine 이미지에서 시작합니다. 모듈 명세를 먼저 복사합니다. `go mod download`가 실패하면 그 다운로드에 한해 Go HTTP/2 클라이언트를 끄고 다시 시도합니다. 그다음 `cmd`, `internal`, `web`을 복사합니다.
2. 컴파일 단계는 모듈 다운로드와 cgo를 끄고 Linux용 `./cmd/server`를 `/out/mms`에 만듭니다. 브라우저 파일은 실행 파일에 이미 들어 있습니다. 별도 프런트엔드 패키지 설치나 정적 파일 업로드는 없습니다.
3. 다이제스트로 고정한 최종 Alpine 단계는 CA 인증서를 설치하고 10001 사용자와 그룹을 만든 뒤 `/app/var`를 준비합니다. 실행 파일을 `/usr/local/bin/mms`에, 프로젝트 라이선스를 `/usr/share/licenses/mms/LICENSE`에 복사합니다. 글꼴 라이선스는 내장 클라이언트에도 포함됩니다.
4. 진입점은 `/app`에서 `10001:10001`로 실행 파일을 시작하며 기본값은 `PORT=8080`입니다. Cloud Run 전체 배포 시 스크립트가 Firestore를 선택합니다. 로컬 Compose 기본 설정은 마운트한 DB 디렉터리를 사용합니다.

이미지 다이제스트는 컨테이너 이미지 전체를, `X-MMS-Client-Version`은 내장 클라이언트를 식별합니다. 서버만 바꾸면 실행 파일이 달라져도 클라이언트 버전은 같을 수 있습니다. [묶음 대조](../architecture/assets.kr.md#로컬-대조)로 클라이언트 바이트를 확인하세요.

## 로컬 컨테이너

[Compose 파일](../../docker-compose.yml)은 기본적으로 `127.0.0.1:8080`을 노출합니다. 호스트 주소와 호스트 포트에는 `MMS_HOST`와 `MMS_PORT`를 사용합니다. 컨테이너 안에서는 8080으로 수신합니다. 이름 있는 볼륨 `mms-data`를 `/app/var`에 마운트합니다. 파일 저장 방식에서는 컨테이너가 이곳에 `mms.db`를 씁니다. Go로 직접 실행할 때는 기본적으로 작업 사본 안의 다른 파일을 사용합니다.

```bash
docker compose config --quiet
docker compose up --build
```

같은 프로젝트의 다른 셸에서 아래 명령을 실행합니다. 첫 HTTP 요청은 저장소를 포함한 가용성을 확인합니다. 마지막 명령은 해당 Compose 프로젝트를 내리고 이름 있는 볼륨은 남깁니다. 주소나 포트를 바꿨다면 반영하세요.

```bash
docker compose ps
curl -fsS http://127.0.0.1:8080/healthz
docker compose down
```

서비스는 읽기 전용 루트 파일 시스템을 사용하고 모든 Linux capability를 제거하며 init 프로세스와 512 MiB 메모리 제한을 설정합니다. 종료 유예 시간은 12초입니다. [서버의 종료 절차](configuration.kr.md#재시작과-복구)는 HTTP와 업그레이드된 연결을 함께 정리하는 데 8초를 허용합니다. 로컬 상태 검사는 컨테이너 안의 `wget`으로 `/healthz`에 30초마다 요청합니다. 제한 시간은 7초, 시작 유예는 10초, 재시도는 3회입니다.

## 파일 추가

| 변경 | 확인할 사항 |
| --- | --- |
| 새 Go 패키지 | 서버에서 가져오고 양쪽 무시 규칙에서 디렉터리와 파일을 허용합니다. Dockerfile에서 상위 디렉터리를 복사하는지 확인합니다. |
| 새 브라우저 모듈이나 스타일 | 내장 패턴과 무시 규칙을 확인한 뒤 버전이 붙은 클라이언트에서 불러옵니다. 와일드카드에 맞는 디렉터리에서 임시 실험 파일을 치웁니다. |
| 새 자산 유형이나 하위 디렉터리 | 내장, 업로드와 응답 규칙을 함께 확장합니다. MIME 유형과 [캐시 정책](../architecture/assets.kr.md#http-캐시)을 확인합니다. |
| 테스트 전용 도구 | 테스트 소스나 별도 테스트 디렉터리를 사용합니다. 업로드 목록을 확인해 이미지에 들어가지 않는지 봅니다. |
| Go 의존성 밖의 새 빌드 입력 | Dockerfile과 허용 목록을 검토합니다. 빌드에 필요하다면 대조 도구의 `BUILD_FILES`에도 넣습니다. |

## 문제 해결

| 출력 | 다음 점검 |
| --- | --- |
| `missing from preview` | Go에는 포함되지만 업로드에서 빠집니다. 해당 경로, 숨김 파일과 상위 디렉터리 진입 규칙을 확인합니다. |
| `unexpected in preview` | 현재 Go와 패키징 목록 밖의 경로를 선택했습니다. 예외를 넣기 전에 필요한 이유를 확인합니다. |
| `outside the Git index` | 업로드에 포함되지만 Git 인덱스에는 없는 파일입니다. 로컬에서 검토하고 초안은 컨텍스트 밖으로 이동합니다. |
| `not a regular file in this checkout` | 패키징 파일 누락, 파일 또는 상위 디렉터리의 심볼릭 링크를 확인합니다. |
| 모듈 조회가 비활성화됨 | Go 모듈 캐시를 준비한 뒤 다시 대조합니다. Dockerfile도 의존성 다운로드와 컴파일을 분리합니다. |
| 미리 보기에서 빌드했는데 열린 탭은 구버전 | 선택한 이미지, 실제 서비스하는 리비전, 클라이언트 버전과 [열린 탭의 갱신 동작](../architecture/assets.kr.md#열린-탭)을 비교합니다. |
