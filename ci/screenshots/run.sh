#!/bin/sh
# Takes the screenshots of the tutorial again, from the current code: in
# English (docs/img/) and Portuguese (docs/img/pt/). Run it after a change
# to the interface:
#
#     sh ci/screenshots/run.sh
#
# Needs Go, Node.js and Chrome or Chromium (set CHROME=/path/to/chrome if
# it is not found). The Node packages are installed here by "npm ci", which
# checks them against package-lock.json. Each language gets its own
# Grafuria, with copies of graphs/ and algorithms/, so the project's
# folders are not touched (only docs/img/).
set -eu

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)

CHROME=${CHROME:-$(command -v google-chrome || command -v chromium || command -v chromium-browser || true)}
if [ -z "$CHROME" ]; then
    echo "Chrome or Chromium not found: set CHROME=/path/to/chrome" >&2
    exit 1
fi
export CHROME

(cd "$here" && npm ci --ignore-scripts --no-audit --no-fund --silent)

work=$(mktemp -d)
pids=""
trap 'kill $pids 2>/dev/null || true; rm -rf "$work"' EXIT
(cd "$root" && go build -o "$work/grafuria" ./cmd/grafuria)

port=8790
for lang in en pt; do
    mkdir -p "$work/$lang/out"
    cp -R "$root/graphs" "$root/algorithms" "$work/$lang/"
    (cd "$work/$lang" && exec "$work/grafuria" --no-browser --port "$port" >log 2>&1) &
    pids="$pids $!"
    sleep 2
    (cd "$here" && node shots.js "$lang" "$port" "$work/$lang/out")
    port=$((port + 1))
done

for lang in en pt; do
    count=$(ls "$work/$lang/out" | wc -l)
    if [ "$count" -ne 6 ]; then
        echo "$lang: $count of 6 screenshots; docs/img/ left as it was" >&2
        exit 1
    fi
done
cp "$work/en/out/"*.png "$root/docs/img/"
mkdir -p "$root/docs/img/pt"
cp "$work/pt/out/"*.png "$root/docs/img/pt/"
echo "Screenshots updated in docs/img/ and docs/img/pt/."
