# 백업과 데이터 복구

[전체 문서](../README.kr.md) · [English](recovery.md) · **한국어** · [저장 구조](../architecture/storage.kr.md) · [서버 설정](configuration.kr.md) · [트래픽 복구](rollout.kr.md)

어떤 데이터가 있어야 하는지부터 확인하세요. 경로가 잘못되면 정상 동작하는 빈 데이터베이스가 새로 설치한 서비스처럼 보일 수 있습니다. 앱 리비전을 되돌려도 저장된 데이터는 그대로일 수 있습니다. 과거 시점의 백업을 복원하면 그 뒤에 정상적으로 처리된 변경도 사라질 수 있습니다.

[방법 선택](#방법-선택) · [파일 복구 실습](#파일-복구-실습) · [Firestore 조회](#firestore-복구-수단-조회) · [복구 후보](#복구-후보-점검) · [서비스 재개](#서비스-재개-전)

## 방법 선택

| 관찰한 현상 | 먼저 확인할 내용 | 다음 판단 |
| --- | --- | --- |
| 한 브라우저의 로그인만 풀림 | [세션과 쿠키](../api/http.kr.md#쿠키), 브라우저 프로필, 접속 출처와 최근 비밀번호 변경 | 평소 로그인 방법으로 새 세션을 확인합니다. 특정 탭의 문제라면 DB 변경을 피하세요. |
| 실행 방법을 바꾼 뒤 계정이 사라진 것처럼 보임 | 실제 저장소 종류, 작업 디렉터리, 파일 절대 경로나 볼륨, 프로젝트와 DB ID | [설정을 읽는 순서](configuration.kr.md#설정을-읽는-순서)를 대조하세요. 잘못된 위치에 쓰기가 계속된다면 먼저 중지하고 변경 내역을 대조합니다. |
| 릴리스에 클라이언트 또는 게임 오류가 있음 | [실제 서비스 리비전과 웹 자산](rollout.kr.md#변경-전-상태-기록), 저장 데이터를 읽는 코드 | 호환되는 앱 버전으로 되돌릴 수 있는지 검토합니다. 배포한 버전이 이미 저장 데이터를 바꿨는지도 확인하세요. |
| 잘못된 쓰기나 삭제를 확인함 | UTC 기준 최초 영향 시각과 마지막 정상 시각, 범위와 이후의 정상 쓰기 | 대조할 현재 원본을 확보합니다. 별도 환경에서 복구 후보를 점검하세요. |

원본 식별자, 저장소 종류, 릴리스 리비전, 환경, 관찰 시각과 기대하는 결과를 기록하세요. 운영 담당자와 목표 복구 시점, 허용 가능한 복구 시간을 확인합니다. 계정 문서, 개인 메시지, 로그인 정보와 백업 원본은 이슈, Git, 화면 캡처, 이미지 빌드와 공개 테스트 서버에 넣지 마세요. 복사본에도 [읽을 수 있는 이름과 인증 레코드](../architecture/storage.kr.md#계정-문서에서-확인할-수-있는-값)가 들어갈 수 있습니다.

## 파일 복구 실습

유닉스 계열 개발 환경에서 Python 3.10 이상과 로컬에 준비한 [Go 도구와 의존성](../testing.kr.md#테스트-명령), 루프백 접근 권한을 사용합니다. [실습 코드](../../tests/file_recovery.py)는 **파일 경로, 로그인이나 서버 주소를 인수로 받지 않습니다**. 모듈 다운로드를 끄고 현재 작업 사본을 빌드해 전용 임시 디렉터리에서 바이너리를 시작합니다. 각 프로세스에는 실습용 설정만 전달하며 저장소 루트와 작업 디렉터리를 분리합니다. 작업 사본의 일반 `var/mms.db`와 `.env`를 열지 않습니다.

```bash
python3 tests/file_recovery.py
```

프로세스 여섯 개를 같은 루프백 주소에서 차례로 실행합니다. 가상 브라우저 세 개의 쿠키는 각자 메모리에만 보관합니다. SIGTERM을 보내고 정상적으로 종료될 때까지 기다린 후 파일을 복사하거나 같은 경로를 다시 엽니다. 서버는 작업할 파일만 엽니다. 보관용 스냅샷은 실습 마지막에 바이트를 다시 대조한 뒤 임시 디렉터리와 함께 정리합니다.

| 실행 순서 | 데이터베이스 | [세션 조회](../api/http.kr.md#get-apiauthsession)로 확인할 결과 |
| ---: | --- | --- |
| 1 | 원본 | `EarlyCat`을 만들고 세션을 확인합니다. 종료 후 스냅샷을 만들고 전체 바이트를 대조합니다. |
| 2 | 원본 | `EarlyCat`이 그대로 있습니다. 스냅샷 이후에 `LateCat`을 만듭니다. |
| 3 | 비어 있는 새 경로 | `/healthz`가 성공합니다. 기존 쿠키 두 개 모두 게스트로 인식되지 않습니다. |
| 4 | 스냅샷의 새 작업 복사본 | `EarlyCat`만 있습니다. 여기에 `CopyCat`을 만듭니다. |
| 5 | 작업 복사본 다시 열기 | `EarlyCat`과 `CopyCat`이 인식됩니다. `LateCat`은 없습니다. |
| 6 | 원본 다시 열기 | `EarlyCat`과 `LateCat`이 인식됩니다. `CopyCat`은 없습니다. 보관용 스냅샷의 바이트는 처음과 같습니다. |

끝에 `PASS` 네 줄이 나오고 종료 코드가 0이어야 합니다. 가상의 레코드로 서버 종료 후 파일 복사, 세션 확인, 독립적인 쓰기와 재시작을 확인합니다. 기존 파일을 검사하거나 전체 컬렉션의 정합성을 검증하는 작업은 포함하지 않습니다.

### 서버를 멈추고 복사할 때

1. 종료 전 앱의 작업 디렉터리와 원본 파일 절대 경로를 확인합니다. [파일 어댑터](../../internal/storage/file.go)는 없는 상위 디렉터리를 만들고 지정한 파일이 없으면 새로 초기화할 수 있습니다. 직접 실행할 때 기본 경로는 `var/mms.db`입니다. [Compose](packaging.kr.md#로컬-컨테이너)는 보통 `/app/var`에 볼륨을 연결하고 `/app/var/mms.db`를 씁니다. 실제 마운트와 프로젝트를 확인하세요.
2. 쓰기를 중단할 시간을 조율하고 서버 프로세스가 종료될 때까지 기다립니다. 예상한 원본이 이미 존재하고 비어 있지 않은지 확인한 뒤 원본을 그대로 보존합니다. 파일이 없다면 서버를 시작하기 전에 경로와 작업 디렉터리, 마운트를 확인하세요.
3. 서버가 닫은 파일을 접근이 제한된 새 위치로 복사합니다. 열기 전에 복사본 전체를 대조하고 시점과 원본 리비전을 기록합니다. 검증한 스냅샷은 분리 보관하고 테스트용 쓰기 가능 복사본을 별도로 만드세요. 쓰기가 계속되는 파일을 단순 복사하는 상황은 이 절차의 범위 밖입니다.
4. 외부 트래픽을 받지 않는 환경에서 명시적인 설정으로 **작업 복사본**에 호환되는 서버 한 개를 연결합니다. 일반 계정의 읽기 동작도 [과거 데이터 이전](../architecture/storage.kr.md#이전-버전의-레코드)을 일으킬 수 있습니다. 보관용 스냅샷에서 마이그레이션을 실행하지 마세요.
5. 저장 위치를 변경하기 전에 대표 데이터와 만료 기한을 확인합니다. [상태 점검](configuration.kr.md#상태-점검)은 확인용 문서가 없어도 저장소 작업에 성공하면 통과합니다. 복원된 내용이 예상과 다르면 테스트 서버를 중지하고 새 복사본으로 다시 확인하세요.

로컬 파일과 Compose 볼륨은 위치가 다를 수 있고 Firestore는 저장 형식도 다릅니다. `MMS_DB_BACKEND`를 바꿔도 데이터는 이전되지 않습니다. 이 앱을 Cloud Run에서 실행할 때는 [Firestore가 필수](../../cmd/server/config.go)입니다.

## Firestore 복구 수단 조회

[배포 스크립트](../../mms-cloudrun.sh)는 `setup`에서 DB 생성, 권한 부여와 TTL 정책 설정을 요청할 수 있습니다. 백업 일정 생성과 시점 복구 활성화는 포함하지 않습니다. 레지스트리 이미지에는 서버와 클라이언트 자산이 있고, 계정과 방 데이터는 설정한 DB에 저장됩니다.

**클라우드 읽기 전용 명령입니다.** Bash, `jq`와 메타데이터 조회 권한으로 인증한 gcloud CLI를 사용합니다. 확인한 프로젝트 ID를 `PROJECT_ID`에 넣으세요. 원본 이름이 `mms-game`과 다르면 `MMS_FIRESTORE_DATABASE`도 설정합니다. 먼저 서비스 중인 리비전과 대조하세요. 이 명령은 원본 DB가 아직 있다고 가정합니다. [DB](https://docs.cloud.google.com/sdk/gcloud/reference/firestore/databases/describe), [백업 일정](https://docs.cloud.google.com/sdk/gcloud/reference/firestore/backups/schedules/list), [해당 위치의 백업](https://docs.cloud.google.com/sdk/gcloud/reference/firestore/backups/list)과 [TTL 정책](https://docs.cloud.google.com/sdk/gcloud/reference/firestore/fields/ttls/list)의 메타데이터를 조회합니다. 앱 문서는 요청하지 않습니다.

```bash
(
  set -euo pipefail
  project="${PROJECT_ID:?Set PROJECT_ID for the source project}"
  db="${MMS_FIRESTORE_DATABASE:-mms-game}"
  info="$(gcloud firestore databases describe --project="$project" --database="$db" \
    --format='json(name,uid,type,locationId,pointInTimeRecoveryEnablement,earliestVersionTime,versionRetentionPeriod)')"
  jq . <<<"$info"
  source="$(jq -er '.name | strings | select(length > 0)' <<<"$info")"
  uid="$(jq -er '.uid | strings | select(length > 0)' <<<"$info")"
  location="$(jq -er '.locationId | strings | select(length > 0)' <<<"$info")"
  gcloud firestore backups schedules list --project="$project" --database="$db" \
    --format='json(name,retention,dailyRecurrence,weeklyRecurrence)'
  gcloud firestore backups list --project="$project" --location="$location" --format=json |
    jq --arg name "$source" --arg uid "$uid" \
      '[.[] | select(.database == $name) |
        {name, state, snapshotTime, expireTime, sameDatabase: (.databaseUid == $uid)}]'
  gcloud firestore fields ttls list --project="$project" --database="$db" \
    --format='json(name,ttlConfig.state)'
)
```

네 출력을 순서대로 확인합니다.

1. [DB 리소스](https://docs.cloud.google.com/firestore/docs/reference/rest/v1/projects.databases)의 `name`, `uid`, `type`과 `locationId`를 대조합니다. 데이터베이스 위치는 Cloud Run 리전과 다를 수 있습니다. 과거 시점을 사용할 때는 계속 변하는 `earliestVersionTime`을 실행 직전에 다시 확인하세요.
2. [백업 일정](https://docs.cloud.google.com/firestore/docs/reference/rest/v1/projects.databases.backupSchedules)의 주기와 보관 기간을 확인합니다. 일정이 있어도 백업이 실제로 완료됐는지는 따로 확인해야 합니다.
3. 예제는 원본 리소스 이름으로 목록을 거르고 [백업 메타데이터](https://docs.cloud.google.com/firestore/docs/reference/rest/v1/projects.locations.backups)의 시스템 식별자를 대조해 `sameDatabase`를 계산합니다. 현재 DB의 복구 후보라면 이 값이 `true`이고 상태가 `READY`이며 `snapshotTime`이 적절하고 `expireTime`이 아직 남아 있는지 확인하세요. 거짓이면 같은 이름을 썼던 예전 DB일 수 있습니다. 어느 DB의 백업인지 따로 확인하세요.
4. `expiresAt`과 정책 상태를 [TTL 대상 컬렉션 그룹 아홉 개](../architecture/storage.kr.md#서로-다른-세-가지-기한)와 대조합니다. 복구 대상의 정책도 기록하세요. 정상 조회된 빈 목록과 권한 오류를 구별하세요. 이 스크립트는 오류가 나면 중단합니다.

원본이 이미 삭제됐다면 첫 명령이 실패합니다. 운영 기록에서 마지막으로 확인한 DB ID, UID와 위치를 찾으세요. 그 위치로 [백업 목록 조회 명령](https://docs.cloud.google.com/sdk/gcloud/reference/firestore/backups/list)을 실행하고 원본 정보를 확인한 뒤 후보를 검토합니다. `setup`을 진단용으로 쓰면 없는 이름에 빈 DB를 만들 수 있습니다.

### 복구 시점 선택

| 선택지 | 확인 사항 |
| --- | --- |
| [예약 백업](https://docs.cloud.google.com/firestore/native/docs/backups) | 사고 전에 완료된 백업을 고릅니다. [복원](https://docs.cloud.google.com/sdk/gcloud/reference/firestore/databases/restore)은 백업 위치에 별도 DB를 만듭니다. 백업에는 데이터와 색인 구성이 포함됩니다. 제외되는 TTL 정책과 사용 중인 Firebase 보안 규칙은 별도로 확인하세요. |
| [과거 버전](https://docs.cloud.google.com/firestore/native/docs/pitr) | 먼저 실제로 조회 가능한 시간 범위를 봅니다. 시점 복구를 켜면 보존 이력이 최대 7일까지 늘어날 수 있습니다. 지금 활성화해도 이미 사라진 과거 이력이 생기지는 않습니다. |
| [시각을 지정한 복제](https://docs.cloud.google.com/sdk/gcloud/reference/firestore/databases/clone) | 조회 가능한 범위에서 초와 소수 초가 0인 과거 UTC 시각을 선택합니다. 한 시간보다 오래된 시점은 원본에 시점 복구가 활성화돼 있어야 합니다. 복제본은 원본과 같은 위치에 만들어집니다. |

예를 들어 최초 오류 쓰기가 **UTC 12시 07분 24초**라면 그날 **12시 07분 00초**가 앞선 후보입니다. 아직 조회할 수 있는 시각인지, 더 이른 오류가 없었는지 확인하세요. **12시 07분 10초**에 정상적으로 지급한 보상과 이후의 계정 변경은 오류를 발견하기 전에 이뤄졌더라도 따로 대조해야 합니다. 전날 밤의 예약 백업을 고르면 검토할 구간이 더 길어집니다. 실제 작업에는 날짜와 UTC 오프셋을 포함한 절대 시각을 기록하세요.

복구 시 비용이 발생하는 리소스와 사용자 데이터 사본이 생길 수 있습니다. 복원이나 복제를 승인하기 전에 분리된 새 위치를 정하고 접근 범위와 정리 계획을 합의하세요. 앞의 조회 명령은 복원이나 복제를 실행하지 않습니다.

## 복구 후보 점검

연관된 레코드는 일관된 한 시점에서 대조하세요. 컬렉션 하나만 복사하면 정상적인 트랜잭션으로는 기록되지 않을 상태가 만들어질 수 있습니다. 격리된 환경과 관리 중인 테스트 계정을 쓰고, 보관용 원본과 선택한 스냅샷은 그대로 두세요.

| 영역 | 함께 확인할 내용 | 과거 복원 시 위험 |
| --- | --- | --- |
| [계정](../architecture/accounts.kr.md) | 인증 정보, 연동했다면 Google 소유권 레코드 두 개, 세션 키, 현재 권한 설정과 계정 삭제 내역 | 폐기한 세션, 예전 연동이나 삭제한 사용자가 돌아올 수 있습니다. 플레이어 접속을 허용하기 전에 접근 권한 변경 내역을 대조하세요. |
| [지갑과 전적](../architecture/progress.kr.md) | 승패, 정산 코인, 구매, 업적 수령, 수신자 보유품, 메시지와 선물 처리 기록 | 완료된 거래가 사라질 수 있습니다. [최초 처리 결과](../api/errors.kr.md#응답을-받지-못했을-때)를 확인하지 않고 재실행하면 두 번 지급할 수도 있습니다. |
| [제재](../architecture/moderation.kr.md) | 결정, 신고 목록, 대상자 안내, 제재와 해제, 삭제와 증거 보관 기한 | 해제된 제재가 돌아오거나 유효한 제재가 사라지고 이미 지운 증거가 다시 나타날 수 있습니다. 검토 중에는 접근을 제한하세요. |
| [공지](../architecture/notifications.kr.md) | 발송 내역, 삭제 표시, 회원별 진행 위치, 메시지함과 활성 마감 시각 | 철회한 공지나 확인한 팝업이 다시 보일 수 있습니다. 재접속 전에 점검 공지도 확인하세요. |
| [대전](../architecture/rooms.kr.md) | 방, 대기열 항목, 점수 규칙, 자리와 결과 영수증 | 저장된 시각은 실제 시간이 지나면 만료됩니다. 과거의 연결 표지만으로 현재 자리 유효성, 실제 소켓 연결이나 미정산 상태를 판단할 수 없습니다. |

## 서비스 재개 전

- 선택한 시점 이후의 정상 쓰기를 대조하세요. 미확정 결과와 검토 담당자, 감수할 수 있는 데이터 공백을 비공개 기록으로 남깁니다. 원래의 기한, 유효한 제재와 최근 삭제를 확인합니다. 백업 보관 중에도 만료 시각은 다가옵니다.
- Firestore에서는 DB ID와 서비스 계정 접근 권한을 명시적으로 확인합니다. 배포 스크립트의 [IAM 조건](../../mms-cloudrun.sh)에는 DB 경로가 들어갑니다. 기존 ID에 대한 권한으로 새 ID에 접근하지 못할 수 있습니다. 대상 DB의 TTL 정책, 색인 준비 상태, 사용하는 규칙과 백업 설정을 검토합니다.
- 분리된 인스턴스 한 개와 테스트 사용자로 점검합니다. [준비 상태](configuration.kr.md#상태-점검), 로그인, 알고 있는 프로필과 메시지함, 일회용 공개 대전, 재접속과 한 판의 정산을 확인합니다. 새 방은 빈 DB에서도 만들어지므로 반드시 **선택한 시점 이전**에 존재해야 하는 기록을 확인하세요.
- 활성 쓰기는 기준 저장소 한 곳으로 모으세요. 위치를 바꿀 때는 과거 리비전, 열려 있는 게임 소켓과 장시간 구독도 고려합니다. [트래픽 복구](rollout.kr.md#복구-후보-확인)를 하면 이전 저장소를 가리키는 리비전으로 요청이 돌아갈 수 있습니다.
- 실습과 실제 서비스 재개 결정은 분리합니다. 검증한 위치, 리비전, 복구 시각, 담당자, 한계와 임시 복사본을 정리하거나 보관할 계획을 기록합니다. 검증에 실패하면 후보를 격리 상태로 유지하세요.
