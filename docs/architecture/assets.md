# Which client is running?

[Architecture](README.md) · **English** · [한국어](assets.kr.md) · [Development](../development.md) · [HTTP headers](../api/http.md) · [Deployment](../cloud-run.md#updates-and-operations)

A player can keep an old tab open while a new game server starts. Check three values separately. Which code did the browser load? Which web bundle is the responding server advertising? Which version would the current checkout produce?

[First checks](#first-checks) · [Bundle construction](#bundle-construction) · [HTTP caching](#http-caching) · [Open tabs](#open-tabs) · [Local comparison](#local-comparison) · [Release tests](#release-tests)

## First checks

For a player with an old swipe wheel or missing UI, finish the match, return to the lobby and use the update button when it appears. If the button never appears, bring the tab to the foreground and refresh from the lobby. Clearing all site data also removes local settings, guest outfits and the session cookie. Keep those intact while diagnosing a stale client.

For a developer, inspect the Network panel on a test profile. Do not copy the entire session response or request headers. The following values suffice for this comparison.

| Where | Look for | What the value tells you |
| --- | --- | --- |
| Loaded document | Script URL ending in `/app.js` | Directory used by this tab. An old unversioned URL can indicate a tab from before bundle versioning. |
| Recent successful `GET /api/auth/session` or `POST /api/presence` | Response header `X-MMS-Client-Version` | Bundle of the process that handled **that request**. |
| The needed CSS, font or module | Requested path, response status and `Cache-Control` | Whether it came from the expected directory and whether this server recognized the version. |
| Source tree | [Local comparison](#local-comparison) | Expected version of the embedded web files in this checkout, including local edits. |

This read-only console snippet prints just the entry path and the two version values. It makes an ordinary same-origin session request. Run it in a local test tab.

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

- **Tab differs, server matches the source.** The loaded JavaScript can still be old. Use the lobby update and inspect the new entry path.
- **Tab matches server, source differs.** Check the build context, binary, container image and traffic destination. A process started before the edit still serves its original bytes.
- **Server values alternate.** Check which builds currently receive traffic. Compare several requests before attributing the change to a browser cache.
- **All agree.** Reproduce the [actual input sequence](controls.md#worked-touch-trace), active mode, zoom, control setting and viewport. A correct version does not prove the selected tool or target was eligible.

## Bundle construction

1. [assets.go](../../web/assets.go) embeds `index.html`, `google.html`, top-level JS and CSS, and the listed WebP, WOFF2, SVG and font license files under `assets/`. A local server embeds them at Go build time. Editing files in the running process's working directory has no effect.
2. At process initialization, `buildBundle` reads the embedded files in lexical path order. Each entry adds its relative path, a zero byte, decimal byte length, another zero byte and the exact file contents to SHA-256. The first 16 digest bytes become 32 lowercase hexadecimal characters. File modification times do not contribute.
3. HTML participates **before** URL rewriting. Known double-quoted absolute asset paths in HTML are rewritten under `/static/<version>/`. Ordinary navigation, external links and the `/google.html` page retain their routes. This replacement is literal. A new single-quoted asset path or a hard-coded path assembled in JavaScript needs separate handling.
4. `app.js` and `google-button.js` keep the full release version. Each other file uses the first 16 bytes of its own SHA-256 after local references have been rewritten. The server follows one-line literal ES imports and re-exports in the project format, plus CSS `url(./assets/...)` references. A changed dependency also changes its importers. A cycle pins a referenced module to the release version. Keep local import declarations at the start of a line and run the URL tests after changing the syntax. [ui.js](../../web/ui.js) reads the release from the document’s entry script. A shared module can be older than that script. Dynamic coin, flag, mine and trophy images reuse the same-origin SVG URLs captured from the initial HTML. An icon absent from the document falls back to the entry script's release directory.
5. [Dockerfile](../../Dockerfile) copies the web source into the build stage. [.dockerignore](../../.dockerignore) lists the permitted inputs and [.gcloudignore](../../.gcloudignore) includes that list and the source directories. A new file type or subdirectory must be included by both the upload and Go embed rules. [Compare the two lists](../operations/packaging.md#quick-checks) before publishing.

A documentation-only edit outside `web` normally leaves the client version unchanged. Server code, runtime environment, Google configuration and feature availability can change independently. The version is useful for identifying the client bytes. Use the Git revision and container digest separately when identifying a server release.

## Font downloads

The page preloads the two weights of **MMS Interface**, subsets of the bundled Galmuri11 fonts under the [SIL Open Font License](../../web/assets/LICENSE.txt). Both include the supported interface characters and common Korean syllables. The original files remain available to the browser for other characters in names and chat. Loading both originals as well as the subsets can cost more than loading only the originals. Each weight has its own cache entry.

The repository includes the generated WOFF2 files. The server build does not run Python. After adding text, use a disposable Python environment at the repository root to [regenerate the subsets](../../web/subset_fonts.py) when needed.

```sh
python3 -m pip install 'fonttools[woff]==4.69.1' 'Brotli==1.2.1'
python3 web/subset_fonts.py
python3 web/subset_fonts.py --check
```

`--check` rebuilds in memory, compares the committed bytes and verifies character coverage, outlines, advances, layout metrics and license metadata. The [mobile browser test](../../tests/browser.cjs) checks the preload requests and triggers both original fonts with a rare name.

## HTTP caching

The [outer handler](../../internal/transport/http.go) sets a default cache policy. The [bundle handler](../../web/assets.go) replaces it when serving a known resource. The table describes ordinary successful GETs and representative 404s. `V` is the exact current version.

| Request | Status | `Cache-Control` |
| --- | ---: | --- |
| `/`, `/index.html`, `/google.html` | 200 | `no-store` |
| `/static/V/board.js` or any known asset in that release | 200 | `public, max-age=31536000, immutable` |
| Matching dependency at `/static/<file hash>/<name>` | 200 | `public, max-age=31536000, immutable` |
| `/board.js` or another unversioned known asset | 200 | `no-cache` |
| Known file under another valid 32-hex version | 200 | `no-store` |
| Invalid version, missing asset, HTML under a static prefix or embedded directory name | 404 | `no-cache` |
| `/api/auth/session` and other APIs, `/healthz` | 200 on success | `no-store` |
| `/livez` | 200 | `no-cache` |

At startup the process prepares gzip copies of embedded text files of at least 512 bytes and retains only smaller results. These responses vary by `Accept-Encoding`. Clients that explicitly accept gzip and do not prefer identity receive the compressed bytes. `Range` requests use the original bytes. This applies only to public assets and HTML. API and game data stay outside this cache.

### When requests reach different revisions

Suppose version A returns HTML and the request for `/static/A/controls.css` reaches version B. If B contains the file, it serves **B's current bytes** with `no-store` to avoid a persistent copy under A's URL. This fallback does not reconstruct release A. A file absent from B still returns 404. A mismatched tab can therefore see a mixture during a rollout.

Keep renamed entry points or module paths compatible while old tabs and mixed traffic are expected. Test both directions when rolling back. Check the response policy at the serving process if an intermediate cache changes headers. A single process only holds the files embedded into that binary.

## Open tabs

- [presence.js](../../web/presence.js) refreshes while the tab is visible. It refreshes about every 30 seconds and can ask for the count during a notification check. Visibility changes, the browser's online event and a restored page can also trigger checks. A hidden document or an outstanding request can suppress a refresh.
- [app.js](../../web/app.js) also reloads the session when a lobby tab becomes visible. Successful responses carrying a client version reach [ui.js](../../web/ui.js), which compares the advertised directory with the loaded entry script's directory. A later matching response can hide the notice.
- The update button is inside the lobby. It does not tear down a match, interrupt a search or accept a new bundle in place. When clicked from an idle lobby, it removes the ordinary exit confirmation handler and calls `location.reload()`. A normal browser close uses the separate `beforeunload` and `pagehide` paths.
- Reloading normally preserves the cookies and saved control choices for the same origin. A browser that refuses storage can still use in-memory settings during a visit. Closing another tab or clearing its session storage has different effects from replacing the web client.

## Local comparison

From the project root, start a [local server](../../README.md#quick-start) on loopback. Run this in another shell from the same checkout with Go and Python 3. The default address is `127.0.0.1:8080`. Set `DOC_PORT` in the checking shell for another local port. The check reads files and unauthenticated pages. It never prints cookies, session bodies or account data.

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

The check stops on a mismatched source version so the report cannot accidentally treat another build's files as the expected ones. Use the same build settings and source tree when comparing a local binary. A container built from a filtered source tree may legitimately differ if a file was left out.

## Release tests

```bash
go test -count=1 ./web -run '^Test(BundleVersion|IndependentMediaVersions|DependencyVersions|EmbeddedAssetURLs|CompressedAssets)$'
go test -count=1 ./internal/transport -run 'Test(ClientAssetCaching|PublicBundleAndSession|GoogleButtonPolicy)'
```

[Bundle tests](../../web/assets_test.go) separate timestamps from content. [Transport tests](../../internal/transport/assets_test.go) cover both HTML documents, known assets, unknown versions and invalid paths. [Browser tests](../../tests/browser.cjs) check loaded module, font and CSS paths and simulate an updated server while the user is in a round.

To verify an actual replacement without deploying anything, use two disposable local builds that differ in one embedded stylesheet. Start A, load an idle lobby and note its entry version. Stop A, start B on the same loopback address and make the tab visible. Check that the loaded script stays on A until the lobby update is selected. Verify the new path on B and that the control setting survives. Repeat from B to A. Keep the same origin throughout and use only throwaway data.
