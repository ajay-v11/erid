#!/bin/sh
set -eu
cd "$(dirname "$0")"
locked=../../locked/v1-2026-12-09
mkdir -p dist/viewer dist/boards
cp "$locked/viewer/build.mjs" "$locked/viewer/runtime.js" dist/viewer/
sed -e 's/design, locked 9 Dec 2026/Rocky · approved 19 Dec 2026/g' \
    -e 's/node viewer\/build.mjs/sh preview.sh/g' \
    "$locked/viewer/index.template.html" > dist/viewer/index.template.html
ln -sfn "../$locked/assets" dist/assets
cp boards/*.dc.html dist/boards/
echo '{"boards":{}}' > dist/boards/canvas.json
awk -F '`' 'BEGIN {print "Page\tTitle\tFile"} /^\| `/ {
  print "Rocky\t" $2 "\t" $2 ".dc.html"
}' README.md > dist/MANIFEST.tsv
node dist/viewer/build.mjs
