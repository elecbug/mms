# What goes into a release

[Cloud Run](../cloud-run.md) · **English** · [한국어](packaging.kr.md) · [Development](../development.md) · [Web bundle](../architecture/assets.md) · [Dockerfile](../../Dockerfile)

A local Go run, a source upload and a local Docker build can see different files in the same working tree. Start with the list of selected paths if a release lacks an image, includes an unexpected module or behaves differently from a local build.

[Quick checks](#quick-checks) · [Inputs](#source-selection) · [Build stages](#build-stages) · [Compose](#local-container) · [Adding a file](#adding-a-file) · [Troubleshooting](#troubleshooting)

## Quick checks

Run in a trusted Git checkout with the Google Cloud CLI, Go and Python 3 on `PATH`. The first command prints the local upload list. The other two perform the comparison, with the last command also compiling a temporary Linux executable. They do not submit a build, push an image, use a database or deploy.

```bash
./mms-cloudrun.sh files
python3 tests/source_upload.py
python3 tests/source_upload.py --build
```

[The comparison](../../tests/source_upload.py) sets `GOPROXY=off`, `GOWORK=off` and `GOTOOLCHAIN=local`. It needs the requested Go toolchain and project modules already available locally. If necessary, run the [development setup](../../README.md#quick-start) and `go mod download` first. It uses a temporary Cloud SDK configuration for the local manifest command.

1. Ask `go list` for the main module files used by `./cmd/server` with `CGO_ENABLED=0`, `GOOS=linux` and `GOARCH=amd64`. This includes Go sources in imported packages and files embedded into the client.
2. Add the five packaging files. Compare the resulting set with `gcloud meta list-files-for-upload`. Verify that the upload paths are tracked in the Git index and that the expected files are regular files reached without symlinks.
3. With `--build`, copy those files into a temporary directory and compile there with read-only module resolution, trimmed paths and stripped symbols. Disable VCS stamping because this directory has no project Git metadata. Discard the temporary directory on exit.

A passing comparison checks file selection. A tracked file can still have local modifications. Review `git status --short`, `git diff` and `git diff --cached` before publishing. The optional build uses the host's Go toolchain and module cache. Docker image layers, Alpine packages, Cloud Build permissions, registry access and remote revision readiness require separate checks.

## Source selection

| Path into a running service | Selector | Where to look for differences |
| --- | --- | --- |
| Direct Go | Imports and [Go embed patterns](../../web/assets.go) in the working tree | An untracked module or asset can participate in a local build. Editing a built-in file requires a rebuild. |
| `deploy` and `deploy --source-only` | The helper supplies the checkout root to `gcloud run deploy --source` | [.gcloudignore](../../.gcloudignore) includes [.dockerignore](../../.dockerignore) and allows traversal into source directories. |
| `update-deploy` | After the pull, the helper submits the root and separately supplies [mms-cloudbuild.yaml](../../mms-cloudbuild.yaml) as the build configuration | The YAML file does not need to be in the source archive. The build invokes Docker on that archive. |
| `update-deploy-local` and Compose | Local Docker context rooted at the checkout | Docker reads `.dockerignore`. The local builder does not run the Cloud Build YAML. |
| `update-image` | Latest registry version by creation time | No local source is built. A successful Git pull alone says nothing about the contents of the selected image. |

### Reference manifest

One checked revision had **112 paths**. Use the comparison above for the current expected count. A new source file can legitimately change it.

| Area | Go files | Embedded files | Additional paths |
| --- | ---: | ---: | ---: |
| `cmd/server` | 2 | 0 | 0 |
| `internal/account` | 18 | 0 | 0 |
| `internal/game` | 14 | 0 | 0 |
| `internal/storage` | 3 | 0 | 0 |
| `internal/transport` | 9 | 0 | 0 |
| `web` | 1 | 60 | 0 |
| `Dockerfile`, `.dockerignore`, `LICENSE`, `go.mod`, `go.sum` | 0 | 0 | 5 |

The ignore rules start by excluding everything, then list accepted build files, Go packages and client files. Test sources, documentation, verification screenshots, local database files, the project selector, `.image` and `.env` have no place in the upload. The documentation tools stay outside the game's embedded assets.

A clean tracked tree is insufficient to guarantee the list. The update helper checks `git status --porcelain --untracked-files=no`. A new `web/preview_only.js` can still match both a build wildcard and Go's embed pattern. In the other direction a dot-prefixed JavaScript file can match `*.js` locally while the hidden-file exclusion removes it from the upload. Keep local notes and configuration outside the client source tree.

## Build stages

1. The [builder stage](../../Dockerfile) starts from a digest-pinned Go Alpine image. It copies the module manifests first. A failed `go mod download` is retried with the Go HTTP/2 client disabled for that download. It then copies `cmd`, `internal` and `web`.
2. The compile step disables module fetching and cgo, targets Linux and builds `./cmd/server` into `/out/mms`. The browser files are already in that executable. There is no separate front-end package installation or static upload.
3. The final digest-pinned Alpine stage installs CA certificates, creates user and group 10001 and prepares `/app/var`. It copies the executable to `/usr/local/bin/mms` and the project license to `/usr/share/licenses/mms/LICENSE`. The font license also travels inside the embedded client.
4. The entry point starts the executable as `10001:10001` in `/app` with default `PORT=8080`. The deployment helper selects Firestore for a full Cloud Run deployment. The local Compose default uses a mounted database directory.

The image digest identifies the whole container image. `X-MMS-Client-Version` identifies the embedded client only. A server-only change can produce a different executable while keeping the same client version. Use the [bundle comparison](../architecture/assets.md#local-comparison) to check the exact client bytes.

## Local container

The [Compose file](../../docker-compose.yml) publishes `127.0.0.1:8080` by default. The host address and host port use `MMS_HOST` and `MMS_PORT`. The service listens on 8080 inside the container. The named volume `mms-data` is mounted at `/app/var`. With file storage, that is where the container writes `mms.db`. Direct Go runs default to a different file in the checkout.

```bash
docker compose config --quiet
docker compose up --build
```

Run the following in another shell in the same project. The first request checks availability including storage. The final command shuts down this Compose project while keeping its named volume. Substitute the chosen host and port if overridden.

```bash
docker compose ps
curl -fsS http://127.0.0.1:8080/healthz
docker compose down
```

The service uses a read-only root filesystem, drops all capabilities, enables an init process and sets a 512 MiB memory limit. The stop grace period is 12 seconds. The [shutdown procedure](configuration.md#restart-and-recovery) allows eight seconds for HTTP and upgraded connections to drain together. The local health check runs `wget` against `/healthz` inside the container at 30-second intervals with a seven-second timeout, ten-second start period and three retries.

## Adding a file

| Change | Review |
| --- | --- |
| New Go package | Import it from the server, allow the directory and files in both ignore paths and make sure the Dockerfile copies its parent. |
| New browser module or style | Check the embed patterns and ignore rules, then load it through the versioned client. Remove throwaway experiments from directories matched by wildcards. |
| New asset type or subdirectory | Extend the embedding, upload and serving rules together. Check the MIME type and the [cache policy](../architecture/assets.md#http-caching). |
| Test-only helper | Use a test source or a separate test directory. Check the upload list to confirm it stays outside the image. |
| New build input outside the Go dependencies | Review the Dockerfile and allowlist. Add it to `BUILD_FILES` in the comparison when the build needs it. |

## Troubleshooting

| Output | Next check |
| --- | --- |
| `missing from preview` | Go includes a file that the upload omits. Review the specific path, hidden files and parent traversal rules. |
| `unexpected in preview` | A selected path is outside the current Go and packaging list. Determine why it is required before adding an exception. |
| `outside the Git index` | A file would travel with the upload but is absent from the index. Review it locally and move drafts out of the context. |
| `not a regular file in this checkout` | Check missing packaging files and symlinks, including symlinked parents. |
| Module lookup is disabled | Prepare the Go module cache, then rerun the comparison. The Dockerfile also separates dependency retrieval and compilation. |
| The preview compiles and a running tab is stale | Compare the selected image, serving revision, client version and [open-tab update behavior](../architecture/assets.md#open-tabs). |
