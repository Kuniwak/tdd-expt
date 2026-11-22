#!/bin/sh
# Fetches the pinned oracle tools (formal-plan.md 1.3) into oracle/vendor and
# oracle/servers/node_modules, verifying checksums.
set -eu
cd "$(dirname "$0")"

. ./versions.env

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

# Compile the Closure server once, so that starting it does not compile the
# source each time.
classes="vendor/closure-classes-$CLOSURE_VERSION"
if [ ! -f "$classes/Closure.class" ]; then
  mkdir -p "$classes"
  javac -cp "$jar" -d "$classes" servers/Closure.java
fi

(cd servers && npm ci --ignore-scripts --no-audit --no-fund)
