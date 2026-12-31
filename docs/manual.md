# Read and search the documentation offline

[All documentation](README.md) · **English** · [한국어](manual.kr.md) · [Development](development.md) · [Documentation checks](api/contracts.md#run-the-checks)

For a downloaded bundle, **unpack the whole directory** before opening `index.html` or `index.kr.html`. Keep the `assets` and `docs` folders next to the two index files. You can use a local browser with no server, account, database or Internet connection. If you have a Git checkout instead, [build a copy](#build-a-copy) first.

## Find a page or section

| Task | Steps |
| --- | --- |
| Locate one endpoint | Select **Search docs** or press `/`, `Ctrl K` or `⌘ K`. Enter `/api/auth/session`. Press Enter to open the first match. |
| Diagnose an error | Paste just the error code, for example `ACCESS_TOKEN_TYPE_UNSUPPORTED`. Use the arrow keys to select a result, then press Enter. Press Escape to close search. |
| Narrow a search | Try `roster settingsVersion`. All words must occur in the page title, section heading or content of the **same section**. Search ignores case. Use a shorter part of a word if necessary. |
| See the translation | Use **한국어** or **English** in the top bar to go to the corresponding section. Search uses the language you are reading. |
| Navigate a long guide | Open **All pages** for the library or **On this page** for the outline. On small screens the lists start collapsed. Focus wide tables and code blocks and use left and right arrows, or swipe sideways. |
| Check the source | The link at the bottom of each article opens the original Markdown. Open the [HTTP](api/openapi.yaml) and [game](api/websocket.schema.json) schemas in a text editor if your browser downloads them. |

The search index covers headings, prose, table contents and code snippets. It skips diagram code and cannot read text inside images. The reader keeps search in memory. Opening an external reference, the game or a project source link can use the network. Source links in HTML point to the `master` branch on GitHub, which may have changed since you built the copy. For a particular revision, use that checkout locally.

Try the [score calculator](tools/score.html?lang=en) and [cat layer comparison](tools/layers.html?lang=en) from the bundle. The latter embeds the renderer and item definitions used at build time. From the repository the layer page uses [the local preview](architecture/avatars.md#compare-layers).

## Inspect an API call

When the builder has PyYAML, the offline copy includes embedded, read-only contract views. Expand **Fields and examples** under an HTTP heading or **Message fields** under a game message. The browser uses local files. No login or service request is involved. The original schema descriptions remain in English. The headings, controls and walkthroughs follow the page language.

| Try this | Where to look |
| --- | --- |
| Search `createMember SignupInput` | Open [signup](api/auth.md#post-apiauthsignup). The required list includes `proof`. Expand **Schema** to see why `name` and `password` must appear together. Under **Definition**, select `Language` to inspect accepted values. |
| Search `getProfile view=perks quickStreak` | Open [the profile](api/profile.md#get-apiprofile). Check the optional query parameter. Select `PerkSummary` under **Definition** to see the smaller response used in the lobby. |
| Compare [account deletion](api/auth.md#post-apiauthdelete) options | Open the `password` and `google` examples separately. The `oneOf` branches describe different valid bodies. |
| Diagnose a rejected [announcement](api/inbox.md#post-apiauthannouncement) | Compare `standard`, `live` and `timed` requests. Look for the condition on `deliveryUntil` in the schema, then select the returned status and media type. |
| Check [an inbox subscription](api/streams.md#get-apiinboxevents) | Compare both 200 options. For NDJSON the schema applies to each nonblank line. The JSON response contains a single object. |
| Trace a [game entry](api/websocket.md#join) | Choose one of the six entry modes. Inspect [state](api/websocket.md#state) → `Snapshot` for the room. [Ping](api/websocket.md#ping) includes both the client request and the server reply. |

**Top-level required** shows the selected definition's direct `required` list. A field in **Other declared fields** can become mandatory in a particular branch or game phase. Consult the complete clauses and surrounding guide. A status can have multiple body types. A generic error schema lists codes shared by multiple operations. See [error handling](api/errors.md) for the relevant cases and [the local protocol exercise](api/integration.md) to run real requests.

## Build a copy

Use Python 3.10 or newer from a trusted checkout. If you have installed [the documentation dependencies](../tests/docs-requirements.txt), run `make docs-manual`. The following installs the Markdown parser and PyYAML for API views in a scratch directory. Without PyYAML the guides and raw schemas still work, and the builder skips the inline views. Run these commands from the repository root in one shell.

```bash
reader_tools="$(mktemp -d)"
python3 -m pip install --target "$reader_tools" 'markdown-it-py>=3,<5' 'PyYAML>=6,<7'
export PYTHONPATH="$reader_tools"
make docs-manual
```

The [builder](tools/manual.py) prints two `file:` URLs in a new temporary directory. To keep a named copy, choose a **new** path whose parent exists. An existing directory, even an empty one, stops the command. A failed build may leave partial files there. Use a fresh path for a retry.

```bash
bundle="$(mktemp -d)"
python3 -B docs/tools/manual.py --output "$bundle/manual"
python3 -m zipfile -c "$bundle/manual.zip" "$bundle/manual"
python3 -m zipfile -t "$bundle/manual.zip"
printf '%s\n' "$bundle/manual.zip"
```

Move the completed archive out of temporary storage to keep it. The build includes paired Markdown files in the root and `docs/`, the screenshots, the two schemas, the two exercises and [the license](../LICENSE). The Markdown copies preserve the relative references in `externalDocs`. Inspect local edits and untracked documentation or screenshots before sharing a copy. The builder reads the working tree.

## Include diagrams and run browser tests

By default Mermaid diagrams are shown as readable source code. To convert them into SVGs at build time, install the optional browser tools. The following uses Node.js 24 and the same Chromium setup as the [project tests](development.md#development-and-testing). Keep the Python environment above. The installation step downloads packages.

```bash
reader_node="$(mktemp -d)"
npm install --prefix "$reader_node" --no-save playwright@1.64.1 mermaid@11.17.2 axe-core@4.14.1
"$reader_node/node_modules/.bin/playwright" install chromium
export NODE_PATH="$reader_node/node_modules"
MMS_DIAGRAMS=1 make docs-manual
MMS_DIAGRAMS=1 MMS_A11Y=1 make docs-manual-test
```

For a named directory, add `--diagrams` to the Python command. [The renderer](tools/diagrams.cjs) runs local Mermaid in an offline Chromium page. Select a diagram to open the SVG at a larger scale. Expand **Diagram source** for the text version. The resulting copy needs no Mermaid installation.

The [browser check](../tests/manual.cjs) builds its own temporary copy, follows local page and section links, decodes images, inspects mobile overflow and checks keyboard search, language switching and both exercises. With the inline contract views it also selects every request, response and message and compares the displayed examples and definitions. It fails on outgoing HTTP requests, script errors or browser console errors. `MMS_A11Y=1` adds axe-core checks to sample views. Omit `MMS_DIAGRAMS=1` to exercise the text version. Run the [schema and translation checks](api/contracts.md#run-the-checks) separately.

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| Missing styles, search or pictures | Unpack the archive, keep relative paths intact and open the index in a browser. Some file viewers show only the selected document. Without JavaScript, use the navigation links and the browser's find function. |
| No result for an existing term | Match the reading language. Remove punctuation or a word that appears in a different section. Rebuild after editing a guide. |
| A source link opens a different file version | Compare the original Markdown and the source from the same Git revision. The site copy contains no full application checkout. |
| A diagram fails to render | Check `NODE_PATH` and the local Chromium installation. Build once without diagrams to distinguish Markdown, path or translation errors from a diagram problem. |
| A translation or image is missing | Run `make docs-check`. Check the companion filename, heading order and target path. Do a fresh build after both languages pass. |
