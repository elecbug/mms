# 릴리스 검증과 트래픽 복구

[전체 문서](../README.kr.md) · [English](rollout.md) · **한국어** · [Cloud Run](../cloud-run.kr.md) · [스크립트 명령](commands.kr.md) · [인증 진단](credentials.kr.md)

업데이트 전, 배포 도중 터미널 연결이 끊겼을 때 또는 일부 사용자에게 이전 화면이 보일 때 사용하세요. 먼저 **조회 전용 점검**을 진행합니다. **트래픽 변경**이라고 표시된 두 절은 운영자가 각각 판단해 실행할 작업입니다. 이 저장소의 배포 도구는 두 명령을 자동으로 실행하지 않습니다.

## 변경 전 상태 기록

UTC 시각, 서비스, 리전, 현재 트래픽, 검증한 리비전 이름과 해당 이미지 다이제스트를 간단히 기록합니다. 확인한 계정 정책, 데이터베이스 이름과 클라이언트 버전도 남깁니다. 다음 릴리스 때 트래픽이 자동으로 새 버전을 따라가야 하는지도 기록하세요. 세션 정보, 자격 증명, 비공개 로그, 계정 ID, 채팅과 DB 문서는 기록에서 제외합니다.

| 식별자 | 확인 위치 | 값이 달라질 수 있는 이유 |
| --- | --- | --- |
| Git 커밋 | 빌드 머신에서 `git rev-parse HEAD` | 로컬에 커밋하지 않은 변경이 있을 수 있습니다. 배포 도구의 세 가지 업데이트 경로는 코드를 당겨오므로 완료 후 커밋도 기록하세요. |
| 배포 후보 이미지 | Cloud Build, Buildx 메타데이터 또는 선택한 레지스트리 버전의 다이제스트 | [이미지 선택](commands.kr.md#업데이트-순서)에 따라 다른 작업 사본의 빌드가 선택될 수 있습니다. 태그가 옮겨갈 수 있으므로 다이제스트를 기록합니다. |
| Cloud Run 리비전 | 서비스 트래픽과 리비전 상세 정보 | 같은 이미지여도 환경 변수, 실행 계정이나 보안 비밀 참조가 다를 수 있습니다. 준비 완료된 리비전에도 일반 트래픽이 없을 수 있습니다. |
| 웹 묶음 | [진입 스크립트 URL과 `X-MMS-Client-Version`](../architecture/assets.kr.md#첫-점검) | Go 로직이나 배포 설정만 바꿨다면 32자 클라이언트 식별자가 그대로일 수 있습니다. 브라우저 탭에 이전 파일이 남을 수도 있습니다. |
| 저장된 대전 | 방, 라운드와 [저장된 점수 규칙](../architecture/scoring.kr.md) | 진행 중인 판을 다시 열면 이전 설정이 유지될 수 있습니다. 새 방도 따로 비교하세요. |

아래 절차는 Bash, `gcloud`와 `jq`를 사용합니다. 같은 셸에서 `PROJECT_ID`를 명시적으로 설정하고 확인하세요. 여기서는 `gcloud`에 프로젝트를 직접 넘깁니다. 평소 [스크립트의 프로젝트 파일](commands.kr.md#대상)을 쓴다면 환경 변수와 파일이 일치하는지 확인하세요. 기본 리전이나 서비스 이름과 다르면 변경한 설정도 지정합니다.

```bash
export PROJECT_ID="${PROJECT_ID:?Set PROJECT_ID for the service you intend to inspect}"
export SERVICE="${SERVICE:-multiminesweeper}"
export REGION="${REGION:-asia-northeast3}"
./mms-cloudrun.sh project
git status --short
git rev-parse HEAD
./mms-cloudrun.sh status
```

대상 프로젝트, Cloud Run 서비스 이름(기본 `multiminesweeper`)과 공개 호스트(기본 `multiminesweeper.cloud.run`)를 확인합니다. 서비스 조회에 실패하면 [인증 진단](credentials.kr.md#첫-오류로-범위-좁히기)을 참고하세요. 조회가 실패했다는 사실만으로 실제 업데이트의 반영 여부는 판단할 수 없습니다.

## 트래픽을 받는 리비전 조회

**조회 전용입니다.** 릴리스 전후 같은 셸에서 실행하세요. 첫 번째 JSON 객체는 설정과 마지막으로 보고된 트래픽을 비교합니다. 그다음부터는 일반 트래픽 비율이 양수인 리비전마다 한 객체씩 출력합니다. 환경 변수 값, 상태 메시지, URL과 컨테이너 인수는 출력에서 제외합니다. 운영 정보를 다룰 때는 셸 명령 추적을 꺼 두세요.

```bash
(
  set -euo pipefail
  : "${PROJECT_ID:?}" "${SERVICE:?}" "${REGION:?}"
  target=(--project="$PROJECT_ID" --region="$REGION")
  state="$(gcloud run services describe "$SERVICE" "${target[@]}" \
    --format='json(metadata.generation,spec.traffic,status.observedGeneration,status.conditions,status.latestCreatedRevisionName,status.latestReadyRevisionName,status.traffic)')"
  jq '{
    generation: .metadata.generation,
    observed: .status.observedGeneration,
    ready: [.status.conditions[]? | select(.type == "Ready") | .status][0],
    created: .status.latestCreatedRevisionName,
    readyRevision: .status.latestReadyRevisionName,
    desired: [.spec.traffic[]? | {revisionName,latestRevision,percent,tag}],
    resolved: [.status.traffic[]? | {revisionName,latestRevision,percent,tag}]
  }' <<< "$state"
  revisions="$(jq -er '
    .status as $s |
    [$s.traffic[]? | select(.percent > 0) |
      .revisionName // (if .latestRevision then $s.latestReadyRevisionName else null end)
      // error("unresolved serving revision")] | unique[]' <<< "$state")"
  while IFS= read -r revision; do
    gcloud run revisions describe "$revision" "${target[@]}" \
      --format='json(metadata.name,metadata.creationTimestamp,status.imageDigest,status.conditions)' |
      jq -e '{
        revision: .metadata.name,
        created: .metadata.creationTimestamp,
        ready: [.status.conditions[]? | select(.type == "Ready") | .status][0],
        digest: .status.imageDigest
      }'
  done <<< "$revisions"
)
```

[Cloud Run 서비스 상태](https://docs.cloud.google.com/run/docs/reference/rest/v1/namespaces.services)와 [리비전 상태](https://docs.cloud.google.com/run/docs/reference/rest/v1/namespaces.revisions) 정의에 따라 필드를 함께 확인하세요.

| 필드 | 해석 |
| --- | --- |
| `generation`과 `observed` | 첫 값은 반영을 요청한 설정의 세대입니다. 컨트롤러가 같은 세대를 보고할 때까지 기다리세요. 관측값이 없거나 오래되었으면 완료를 판단할 수 없습니다. |
| `ready` | `Ready` 조건을 봅니다. 미확정이거나 빠졌다면 기다립니다. 거짓이면 복구를 결정하기 전에 문제가 난 리비전과 로그를 확인합니다. |
| `created`와 `readyRevision` | 가장 최근에 만든 리비전과 준비 완료에 도달한 최신 리비전을 비교합니다. 새 리비전 생성에 문제가 있어도 이전 리비전이 계속 응답할 수 있습니다. |
| `desired`와 `resolved` | 고정 리비전 이름, `latestRevision`, 비율과 태그를 확인합니다. 비율이 0이어도 태그를 통해 리비전에 직접 접근할 수 있습니다. 이 보고서는 일반 서비스 트래픽을 따라갑니다. |
| `digest` | `sha256:…` 뒷부분을 선택한 빌드와 비교합니다. 다이제스트나 리비전 이름이 빠졌거나, 실제 대상이 비었거나, 명령이 실패해 일부 값만 받았다면 확인이 더 필요합니다. |

### 예제

배포로 리비전 C가 만들어졌습니다. 같은 서비스를 다시 배포하기 전에 다음 세 상황을 구분하세요.

| 최근 생성 / 최근 준비 완료 | 실제 일반 트래픽 | 다음 조치 |
| --- | --- | --- |
| C / B | A 100% | C의 준비 상태, 시작 설정, 상태 확인과 로그를 봅니다. A가 응답해도 C를 확인한 것은 아닙니다. |
| C / C | A 100%, C는 태그만 있고 0% | 이전 복구로 A에 고정됐는지 봅니다. C에 태그가 있다면 그 주소로 C를 별도 확인할 수 있습니다. |
| C / C | A 85%, C 15% | 두 다이제스트와 클라이언트 버전을 확인합니다. C 비율을 올리기 전에 양방향 호환성을 점검하세요. |

[트래픽 배분](https://docs.cloud.google.com/run/docs/rollouts-rollbacks-traffic-migration)은 이후 배포에서도 유지될 수 있습니다. 스크립트가 [이미 사용 중인 이미지](commands.kr.md#중복-경고)라고 경고해도 배포는 계속됩니다. 변경 후 일반 트래픽이 어디로 가는지는 최종 트래픽 보고서에서 확인하세요. 전환 중에는 기존 요청이 이전 리비전에서 계속 처리되고 있을 수 있습니다.

## 게임 검증

1. 아래 명령으로 기본 서비스 URL을 확인합니다. 도메인을 설정하고 검증했다면 `./mms-cloudrun.sh check-domain`도 실행합니다. [HTTP 점검 네 가지](commands.kr.md#http-점검)는 게임 쿠키를 보내지 않습니다. URL 조회에는 Cloud CLI 인증을 사용합니다. 로그인하지 않고 프로필을 조회할 때 401이 나와야 합니다.
2. 새 테스트 프로필로 열고 세션의 회원가입 정책, 난이도와 클라이언트 버전을 확인합니다. 진입 모듈과 CSS가 열리는지도 봅니다. 오래된 탭은 [여러 리비전이 응답하는 경우](../architecture/assets.kr.md#여러-리비전이-응답하는-경우)와 비교합니다. 모듈이 없으면 404가 날 수 있습니다. 이전 디렉터리로 요청해도 응답 서버의 파일이 `no-store`로 올 수 있습니다.
3. 테스트가 허용된 출처에서 게스트 연습에 들어갔다 나옵니다. 멀티플레이를 확인할 때는 테스트 환경에서 분리된 사용자를 쓰세요. 대기방 자리, 3초 카운트다운, 개인 표시 한 개와 재접속을 확인합니다. 공개 서비스의 매칭에는 실제 사용자가 참여할 수 있습니다.
4. 메시지와 제재는 [로컬 통합 실습](../api/integration.kr.md)을 이용하세요. 실제 전체 공지나 제재를 실행하지 않고도 스트림 형식과 재연결을 확인할 수 있습니다. 연결 종료 원인을 파악할 때는 [Cloud Run의 WebSocket 요청 제한 시간](https://docs.cloud.google.com/run/docs/triggering/websockets)을 고려하세요.
5. 문제가 계속되면 마지막으로 정상인 단계를 찾습니다. [저장소 읽기 점검](configuration.kr.md#상태-점검)을 통과해도 Google 동의, 쓰기, 실제 대전, 스트리밍, DNS와 클라이언트 호환성은 따로 확인해야 합니다.

```bash
./mms-cloudrun.sh status
./mms-cloudrun.sh check
```

## 복구 후보 확인

잘못된 쓰기가 있었다면 [백업과 데이터 복구](recovery.kr.md)도 확인하세요. 트래픽을 검증된 리비전으로 돌려도 문제가 된 기록은 그대로 남을 수 있습니다.

**조회 전용입니다.** 릴리스 기록에서 이 서비스의 검증된 이전 리비전을 고르세요. 현재 셸에서 `ROLLBACK_REVISION`에 전체 이름을 설정합니다. 아래 첫 번째 조회는 이름 목록에서 정확히 일치하는 항목을 찾습니다. 두 번째는 해당 리비전의 세대, 준비 상태와 이미지 다이제스트를 확인합니다.

```bash
(
  set -euo pipefail
  : "${PROJECT_ID:?}" "${SERVICE:?}" "${REGION:?}" "${ROLLBACK_REVISION:?}"
  target=(--project="$PROJECT_ID" --region="$REGION")
  gcloud run revisions list --service="$SERVICE" "${target[@]}" --format='value(metadata.name)' |
    grep -Fx -- "$ROLLBACK_REVISION"
  gcloud run revisions describe "$ROLLBACK_REVISION" "${target[@]}" \
    --format='json(metadata.name,metadata.generation,status.observedGeneration,status.conditions,status.imageDigest)' |
    jq -e '{
      revision: .metadata.name,
      generation: .metadata.generation,
      observed: .status.observedGeneration,
      ready: [.status.conditions[]? | select(.type == "Ready") | .status][0],
      digest: .status.imageDigest
    }'
)
```

이 리비전으로 트래픽을 돌리기 전에 다음을 점검하세요.

- 기록해 둔 정상 빌드의 다이제스트와 비교합니다. 해당 릴리스에서 사용한 실행 계정, Firestore 데이터베이스와 접근 권한, 보안 비밀의 현재 사용 가능 여부와 OAuth 설정을 봅니다. Cloud Run의 [롤백 절차](https://docs.cloud.google.com/run/docs/rollouts-rollbacks-traffic-migration)에서는 배포 상태 검사나 이 의존성 검사를 다시 수행하지 않습니다.
- [저장 데이터 호환성](../architecture/storage.kr.md#기존-데이터-호환성)을 확인합니다. 새 버전에서 예전 데이터를 읽었다면 한 방향만 검증한 것입니다. 이미 새 버전이 쓴 레코드를 이전 실행 파일도 처리할 수 있어야 합니다. 게임방 인코딩, 업적 수령, 지갑 거래와 유효한 제재 기록을 검토하세요.
- 트래픽을 바꿔도 저장된 데이터, 전달된 메시지, 지급된 코인, 공통 IAM 권한과 게시한 이미지는 유지됩니다. 코드 롤백에 맞춰 선물을 다시 보내거나 DB를 복원하지 마세요. 재시도 여부는 [응답 유실 점검](../api/errors.kr.md#응답을-받지-못했을-때) 후 별도로 판단합니다.
- 기존에 트래픽이 나뉘어 있었다면 기록한 배분이 필요합니다. 한 리비전에 100%를 보내면 그 배분을 대체합니다. 다른 릴리스 담당자와 조정한 뒤 변경하세요.

## 트래픽 변경 — 리비전 하나에 고정

**검증한 리비전으로 모든 일반 요청을 보낼 때만** 사용하세요. 후보 조회에 실패했거나 설정 호환성에 문제가 있거나 대상을 확신할 수 없으면 조회 단계에서 멈춥니다. 운영 서비스를 지정하면 실제 운영 트래픽이 바뀝니다.

```bash
(
  set -euo pipefail
  : "${PROJECT_ID:?}" "${SERVICE:?}" "${REGION:?}" "${ROLLBACK_REVISION:?}"
  [[ "$ROLLBACK_REVISION" =~ ^[a-z]([a-z0-9-]*[a-z0-9])?$ ]] || exit 1
  gcloud run services update-traffic "$SERVICE" --project="$PROJECT_ID" --region="$REGION" \
    --to-revisions="$ROLLBACK_REVISION=100"
  ./mms-cloudrun.sh status
)
```

[서비스 트래픽 조회](#트래픽을-받는-리비전-조회)와 [게임 검증](#게임-검증)을 다시 진행하세요. 롤백에 성공해도 `latestReadyRevisionName`은 다른 빌드를 가리킬 수 있습니다. 대체할 버전을 검증할 때까지 고정을 유지하세요.

## 트래픽 변경 — 최신 리비전 따라가기

**원하는 수정 빌드가 최근 준비 완료된 리비전이고 앞으로도 매번 새 배포로 일반 트래픽 전체를 자동 전환할 경우에만** 따로 실행합니다. 롤백 직후 실행하면 같은 문제가 재발할 수 있습니다. 의도적으로 여러 대상에 나누거나 다른 리비전에 고정하려면 [트래픽 명령 설명](https://docs.cloud.google.com/sdk/gcloud/reference/run/services/update-traffic)에서 승인한 배분을 지정하는 방법을 확인하세요.

```bash
(
  set -euo pipefail
  : "${PROJECT_ID:?}" "${SERVICE:?}" "${REGION:?}"
  gcloud run services update-traffic "$SERVICE" --project="$PROJECT_ID" --region="$REGION" --to-latest
  ./mms-cloudrun.sh status
)
```

실제 트래픽과 게임을 다시 확인합니다. 시각, 확인한 리비전과 비율, 다이제스트, 클라이언트 버전과 남은 증상을 기록하세요. 어느 변경이든 도중에 터미널이 끊어지면 반복하기 전에 트래픽부터 조회합니다. 빌드나 배포가 여전히 필요한지는 [스크립트가 이미 반영한 변경](commands.kr.md#실패-시-남는-변경)을 검토한 뒤 결정하세요.
