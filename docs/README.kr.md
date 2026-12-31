# MultiMinesweeper 문서

[프로젝트](../README.kr.md) · [English](README.md) · **한국어** · [플레이](guide.kr.md) · [API](api/README.kr.md) · [아키텍처](architecture/README.kr.md) · [배포](cloud-run.kr.md)

아래에서 하려는 일을 찾으세요. 로컬에서 처음 대전한다면 [바로 실행하기](../README.kr.md#바로-실행하기)를 따라 한 명당 브라우저 프로필 하나를 여세요. 코드를 바꾼다면 [개발 환경](development.kr.md)을 확인하고 [기능별 테스트](testing.kr.md#변경별-선택)를 고르세요.

[오프라인 문서와 검색](manual.kr.md) · `make docs-manual`로 두 언어가 담긴 로컬 문서 모음을 만들 수 있습니다.

[게임 플레이](#게임-플레이) · [클라이언트 연동](#클라이언트-연동) · [기능 추적](#기능-추적) · [서비스 운영](#서비스-운영) · [변경 검증](#변경-검증)

## 게임 플레이

| 하고 싶은 일 | 먼저 볼 내용 | 이어서 보기 |
| --- | --- | --- |
| 상대를 찾거나 빈자리 채우기 | [공개·비공개 대전과 연습](guide.kr.md#대전-찾기) | [AI와 시작](guide.kr.md#ai와-시작) |
| 한 손으로 조작하거나 큰 판 이동하기 | [탭, 밀기, 표시와 확대](guide.kr.md#보드와-조작) | [사운드 설정](guide.kr.md#사운드-설정) |
| 결과 이해하기 | [점수 계산](guide.kr.md#대전-점수)과 [코인 보상](guide.kr.md#대전-코인) | [내 전적](guide.kr.md#내-전적) |
| 고양이 꾸미기 | [고양이 아이템과 대전 특전](cosmetics.kr.md) | [상품 구매](guide.kr.md#코인-상점)와 [업적 수령](guide.kr.md#업적) |
| 다른 기기에서 로그인하기 | [계정 선택](guide.kr.md#계정과-데이터) | [로그인 수단 관리](guide.kr.md#로그인-수단-추가와-관리) |
| 문제 신고 또는 제재 확인 | [채팅 차단과 신고](guide.kr.md#채팅-차단과-신고) | [이용 제한 안내](guide.kr.md#이용-제한을-받은-경우) |

## 클라이언트 연동

[경로 목록](api/README.kr.md#http-목록)에서 권한을 확인하고 [스키마 가이드](api/contracts.kr.md)에서 예제 검증 방법을 찾으세요. 도구로 읽을 수 있는 명세는 HTTP용 [OpenAPI 3.1](api/openapi.yaml)과 게임 메시지용 [JSON Schema 2020-12](api/websocket.schema.json)입니다.

`make docs-protocol`로 [전체 프로토콜을 로컬에서 검증](api/integration.kr.md)할 수 있습니다.

| 단계 | 읽을 내용 | 다음 단계 전 확인 |
| --- | --- | --- |
| 초기 정보 조회 | [HTTP, 세션과 접속자 수](api/http.kr.md) | 출처, 쿠키, 세션 표시값, 클라이언트 버전과 현재 규칙 |
| 인증 | [게스트, Google, 비밀번호 처리](api/auth.kr.md) | 로그인, 회원가입, 연동과 초기화에 각각 필요한 조건 |
| 플레이 | [WebSocket 요청](api/websocket.kr.md)과 [플레이어별 상태](api/state.kr.md) | 첫 전체 판, 이후 변경분, 개인 표시와 재연결 |
| 진행 상황 표시 | [전적 필드](api/profile.kr.md)와 [보유 아이템 변경](api/inventory.kr.md) | 회원 권한, AI 대전 결과, 지갑, 수령과 선물 식별자 |
| 알림 수신 | [알림 조회](api/notifications.kr.md), [메시지함 동작](api/inbox.kr.md), [구버전 구독](api/streams.kr.md) | 수신 대상, 기한, 표시 확인과 읽은 위치 |
| 채팅 관리 | [차단, 신고와 제재](api/moderation.kr.md) | 메시지 식별자, 공개되는 증거, 관리자용 버전과 권한 변경 |
| 오류 복구 | [오류 목록과 요청 제한](api/errors.kr.md) | [응답이 사라진 경우](api/errors.kr.md#응답을-받지-못했을-때)와 [새 게임 연결](api/websocket.kr.md#재연결) |

## 기능 추적

[요청 흐름](architecture/README.kr.md)에서 시작하세요. 주제별 문서에서 소스와 테스트로 이동할 수 있습니다.

| 궁금한 점 | 구현 설명 |
| --- | --- |
| 여러 탭과 기기에서 같은 사용자를 어떻게 식별하나? | [계정과 세션](architecture/accounts.kr.md), [언어와 환경 설정](architecture/preferences.kr.md) |
| 무엇을 저장하고 언제 사라지나? | [저장, 이전과 보존 기간](architecture/storage.kr.md), [채팅 증거와 제재](architecture/moderation.kr.md) |
| 두 화면의 접속자 수나 로비 배너가 왜 다른가? | [접속자 집계](architecture/presence.kr.md), [알림 전달](architecture/notifications.kr.md) |
| 열린 방을 건너뛰거나 준비 투표가 취소되는 이유는? | [대기열, 자리, 투표와 복구](architecture/rooms.kr.md) |
| 판을 어떻게 만들고 입력을 해석하나? | [칸 열기와 공개 범위](architecture/board.kr.md), [조작과 화면 표시](architecture/controls.kr.md) |
| AI는 어떤 칸을 열지 어떻게 정하나? | [사용하는 정보, 추론, 속도와 실수](architecture/bots.kr.md) |
| 이 동작으로 왜 해당 점수나 보상을 받았나? | [득점과 정산](architecture/scoring.kr.md), [전적과 업적](architecture/progress.kr.md) |
| 코디, 사운드나 웹 파일을 어디서 바꾸나? | [픽셀 레이어](architecture/avatars.kr.md), [오디오](architecture/audio.kr.md), [클라이언트 묶음과 캐시](architecture/assets.kr.md) |

## 서비스 운영

| 상황 | 확인 절차 |
| --- | --- |
| 첫 배포 또는 DB 준비 | [Cloud Run 배포 순서](cloud-run.kr.md)와 [환경별 설정](operations/configuration.kr.md) |
| 새 빌드와 기존 이미지 중 선택 | [스크립트 명령과 트래픽 확인](operations/commands.kr.md), [업로드할 소스 선택](operations/packaging.kr.md) |
| 릴리스 검증 또는 트래픽 복구 | [실제 서비스 리비전 조회와 복구 후보 확인](operations/rollout.kr.md) |
| 백업 또는 다른 DB 확인 | [로컬 파일 실습과 Firestore 복구 수단](operations/recovery.kr.md) |
| CLI 인증 거부 또는 푸시 403 | [실패한 동작과 호출 계정 확인](operations/credentials.kr.md) |
| 로비는 열리지만 게임이나 알림 실패 | [준비 상태 점검](operations/configuration.kr.md#상태-점검), [장시간 연결 실습](operations/connections.kr.md) |
| 이용자에 비해 요금이 높을 때 | [Cloud Run 비용과 장시간 요청 진단](operations/costs.kr.md) |
| 로컬 요청·저장소·게임판 비용 비교 | [측정 결과와 재현 명령](operations/measurements.kr.md) |
| 서버 점검 준비 | [마감이 있는 공지](architecture/notifications.kr.md#점검-공지-예제), [재시작과 복구](operations/configuration.kr.md#재시작과-복구) |
| 플레이어 대상 운영 | [관리자 선물](guide.kr.md#관리자와-선물), [신고 검토](guide.kr.md#관리자-신고-검토), [제재 해제](guide.kr.md#제재-해제) |

## 변경 검증

1. 작은 예제부터 고르세요. [점수 계산기](tools/score.html?lang=ko), [레이어 비교](tools/layers.html?lang=ko), [브라우저 소켓 예제](api/websocket.kr.md#브라우저-검증)를 사용할 수 있습니다. 작업 사본에서 레이어 실습은 `make docs-preview`로 엽니다.
2. 필요한 [서버와 브라우저 테스트](development.kr.md#개발과-검증)를 실행합니다. 여러 서버 프로세스가 필요한 변경에는 [별도 에뮬레이터](testing.kr.md#로컬-firestore-에뮬레이터)를 사용하세요.
3. 두 언어의 문서와 [API 명세](api/contracts.kr.md#검사-실행)를 확인합니다. 영어 문서와 `.kr.md` 파일은 예제와 대응하는 절 구성을 공유합니다. 검증 이미지는 [screenshots](screenshots)에 모으세요.
