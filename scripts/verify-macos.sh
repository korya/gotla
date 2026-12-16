#!/bin/bash
# Run from the repository root on a fresh Apple Silicon Mac.
set -euo pipefail
umask 077
if [[ $# != 3 || ! $2 =~ ^[0-9a-f]{64}$ || ! $3 =~ ^[0-9a-f]{64}$ ]]; then
    echo "Usage: $0 ZIP ZIP_SHA256 BINARY_SHA256" >&2
    exit 2
fi
[[ $(uname -s) == Darwin && $(uname -m) == arm64 ]]
if /usr/libexec/java_home -F >/dev/null 2>&1 || java -version >/dev/null 2>&1 || docker --version >/dev/null 2>&1; then
    echo "Use a clean Mac without Java or Docker." >&2
    exit 1
fi
echo "Java discovery, Java startup and Docker startup all failed as expected."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cp "$1" "$work/candidate.zip"
(
    cd "$work"
    printf '%s  candidate.zip\n' "$2" | shasum -a 256 -c -
    [[ $(unzip -Z1 candidate.zip) == gotla ]]
    ditto -x -k candidate.zip "extracted candidate"
    cd "extracted candidate"
    [[ -f gotla && ! -L gotla && -x gotla && $(lipo -archs gotla) == arm64 ]]
    printf '%s  gotla\n' "$3" | shasum -a 256 -c -
    codesign --verify --strict gotla
)
export GOTLA_CANDIDATE="$work/extracted candidate/gotla"
export GOTLA_CANDIDATE_SHA256="$3"
go run ./cmd/reference accept -candidate "$GOTLA_CANDIDATE" -cache "$work/local" -suite local
go test -count=1 -run '^(TestSafetyCLI|TestTemporalCLI|TestTemporalScenarios|TestTemporalDelivery)$' ./cmd/reference ./cmd/gotla
