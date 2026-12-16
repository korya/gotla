# Reproducing the release checks

This experiment compares build identities before and after a local tag. It also checks whether fixed ZIP metadata preserves identical bytes. The [blueprint](../../docs/milestones/release-automation.md) records the original results. A fresh commit has a new ID, so compare equality within one run.

Use an Apple Silicon Mac with Go 1.27.5 and the draft release scripts. Run from the repository root with an unused version and notes in Unreleased. The example assumes the original draft on top of `cfea2d5`. It writes only to a temporary clone and removes the clone's remote before tagging.

```sh
set -eu
work=$(mktemp -d)
git clone --quiet --no-hardlinks . "$work/repo"
git -C "$work/repo" remote remove origin
mkdir -p "$work/repo/scripts"
cp CHANGELOG.md Makefile "$work/repo/"
cp scripts/release.py scripts/test_release.py "$work/repo/scripts/"
cd "$work/repo"
make release VERSION=0.2.0
git add CHANGELOG.md Makefile scripts
git -c user.name=Test -c user.email=test@example.invalid -c commit.gpgSign=false commit -qm Rehearsal
GITHUB_SHA=$(git rev-parse HEAD)
export GITHUB_SHA GITHUB_EVENT_NAME=push
for stage in before tagged repeat
do
  if [ "$stage" = tagged ]; then git -c tag.gpgSign=false tag v0.2.0; fi
  RUNNER_TEMP="$work/$stage" python3 scripts/release.py build v0.2.0 darwin_arm64
  sleep 3
done
git clone --quiet --no-hardlinks . "$work/second"
cd "$work/second"
git remote remove origin
git tag -d v0.2.0
git -c user.name=Test -c user.email=test@example.invalid -c tag.gpgSign=false tag -a v0.2.0 -m Rehearsal
RUNNER_TEMP="$work/annotated" python3 scripts/release.py build v0.2.0 darwin_arm64
```

Each successful run reports the number of offline trials. In the same shell, compare the full hashes of the binary, original archive and normalized archive. The last check changes one byte to exercise rejection.

```sh
python3 - "$work" <<'PY'
from hashlib import sha256
from io import BytesIO
from pathlib import Path
from sys import argv
from zipfile import ZipFile, ZipInfo

def normalized(binary):
    data = BytesIO()
    with ZipFile(data, "w") as archive:
        info = ZipInfo("gotla", (1980, 1, 1, 0, 0, 0))
        info.create_system = 3
        info.external_attr = 0o100755 << 16
        archive.writestr(info, binary)
    return sha256(data.getvalue()).hexdigest()

pins = {}
for stage in ("before", "tagged", "repeat", "annotated"):
    path = next((Path(argv[1]) / stage / "dist").glob("*.zip"))
    with ZipFile(path) as archive:
        binary = archive.read("gotla")
        print(stage, archive.getinfo("gotla").date_time)
    pins[stage] = sha256(binary).hexdigest(), normalized(binary)
    print("binary", pins[stage][0], "original", sha256(path.read_bytes()).hexdigest())
    print("normalized", pins[stage][1])
assert pins["tagged"] == pins["repeat"] == pins["annotated"]
assert normalized(binary[:-1] + bytes([binary[-1] ^ 1])) != pins["tagged"][1]
PY
```

The local equality check cannot establish that a hosted runner reproduces the same archive. Repeat that comparison independently before enabling automatic publication.
