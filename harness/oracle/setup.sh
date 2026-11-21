#!/bin/sh
# Fetches the pinned oracle tools (formal-plan.md 1.3) into oracle/vendor and
# oracle/servers/node_modules, verifying checksums.
set -eu
cd "$(dirname "$0")"

CLOSURE_VERSION=v20261028
CLOSURE_SHA1=d393ce84e49e5559c236fe1d18eb327a2fc2b054
JSDUCK_VERSION=5.3.4
JSDUCK_SHA256=b90b8c09118ecf25e01b65288620732decc5f9d40dd5f5e202e13df3d23b4c41

mkdir -p vendor
jar="vendor/closure-compiler-$CLOSURE_VERSION.jar"
if [ ! -f "$jar" ]; then
  curl -fsSL -o "$jar.tmp" "https://repo1.maven.org/maven2/com/google/javascript/closure-compiler/$CLOSURE_VERSION/closure-compiler-$CLOSURE_VERSION.jar"
  echo "$CLOSURE_SHA1  $jar.tmp" | shasum -a 1 -c -
  mv "$jar.tmp" "$jar"
fi

parser="vendor/jsduck-$JSDUCK_VERSION/type_parser.rb"
if [ ! -f "$parser" ]; then
  tmp=$(mktemp -d)
  curl -fsSL -o "$tmp/jsduck.gem" "https://rubygems.org/downloads/jsduck-$JSDUCK_VERSION.gem"
  echo "$JSDUCK_SHA256  $tmp/jsduck.gem" | shasum -a 256 -c -
  tar -xf "$tmp/jsduck.gem" -C "$tmp" data.tar.gz
  mkdir -p "vendor/jsduck-$JSDUCK_VERSION"
  tar -xzf "$tmp/data.tar.gz" -C "$tmp" lib/jsduck/type_parser.rb
  mv "$tmp/lib/jsduck/type_parser.rb" "$parser"
  rm -rf "$tmp"
fi

(cd servers && npm ci --ignore-scripts --no-audit --no-fund)
