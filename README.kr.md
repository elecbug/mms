# MultiMinesweeper

[English](README.md) · **한국어** · [바로 실행하기](#바로-실행하기) · [플레이 가이드](docs/guide.kr.md) · [전체 문서](docs/README.kr.md)

**2–4명**이 한 보드에서 실시간으로 겨루는 지뢰찾기입니다. 보드 크기는 8×8부터 100×100까지 고를 수 있습니다. 열린 칸은 모두에게 보이고 깃발은 나에게만 보입니다. 안전한 칸을 연속으로 열어 콤보를 쌓고 대기 보너스도 챙기세요.

<p align="center">
  <img src="docs/screenshots/match.jpg" width="73%" alt="보드와 대기 보너스, 방 채팅이 보이는 일반 4인전 데스크톱 화면">
  <img src="docs/screenshots/match-mobile.jpg" width="24.6%" alt="같은 경기에 참여한 다른 플레이어의 모바일 화면">
</p>

## 첫 경기

1. [로비](docs/screenshots/lobby.jpg)에서 게스트도 [**공개 대전**](docs/guide.kr.md#공개-대전)과 **혼자 연습**을 즐길 수 있습니다. 로그인하면 [**비공개 대전**](docs/guide.kr.md#비공개-대전)에서 방을 만들거나 코드로 입장할 수 있습니다. 모두 동의하면 빈자리를 [AI 고양이](docs/guide.kr.md#ai와-시작)로 채울 수 있습니다. 난이도는 10단계까지 있습니다.
2. 처음 열린 중앙에서 시작하세요. 숫자는 주변 여덟 칸에 있는 지뢰 수입니다. 클릭하거나 터치하면 칸이 열립니다. 깃발을 꽂으려면 우클릭하거나 [밀기](docs/guide.kr.md#보드와-조작)를 켜고 위로 미세요.
3. 안전한 칸을 열어 점수를 얻으세요. 혼자 살아남으면 이깁니다. 그 전에 안전한 칸이 모두 열리면 남은 사람 중 최고 득점자가 이깁니다.

| 모드 | 지뢰를 밟으면 | 아무도 안전한 칸을 열지 않으면 |
| --- | --- | --- |
| 일반 | 30점을 잃고 2초간 행동할 수 없습니다. | 대기 보너스가 초당 0.5점씩 쌓여 8초 후 4점에서 멈춥니다. |
| 하드코어 | 즉시 탈락합니다. | 8초 후 안전한 칸 하나가 열리고 보너스가 초기화됩니다. |

[로그인](docs/guide.kr.md#계정과-데이터)하면 전적과 코디가 계정에 저장됩니다. 처음이라면 로그인 창 하단의 **회원가입**을 눌러 Google 계정으로 가입하세요. [대전 코인](docs/guide.kr.md#대전-코인)을 모아 [코인 상점](docs/guide.kr.md#코인-상점)에서 아이템을 입혀 보세요. 새 [업적](docs/guide.kr.md#업적)을 달성할 때마다 고양이 아이템과 5코인을 받을 수 있습니다.

## 바로 실행하기

저장소 루트에서 다음 두 방법 중 하나로 실행하세요.

**Go 1.26 이상**

```bash
go run ./cmd/server
```

**Docker Compose**

```bash
docker compose up -d --build
docker compose ps
```

[localhost:8080](http://localhost:8080)을 열면 게스트로 바로 플레이할 수 있습니다. 한 컴퓨터에서 여러 명으로 테스트하려면 브라우저 프로필을 나눠 사용하세요. 회원가입을 허용하려면 [Google 로그인](docs/development.kr.md#로컬-설정)을 설정하세요.

## 문서

- [플레이 가이드](docs/guide.kr.md)에서 매칭, 조작법, 점수 계산, 채팅과 계정 관리를 확인하세요.
- [고양이 아이템과 대전 특전](docs/cosmetics.kr.md)은 획득 조건과 구매, 선물 방법을 설명합니다.
- [API 명세](docs/api/README.kr.md)에서 HTTP 요청, 알림 스트림과 게임 소켓을 확인하세요.
- [개발](docs/development.kr.md)에서 로컬 설정과 테스트를, [아키텍처](docs/architecture/README.kr.md)에서 요청 흐름, 상태와 데이터 보존 기간을 설명합니다.
- [Cloud Run 배포 가이드](docs/cloud-run.kr.md)에서 Firestore, Google 로그인과 목표 주소 `multiminesweeper.cloud.run` 연결 방법을 확인하세요.
