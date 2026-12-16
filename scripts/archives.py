"""Build reproducible gotla ZIPs and verify the files transferred between jobs."""

import hashlib
import os
from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory
from zipfile import ZipFile, ZipInfo

TARGETS = ("darwin_arm64", "linux_amd64", "linux_arm64", "windows_amd64", "windows_arm64")
MANIFEST = "SHA256SUMS-archives"


def archive_name(tag, target):
    return f"gotla_{tag[1:]}_{target}.zip"


def executable(target):
    return "gotla.exe" if target.startswith("windows_") else "gotla"


def verify_binary(binary, target, revision):
    system, arch = target.split("_")
    metadata = subprocess.check_output(["go", "version", "-m", binary], text=True).split()
    for pin in ("github.com/korya/gotla/cmd/gotla", "vcs.revision=" + revision,
                "vcs.modified=false", "CGO_ENABLED=0", "GOOS=" + system, "GOARCH=" + arch):
        if pin not in metadata:
            raise ValueError(f"{target} build metadata missing {pin}")


def pack(path, name, data):
    # Store bytes directly. ZIP timestamps, platform and modes must be host-independent.
    info = ZipInfo(name, (1980, 1, 1, 0, 0, 0))
    info.create_system = 3
    info.external_attr = 0o100755 << 16
    with ZipFile(path, "x") as bundle:
        bundle.writestr(info, data)


def unpack(path, target):
    name = executable(target)
    with ZipFile(path) as bundle:
        if bundle.namelist() != [name] or not bundle.getinfo(name).file_size:
            raise ValueError(f"invalid contents of {path.name}")
        if bundle.getinfo(name).external_attr >> 16 != 0o100755:
            raise ValueError(f"invalid permissions in {path.name}")
        return bundle.read(name)


def build(dist, tag, target, revision):
    system, arch = target.split("_")
    name = executable(target)
    with TemporaryDirectory() as tmp:
        binary = Path(tmp) / name
        subprocess.run(
            ["go", "build", "-trimpath", "-buildvcs=true", "-o", binary, "./cmd/gotla"],
            env=dict(os.environ, CGO_ENABLED="0", GOOS=system, GOARCH=arch), check=True,
        )
        verify_binary(binary, target, revision)
        data = binary.read_bytes()
        archive = dist / archive_name(tag, target)
        pack(archive, name, data)
        if unpack(archive, target) != data:
            raise ValueError("packaging changed the executable")


def digest(data):
    return hashlib.sha256(data).hexdigest()


def manifests(dist, tag):
    checks = []
    for target in TARGETS:
        path = dist / archive_name(tag, target)
        binary = unpack(path, target)
        checks.append(f"{digest(path.read_bytes())}  {path.name}\n")
        if target == "darwin_arm64":
            mac = checks[-1] + f"{digest(binary)}  gotla\n"
    return {MANIFEST: "".join(checks).encode("ascii"), "SHA256SUMS": mac.encode("ascii")}


def build_all(dist, tag, revision):
    dist.mkdir(parents=True, exist_ok=True)
    if any(dist.iterdir()):
        raise ValueError("expected an empty output directory")
    for target in TARGETS:
        build(dist, tag, target, revision)
    checks = manifests(dist, tag)
    for name, data in checks.items():
        (dist / name).write_bytes(data)
    return digest(checks[MANIFEST])


def verify_set(dist, tag, expected):
    """Compare with the build job's output, independent of the downloaded files."""
    files = [dist / archive_name(tag, target) for target in TARGETS]
    files.extend([dist / "SHA256SUMS", dist / MANIFEST])
    if set(dist.iterdir()) != set(files) or any(p.is_symlink() or not p.is_file() for p in files):
        raise ValueError("expected exactly five release archives and two checksum files")
    checks = manifests(dist, tag)
    if digest(checks[MANIFEST]) != expected:
        raise ValueError("archive set differs from the build job")
    for name, data in checks.items():
        if (dist / name).read_bytes() != data:
            raise ValueError(f"invalid {name}")
    return files
