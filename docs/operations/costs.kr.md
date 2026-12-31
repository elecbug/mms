# 이용자에 비해 Cloud Run 요금이 높을 때

[배포](../cloud-run.kr.md) · [English](costs.md) · **한국어** · [트래픽을 받는 리비전](rollout.kr.md) · [알림 조회](../api/notifications.kr.md) · [장시간 연결 실습](connections.kr.md)

한 명이 로비를 열어도 요청이 오래 유지될 수 있습니다. [요청 기반 과금](https://docs.cloud.google.com/run/docs/configuring/billing-settings)에서 최소 인스턴스 수가 0이면 작업이 끝난 뒤 인스턴스가 0개까지 줄어들 수 있습니다. 요청을 처리하는 인스턴스는 그 요청이 끝날 때까지 활성 상태입니다. 접속자 수와 요청 지속 시간을 함께 확인하세요.

## 과금 대상 확인

1. 프로젝트, 리전, 서비스, 시간대와 집계가 끝난 기간을 정합니다. 날짜별로 같은 시간대를 비교하세요. [결제 보고서](https://docs.cloud.google.com/billing/docs/how-to/reports)에서 서비스와 SKU별로 Cloud Run 컴퓨팅·요청, 빌드, 이미지, 네트워크와 Firestore 비용을 나눕니다. 청구액 대조 시 크레딧, 할인, 무료 사용량과 세금을 확인합니다.
2. [트래픽을 받는 모든 리비전](rollout.kr.md)의 CPU 과금 방식, 최소 인스턴스, CPU, 메모리, 동시 요청 수와 제한 시간을 확인합니다. [스크립트의 전체 배포](commands.kr.md#전체-배포)는 `--cpu-throttling`, CPU 1개, 512 MiB, 인스턴스 최소 0개와 최대 3개, 동시 요청 80개, 제한 시간 3,600초를 지정합니다. 소스 또는 이미지만 교체하면 기존 과금 방식을 유지합니다.
3. 측정항목 탐색기에서 `cloud_run_revision`을 서비스와 리전으로 필터링합니다. [Cloud Run 측정항목](https://docs.cloud.google.com/monitoring/api/metrics_gcp_p_z)의 구간별 증가량을 전체 기간과 리비전에 걸쳐 합산합니다. 아래 단위를 유지하세요. 초당 변화율 그래프를 사용하면 먼저 시간에 대해 적분해야 합니다.
4. 같은 서비스의 [요청 로그](https://docs.cloud.google.com/run/docs/logging)를 확인합니다. 아직 끝나지 않은 요청, 수집 지연, 로그 제외 설정을 고려하세요. 분석 시작 65분 전부터 시작한 요청을 포함하고 대상 기간과 겹치는 부분만 계산합니다. 원본 로그 내보내기를 피하고 URL, 식별자, 쿠키와 메시지 내용을 공유하지 마세요.

| `run.googleapis.com/` 아래 측정항목 | 비교 대상 |
| --- | --- |
| `container/billable_instance_time` | 과금 인스턴스 초입니다. 3,600으로 나누면 인스턴스 시간입니다. 여러 인스턴스가 동시에 동작하면 실제 경과 시간보다 클 수 있습니다. |
| `container/cpu/allocation_time` | 할당한 vCPU 초입니다. CPU 사용률만 보면 대기 시간이 드러나지 않습니다. |
| `container/memory/allocation_time` | 할당한 GiB 초입니다. 리비전별 메모리 설정이 같아도 실측값을 사용합니다. |
| `request_count` | 리비전과 응답 상태별 요청 수입니다. 요청 시간과 함께 해석합니다. |

대략적인 정가를 구하려면 해당 리전, 과금 방식, 날짜와 통화에 맞는 CPU와 메모리 단가를 각각 총 할당량에 곱한 뒤 더하고 일수로 나눕니다. [Cloud Run 가격](https://cloud.google.com/run/pricing)과 [SKU 목록](https://docs.cloud.google.com/billing/docs/reference/rest/v1/services.skus/list)에서 단가를 확인합니다. 이 계산에는 CPU와 메모리 할당 비용만 포함됩니다.

## 오래 유지된 요청 찾기

로그 탐색기에서 기간을 선택하고 필요하면 아래 리소스 라벨 두 개를 환경에 맞게 바꿉니다. 이 필터는 구버전 브라우저의 알림 구독을 찾습니다.

```text
resource.type="cloud_run_revision"
resource.labels.service_name="multiminesweeper"
resource.labels.location="asia-northeast3"
log_id("run.googleapis.com/requests")
httpRequest.requestUrl=~"^https?://[^/]+/api/(inbox|announcements|restrictions)/events([?]|$)"
```

- `httpRequest.latency`가 서비스 제한 시간 근처에 몰리는지 봅니다. 마지막 줄의 경로를 `/ws`, `/api/notifications`, `/api/presence`로 각각 바꿔 확인합니다. 로비 조회와 게임 연결은 목적이 다릅니다.
- 인스턴스마다 `timestamp`를 요청 시작 시각으로 두고 지속 시간을 더해 종료 시각을 구합니다. **같은 인스턴스 안에서** 겹친 구간을 합친 뒤 전체 인스턴스의 값을 더합니다. 한 인스턴스에서 60분짜리 요청 두 개가 10분 간격으로 시작하면 70분입니다. 별도 인스턴스에서 실행되면 합계는 120분입니다.
- 합친 알림 구간과 게임 구간이 겹치는지 확인합니다. 추가로 서비스 어디에서든 게임 연결이 있거나 직전 90초 이내에 [접속 신호](../architecture/presence.kr.md)가 있었던 구간을 제외합니다. 긴 구간이 남으면 사용자가 화면을 떠난 뒤에도 작업이 계속됐을 가능성이 있습니다. 접속 신호가 없어도 연결 종료를 단정할 수는 없습니다.
- 과금 시간과 비교합니다. 시작 시간, 과금 단위 올림, 누락된 로그와 다른 트래픽 때문에 차이가 생깁니다. 겹친 비율은 비용 원인을 좁히는 단서입니다. 실제 절감액은 변경 후 측정해야 합니다.

## 바뀐 동작

[Cloud Run 문서](https://docs.cloud.google.com/run/docs/troubleshooting)에 따르면 HTTP/1.1 연결 종료가 컨테이너에 전달되지 않을 수 있습니다. 구버전 브라우저가 숨겨질 때 스트림을 닫아도 서버는 제한 시간까지 연결 유지 신호를 보낼 수 있었습니다. 이제 Cloud Run 모드에서 서버가 구버전 구독 세 종류를 각각 **30초** 뒤에 종료합니다. 구버전 탭이 계속 재연결할 수 있으니 로비에서 새로고침하세요.

현재 브라우저는 한 번에 짧은 JSON 요청 하나를 보냅니다. 화면이 보일 때는 4초 간격으로 확인하고 포인터나 키보드 입력이 2분 동안 없으면 15초 간격으로 바뀝니다. 화면을 숨기면 멈추고 돌아오면 새 조회를 시작합니다. [게임 WebSocket](https://docs.cloud.google.com/run/docs/triggering/websockets), 채팅과 재연결 주기는 그대로입니다. 30초마다 보내는 [접속 신호](../architecture/presence.kr.md)는 예정 시각부터 4초 안에 알림 조회가 있으면 해당 요청에 같이 보냅니다. 조회가 누락되는 경우에 대비해 별도 타이머를 둡니다.

| 탭 하나의 상태가 유지될 때 | 시간당 예상 조회 | 변화가 없는 회원의 시간당 문서 읽기 |
| --- | ---: | ---: |
| 계속 활동 | 900 | 4,500 |
| 이미 유휴 상태 | 240 | 1,200 |
| 계속 숨김 | 0 | 0 |

지연, 재시도, 첫 조회와 별도 작업을 제외한 예상치입니다. [변화가 없는 회원 조회](../architecture/notifications.kr.md#화면이-보일-때-확인)는 문서 5개를 읽습니다. 서버가 경로를 처음 찾을 때는 저장소와 두 번 통신하고 경로를 기억하는 동안은 한 번만 통신합니다. 방문자는 보통 1개, 게스트는 2개를 읽습니다. 컴퓨팅 시간과 함께 [Firestore 읽기 요금](https://firebase.google.com/docs/firestore/pricing), 요청 수와 응답 시간도 비교하세요.

**알림 전달 시 주의점**이 있습니다. 배너나 권한 변경은 다음 조회가 성공한 뒤 화면에 나타날 수 있습니다. 그 전에 화면을 떠나면 접속자 전용 실시간 공지를 놓칠 수 있습니다. 점검 안내는 여러 번 조회할 수 있게 여유를 두고 [마감이 있는 공지](../architecture/notifications.kr.md#점검-공지-예제)를 사용하세요. 비접속 회원에게도 전할 내용은 기본 공지를 사용합니다. 서버는 각 요청에서 계속 권한을 확인합니다.

## 릴리스 검증

- 먼저 트래픽을 받는 리비전과 브라우저 파일 버전을 확인합니다. 새 브라우저가 이전 리비전으로 요청을 보내면 `POST /api/notifications`에서 404를 받을 수 있습니다. 결과를 해석하기 전에 트래픽 분할과 [릴리스 지침](rollout.kr.md)을 확인합니다.
- 브라우저 네트워크 도구에서 JSON 응답이 끝나는지, 숨기면 멈추는지, 복귀 시 즉시 조회하는지 확인합니다. 게임 중에는 `/ws`가 계속 열려 있을 수 있습니다. 선물, 공지 삭제와 제재 변경을 시험합니다.
- 구버전 요청이 끝난 뒤 같은 조건의 기간을 골라 장시간 구독, 과금 인스턴스 초, 할당량, 요청 오류와 Firestore 읽기를 비교합니다. 긴 구간이 남아 있다면 리소스 한도나 게임 제한 시간을 바꾸기 전에 실제 요청 경로와 처리한 리비전을 확인합니다.
