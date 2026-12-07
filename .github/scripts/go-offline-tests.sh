#!/usr/bin/env bash
# Run on the Linux hosted runner from the SDK checkout in GOPATH.
set -euo pipefail

scratch=$(mktemp -d "${RUNNER_TEMP:?}/go-offline.XXXXXXXX")
events="$scratch/tests.jsonl"
status=0

# Start a fresh network namespace with loopback as its only interface.
# Drop privileges and clear the environment before executing repository code.
sudo unshare --net -- /bin/bash -eu -c '
  /usr/sbin/ip link set lo up
  exec /usr/bin/setpriv --reuid="$1" --regid="$2" --clear-groups --no-new-privs \
    /usr/bin/env -i HOME="$3" PATH="$4:/usr/bin:/bin" GOPATH="$5" \
    GO111MODULE=off GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local GOTELEMETRY=off \
    go test -count=1 -short -json ./...
' bash "$(id -u)" "$(id -g)" "$scratch" "$(dirname "$(command -v go)")" "${GOPATH:?}" > "$events" || status=$?

# Count top-level tests and runnable examples once, including packages with zero.
jq -rs '
  def count_action($action): map(select(.Action == $action)) | length;
  (["Package", "Passed", "Failed", "Skipped"],
    (map(select(.Package != null)) | group_by(.Package)[] |
      .[0].Package as $package |
      map(select(.Test != null and (.Test | contains("/") | not))) |
      [$package, count_action("pass"), count_action("fail"), count_action("skip")]))
  | @tsv
' "$events"

if (( status != 0 )); then
  jq -rs '
    [.[] | select(.Action == "fail" and .Test == null) | .Package] as $failed |
    .[] | select(.Action == "build-output" or (.Package as $pkg | $failed | index($pkg) != null)) |
    .Output // empty
  ' "$events"
  exit "$status"
fi

if ! jq -es 'any(.[]; .Test != null and .Action == "pass")' "$events" >/dev/null; then
  echo 'The offline suite did not execute any passing test or example.' >&2
  exit 1
fi
