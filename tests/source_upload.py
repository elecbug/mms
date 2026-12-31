"""Compare the local gcloud upload preview to the Linux server's build inputs."""

import argparse
import os
from pathlib import Path
import shutil
import subprocess
from tempfile import TemporaryDirectory


ROOT = Path(__file__).resolve().parents[1]
# These files accompany the main module's source and embedded web files.
BUILD_FILES = {"Dockerfile", ".dockerignore", "go.mod", "go.sum", "LICENSE"}
SOURCES = r"""{{if and .Module .Module.Main}}{{$dir := .Dir}}
{{range .GoFiles}}{{printf "%s/%s\n" $dir .}}{{end}}
{{range .EmbedFiles}}{{printf "%s/%s\n" $dir .}}{{end}}{{end}}"""


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--build", action="store_true", help="compile the preview in a temporary directory")
    args = parser.parse_args()
    for tool in ("git", "go", "gcloud"):
        if not shutil.which(tool):
            parser.error(f"{tool} is required on PATH")
    with TemporaryDirectory(prefix="mms-upload-") as tmp:
        env = dict(
            os.environ,
            GOOS="linux", GOARCH="amd64", CGO_ENABLED="0",
            GOPROXY="off", GOTOOLCHAIN="local", GOWORK="off", GOFLAGS="",
            CLOUDSDK_CONFIG=str(Path(tmp) / "gcloud"),
            CLOUDSDK_CORE_DISABLE_USAGE_REPORTING="true",
            CLOUDSDK_COMPONENT_MANAGER_DISABLE_UPDATE_CHECK="true",
        )

        def output(*cmd):
            return subprocess.check_output(cmd, cwd=ROOT, env=env, text=True)

        listed = output("go", "list", "-mod=readonly", "-deps", "-f", SOURCES, "./cmd/server")
        inputs = {Path(line).relative_to(ROOT).as_posix() for line in listed.splitlines() if line}
        if not inputs:
            raise SystemExit("No build inputs from the main module")
        required = inputs | BUILD_FILES
        tracked = set(output("git", "ls-files", "-z").split("\0"))
        uploaded = set(output("gcloud", "meta", "list-files-for-upload").splitlines())
        # Wildcards in both ignore files can also admit newly created local modules.
        problems = {
            "missing from preview": required - uploaded,
            "unexpected in preview": uploaded - required,
            "outside the Git index": uploaded - tracked,
            "not a regular file in this checkout": {
                name for name in required
                if not (ROOT / name).is_file() or (ROOT / name).resolve() != ROOT / name
            },
        }
        for label, paths in problems.items():
            for name in sorted(paths):
                print(f"{label} {name!r}")
        if any(problems.values()):
            raise SystemExit("Review the upload list before building")
        print(f"Upload preview matches {len(inputs)} Go and embedded inputs plus {len(BUILD_FILES)} build files")

        if args.build:
            source = Path(tmp) / "src"
            for name in required:
                target = source / name
                target.parent.mkdir(parents=True, exist_ok=True)
                shutil.copyfile(ROOT / name, target)
            subprocess.run(
                ["go", "build", "-buildvcs=false", "-mod=readonly", "-trimpath", "-ldflags=-s -w",
                 "-o", str(Path(tmp) / "mms"), "./cmd/server"],
                cwd=source, env=env, check=True,
            )
            print("Built linux/amd64 from the preview with the local Go module cache")


if __name__ == "__main__":
    try:
        main()
    except subprocess.CalledProcessError as error:
        raise SystemExit(f"{error.cmd[0]} exited with status {error.returncode}") from error
