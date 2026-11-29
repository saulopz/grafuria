#!/bin/sh
# Runs the checks exactly as the CI does (GitHub and Codeberg).
#
#   ci/run-tests.sh
#
# Needs Go (go.mod says the minimum version) and, for the protocol
# conformance tests, python3 with venv. The race detector is used when a
# C compiler is available.
set -eu

cd "$(dirname "$0")/.."
PYTHON="${PYTHON:-python3}"
VENV=".venv-ci"

go version
test -z "$(gofmt -l .)" || { echo "gofmt: run 'gofmt -w .' on:"; gofmt -l .; exit 1; }
go vet ./...

RACE=""
if command -v gcc >/dev/null 2>&1; then
    RACE="-race"
fi
go test $RACE -count=1 ./...

# The server must pass the protocol conformance suite. With the race
# detector, the first data race stops the server and the suite fails.
"$PYTHON" -m venv "$VENV"
. "$VENV/bin/activate"
python -m pip install --quiet --disable-pip-version-check -r tests/conformance/requirements.txt
go build $RACE -o "$VENV/grafuria" ./cmd/grafuria
GORACE="halt_on_error=1" GRAFURIA_SERVER="$VENV/grafuria --web" \
    python -m unittest -v tests/conformance/test_protocol.py
