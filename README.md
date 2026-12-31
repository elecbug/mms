# MultiMinesweeper

**English** · [한국어](README.kr.md) · [Quick start](#quick-start) · [Player guide](docs/guide.md) · [All documentation](docs/README.md)

Play Minesweeper in real time with **2–4 players** on a shared board, from 8 × 8 to 100 × 100 tiles. Everyone sees the same open tiles. Only you see your flags. Chain safe moves to build a combo and collect the shared time bonus.

<p align="center">
  <img src="docs/screenshots/match.en.jpg" width="73%" alt="A four-player Normal match on desktop with the board, time bonus and room chat">
  <img src="docs/screenshots/match-mobile.en.jpg" width="24.6%" alt="The same match on another player's phone">
</p>

## Your first match

1. In the [lobby](docs/screenshots/lobby.en.jpg), guests can choose [**Public match**](docs/guide.md#public-match) or **Solo practice**. Sign in to create or join a [**Private match**](docs/guide.md#private-match). If everyone agrees, fill empty seats with [AI cats at one of 10 difficulty levels](docs/guide.md#play-with-ai).
2. Start from the open center. Each number counts mines in the eight surrounding tiles. Click or tap to open a tile. Right-click to mark a mine, or enable [Swipe](docs/guide.md#boards-and-controls) and swipe up.
3. Open safe tiles to score. Win by being the last player standing or by having the highest score among the remaining players when the board clears.

| Mode | If you hit a mine | If nobody opens a safe tile |
| --- | --- | --- |
| Normal | You lose 30 points and get stunned for 2 seconds. | The bonus grows by 0.5 points per second and stops at 4 after 8 seconds. |
| Hardcore | You're out for the round. | After 8 seconds a safe tile opens and the bonus resets. |

[Sign in](docs/guide.md#accounts-and-data) to save your stats and outfits. New players can choose **Create account** at the bottom of the sign-in window and register with Google. Earn [match coins](docs/guide.md#match-coins), claim cat items and 5 coins per new [achievement](docs/guide.md#achievements), and preview gear in the [Coin shop](docs/guide.md#coin-shop).

## Quick start

From the repository root, choose one of the following.

**Go 1.26 or later**

```bash
go run ./cmd/server
```

**Docker Compose**

```bash
docker compose up -d --build
docker compose ps
```

Open [localhost:8080](http://localhost:8080) to play as a guest. Use separate browser profiles to test multiplayer on one computer. To enable registration, [configure Google sign-in](docs/development.md#local-configuration).

## Documentation

- [Player guide](docs/guide.md) covers matchmaking, controls, scoring, chat and accounts.
- [Cat items and rewards](docs/cosmetics.md) explains unlocks, purchases and gifts.
- [API reference](docs/api/README.md) covers HTTP requests, notification streams and the game socket.
- [Development](docs/development.md) covers local settings and tests. [Architecture](docs/architecture/README.md) traces requests, state and data retention.
- [Cloud Run deployment](docs/cloud-run.md) covers Firestore, Google sign-in and the target domain `multiminesweeper.cloud.run`.
