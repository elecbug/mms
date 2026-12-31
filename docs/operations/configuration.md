# Server configuration, health and restart

[Development](../development.md) · **English** · [한국어](configuration.kr.md) · [Compose](packaging.md#local-container) · [Deploy](commands.md#full-deployment) · [Health API](../api/http.md#get-healthz)

Start by identifying the process that consumes a setting. A host port in Compose, the Go listener inside the container and the target URL used by the deployment helper can all have different values. For a running game, check the [room snapshot](../api/state.md) before using defaults from a new server.

[Sources](#where-settings-come-from) · [Variables](#server-variables) · [Worked example](#try-the-precedence-rules) · [Health](#health-checks) · [Shutdown](#restart-and-recovery) · [Troubleshooting](#symptoms)

## Where settings come from

| Entry point | How to supply a value | When it takes effect |
| --- | --- | --- |
| `go run ./cmd/server` or a built binary | Shell and an optional `.env` in the **working directory** | At process start. Existing environment entries take priority, even empty entries. |
| `docker compose up` | Shell or Compose interpolation file, then the [explicit service mapping](../../docker-compose.yml) | Recreate the container with the new configuration. A restart of the old container keeps its original environment. |
| `./mms-cloudrun.sh deploy` | Export variables in the invoking shell. The helper reads its own target files. | A new revision gets the [requested settings](commands.md#full-deployment). Check which revision serves traffic. |
| Source or image update of an existing service | Existing service configuration | `deploy --source-only` and the three update-and-deploy paths omit changes to application variables. |

[Startup](../../cmd/server/main.go) checks `K_SERVICE` before reading local files. When it is absent or empty, a missing `.env` is fine. A read or parse error other than a missing file stops startup with `unable to parse local .env`. The [configuration loader](../../cmd/server/config.go) then reads the resulting environment. Its default helper treats an empty string as absent. Fields read with `os.Getenv` keep the empty string. The string `0` is nonempty.

This order matters if a local `.env` sets `K_SERVICE`. The process can load that file and then enable the Cloud Run checks. Keep the platform variable out of local settings. The [sample](../../.env.example) supplies a loopback address. Running a binary from a different directory can change both the file it reads and the relative path where it creates its database.

### Compose and Cloud Run

- Compose publishes `MMS_HOST` and `MMS_PORT` (defaults `127.0.0.1` and `8080`) to container port 8080. `MMS_SUBNET` defaults to `10.230.17.0/24`. These inputs belong to Compose. Changing them has no effect on a direct Go process.
- The container receives `PORT=8080` and `MMS_DB_PATH=/app/var/mms.db`. The named volume is mounted at `/app/var`. Host `ADDR`, `K_SERVICE` and arbitrary environment entries are outside the mapping. Every mapped interpolation uses a default for an unset or empty value.
- The script selects `PROJECT_ID` and on a full deploy writes it as `GOOGLE_CLOUD_PROJECT`. It sets the backend, database, secure cookies and `GOMEMLIMIT=384MiB`. The helper takes `MMS_INVITE_SECRET` as a version reference. The server reads the resulting `MMS_INVITE_CODE` value. Keep the invite code out of commands, logs and Git.
- To inspect a local Compose mapping, use `docker compose config --quiet` for syntax and `docker compose config --services` for service names. A full rendered configuration may contain the invite code. Use a separate project directory with synthetic settings when inspecting actual values.

## Server variables

The default column describes a **direct local process** with no overrides. A dash means unset. The process validates these values before opening its database, except for values checked by the storage client or the listener itself.

| Input | Default | Accepted values and effect |
| --- | --- | --- |
| `K_SERVICE` | — | Any nonempty string enables the Cloud Run checks. |
| `ADDR` | `:8080` | Go listener address. Use `127.0.0.1:8080` to bind only to local IPv4. Actual address parsing and binding occur when serving. |
| `PORT` | — | Decimal integer 1–65535. Overrides `ADDR` with `:PORT` on all interfaces. Cloud mode always uses this form, defaulting to 8080. |
| `MMS_DB_BACKEND` | `file` | `file` or `firestore`. Cloud mode requires `firestore`. |
| `MMS_DB_PATH` | `var/mms.db` | File backend only. Use a writable persistent directory and one owner process. |
| `GOOGLE_CLOUD_PROJECT` | — | Required for Firestore, including the emulator. |
| `MMS_FIRESTORE_DATABASE` | `mms-game` | Server accepts `(default)` or 4–63 lowercase letters, digits or hyphens starting with a letter and ending in a letter or digit. UUID-shaped hex names are rejected. The helper requires a named database. |
| `FIRESTORE_EMULATOR_HOST` | — | Local emulator address such as `127.0.0.1:8081`. Must be empty in cloud mode. Inside a container loopback reaches that container. |
| `MMS_SECURE_COOKIES` | `false` | Go `strconv.ParseBool`. Use `true` or `false`. Defaults to true and must stay true in cloud mode. |
| `MMS_SIGNUP_MODE` | `open` | Exact lowercase `open`, `closed` or `invite`. Controls new registrations. |
| `MMS_INVITE_CODE` | — | Required and checked in invite mode. Exactly eight case-sensitive ASCII letters or digits. |
| `MMS_GOOGLE_CLIENT_ID` | — | Google web client ID. Digits, a hyphen, at least one ASCII letter, digit, underscore or hyphen, then `.apps.googleusercontent.com`. Empty disables Google operations and registration. |
| `MMS_ADMIN_ID` | — | One case-sensitive stable **account ID** from Account, 16–128 ASCII letters, digits, underscores or hyphens. Empty disables admin access. |
| `BOARD_WIDTH` | `12` | Integer 4–100. Width of the Intermediate preset before orientation. |
| `BOARD_HEIGHT` | `12` | Integer 4–100. Height of the same preset before orientation. |
| `MINE_COUNT` | `25` | Integer from 1 through `BOARD_WIDTH × BOARD_HEIGHT − 10`. |
| `SCORE_RATE` | `10` | Greater than 0 and at most 10000. Normal base move value and Hardcore rate per second. |
| `CELL_BONUS` | `1` | From 0 through 10000 per newly opened safe tile. Zero is valid. |
| `IDLE_AFTER` | `8` | From 1 through 3600 seconds for Hardcore auto-open. |
| `DISCONNECT_GRACE` | `30` | From 1 through 600 seconds for recovery after a recorded disconnect. |

### Combined rules

**Listener and cookies.** With secure cookies the server sets `Strict-Transport-Security: max-age=31536000`, uses the `__Host-` cookie names and checks for an HTTPS origin. The check uses the incoming host including any nondefault port. Forward the browser's host through the proxy. See [origin checks](../api/http.md#same-origin-checks). A secure-cookie setting alone does not make the Go listener terminate TLS.

**Storage.** The [file adapter](../../internal/storage/file.go) requests mode `0700` for new parent directories and `0600` for a new file. Opening waits up to about two seconds for a file lock. A second server on a different port can still fail on the same file. [Firestore](../../internal/storage/firestore.go) constructs a client for the selected project and database. A client can exist before a successful read. For an isolated emulator test supply all three of backend, project and emulator address.

**Identity.** `open` still requires Google registration. A syntactically valid ID can pass [startup validation](../../internal/account/account.go) without its web origin being registered with Google. Check the [sign-in configuration](../cloud-run.md#google-sign-in) and the live `googleClientId` field. Before disabling the client, consider members who have never set a local password. An admin ID resolves only for a member with that stable ID. A display name, Google address and invitation code have separate uses.

**Game rules.** Dimensions affect `level: "normal"` regardless of `gameMode`. A 4 × 4 preset accepts up to six mines. A 12 × 12 preset accepts up to 134. Supply both sides and the mine count together when deploying. All levels receive the configured scoring and timers. Use ordinary decimal numbers for fractional values and seconds without a unit, such as `4.25`. The helper rejects scientific notation even when Go accepts it. See [board orientation](../architecture/board.md) and [score calculations](../architecture/scoring.md).

## Try the precedence rules

From the repository root on a Unix-like host, use Go and Python 3 with the Go dependencies available. This builds in a private temporary directory, starts a local file-backed server with a new environment and reads two endpoints. The child uses only the example settings and a temporary database. It receives SIGTERM when the check finishes. If another process took the chosen loopback port, run the example again.

```bash
python3 - <<'PY'
import json
import pathlib
import socket
import subprocess
import tempfile
import time
import urllib.error
import urllib.request

with tempfile.TemporaryDirectory() as tmp:
    directory = pathlib.Path(tmp)
    binary = directory / "mms"
    subprocess.run(["go", "build", "-mod=readonly", "-o", binary, "./cmd/server"], check=True)
    (directory / ".env").write_text(
        "BOARD_WIDTH=20\nBOARD_HEIGHT=9\nMINE_COUNT=12\n"
        "SCORE_RATE=55\nCELL_BONUS=1000\nMMS_SIGNUP_MODE=closed\n",
        encoding="utf-8",
    )
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        addr = "127.0.0.1:%d" % sock.getsockname()[1]
    environment = {"ADDR": addr, "BOARD_WIDTH": "24", "CELL_BONUS": "0", "SCORE_RATE": ""}
    server = subprocess.Popen([binary], cwd=directory, env=environment)
    client = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    try:
        for _ in range(100):
            if server.poll() is not None:
                raise SystemExit("Server exited before the readiness check")
            try:
                with client.open("http://" + addr + "/healthz", timeout=7) as response:
                    if response.read() == b"ok\n":
                        break
            except urllib.error.URLError:
                pass
            time.sleep(0.05)
        else:
            raise SystemExit("Server did not become ready")
        with client.open("http://" + addr + "/api/auth/session", timeout=7) as response:
            data = json.load(response)
        view = [data["levels"]["normal"], data["scoreRate"], data["cellBonus"], data["signupMode"]]
        print(view)
        assert view == [{"width": 9, "height": 24, "mines": 12}, 10, 0, "closed"]
    finally:
        server.terminate()
        server.wait(timeout=12)
PY
```

The parent supplies 24 for width, the file supplies 9 for height and the preset rotates to 9 × 24. The empty rate blocks the file's 55 and selects 10. Zero overrides the file's 1000. The closed signup policy comes from the file. `GET /api/auth/session` shows these public settings without creating a guest. Inspect the actual `levels.normal` and `normalScoring` objects when troubleshooting a custom board.

## Health checks

| Observation | What it verifies | What to check next |
| --- | --- | --- |
| `MMS listening on …` | Storage opened and the listener goroutine was launched. | Look for an immediate bind error. Try an HTTP request. |
| `GET /livez` → 200 | HTTP can respond with `ok`. | Request `/healthz` on the same origin. |
| `GET /healthz` → 200 | A storage read succeeded within the probe budget and shutdown had not been observed. A missing `mms_health/check` is acceptable. | Check session configuration and the affected feature. This read exercises no writes or Google verification. |
| `GET /healthz` → 503 | A read failed or the handler saw shutdown. | Check process lifecycle, storage target, credentials, connectivity and timing. |
| Signed-out `GET /api/auth/session` → 200 | Public settings can be serialized. | Check storage separately. An anonymous read can succeed during a storage outage. |

The [probe](../../internal/transport/http.go) has a five-second context. With an unreachable local emulator, one run returned 200 for liveness and a signed-out session while readiness returned 503 after about five seconds. This distinction matters for automated checks.

- Compose calls `/healthz` every 30 seconds with a seven-second timeout, ten-second start period and three retries.
- A full deployment sets an HTTP startup probe on `/healthz` with a seven-second timeout, period of ten seconds and failure threshold of ten. See the [separate post-deployment checks](commands.md#http-checks) for the default and mapped origins.

## Restart and recovery

The [HTTP server](../../cmd/server/main.go) sets a five-second header read limit, 15-second request read limit, 20-second write limit, 75-second idle limit and `MaxHeaderBytes` of 32 KiB. Individual handlers also have their own operation timeouts. Long-lived responses use different mechanisms.

| Channel | During service | During shutdown |
| --- | --- | --- |
| [NDJSON](../api/streams.md) | On Cloud Run stop each subscription after 30 seconds. Reset the normal write deadline. Write data or a 15-second blank heartbeat with a five-second write deadline. | The server cancels the watch. Expect EOF or transport failure. Reopen the appropriate subscription and read its initial state. |
| [WebSocket](../api/websocket.md) | Five-second upgrade handshake, ten seconds for the first message, control ping every 20 seconds and 50-second read deadline renewed on control pong. | The server attempts a 1012 `restart` control frame with a one-second deadline and closes the socket. A client may see only connection loss. |
| [Room seat](../architecture/rooms.md#connection-loss-and-leaving) | Connected seats have a 60-second lease, refreshed during play or waiting. | Disconnect cleanup checks the connection ID and runs independently of the socket with the usual eight-second game operation limit. A missing cleanup can leave lease expiry to a later update. |

1. On SIGINT or SIGTERM, HTTP shutdown and the transport's connection drain share one eight-second budget. The transport explicitly waits for upgraded connections. Compose grants a 12-second stop period. The database is closed when serving returns.
2. An interrupted request can already have committed. Read current state before retrying a change. Check the profile after a [purchase](../api/inventory.md#post-apishopbuy). Preserve the original request ID if retrying a [coin gift](../api/inventory.md#post-apiauthgift-coins) within its receipt window. Avoid replaying buffered game actions.
3. Reconnect with the current session. Send `type: "join"`, `mode: "resume"`, the saved code in `room` and the current `sessionMarker`. Wait for `welcome` and the first full `state`. Later actions that require a room identifier use `roomId`. Stop on a terminal session or seat error.
4. Keep the same backing store. A local exercise with an occupied public waiting room, an announcement stream and a real browser recovered the original seat after SIGINT and SIGTERM on both bbolt and a local Firestore emulator. This assumes a timely restart, an eligible seat and a live session. A hard process loss, expiry or explicit leave follows [different recovery rules](../architecture/rooms.md#what-is-recoverable).

## Symptoms

| Symptom | First checks |
| --- | --- |
| No listener, no database file | Read the first validation error, check the working directory and environment, then storage permissions. |
| Local data appears empty after restarting | Compare the resolved file path or Compose project and volume, or the Firestore project and database. Preserve the original store while investigating. |
| Script accepts a board but the revision fails | Check both dimensions and the mine count together, including values carried over from an older revision. |
| Browser loads but POST or WebSocket fails | Check host, scheme, port, cookie name, current session marker and [response format](../api/errors.md). |
| Signup disabled despite `open` | Check `googleClientId`, the authorized browser origin and the [account flow](../architecture/accounts.md). |
| Page works and a saved match differs from the lobby | Check the saved round's dimensions and scoring, then the [bundle version](../architecture/assets.md) on each serving revision. |

### Focused checks

To exercise an uninterrupted process with sustained traffic, see [long-lived game and lobby connections](connections.md).

Run these commands from the repository root. Transport tests need permission to listen on loopback.

```bash
go test -count=1 ./cmd/server -run '^Test(Config|InvalidConfig)$'
go test -count=1 ./internal/transport -run '^Test(DeadlineAndShutdown|TLSProxyLoginAndSocket|OriginAndCloudCookie)$'
```

See [configuration tests](../../cmd/server/config_test.go), [origin and cookie tests](../../internal/transport/http_test.go) and [socket shutdown tests](../../internal/transport/ws_test.go).
