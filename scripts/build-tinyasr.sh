#!/usr/bin/env bash
# Builds the TinyASR C library for this machine into .tinyasr/lib, from the
# commit the bindings in tinyasr/ were written for. Needs git and Rust 1.85
# or later (https://rustup.rs). Then:
#
#   go run ./cmd/hearken models fetch
#   export CGO_LDFLAGS="-L$PWD/.tinyasr/lib -Wl,-rpath,$PWD/.tinyasr/lib"
#   go test -tags tinyasr ./tinyasr/...
#   go build -tags tinyasr ./cmd/hearken
set -euo pipefail
cd "$(dirname "$0")/.."

COMMIT=c2e03f26442ab2e4b9e14c3919a85eede2f86d84
SRC=.tinyasr/src
OUT=.tinyasr/lib

if [ "$(git -C "$SRC" rev-parse HEAD 2>/dev/null)" != "$COMMIT" ]; then
  rm -rf "$SRC"
  git init -q "$SRC"
  git -C "$SRC" remote add origin https://github.com/dkaraush/tinyasr.git
  git -C "$SRC" sparse-checkout set --no-cone /Cargo.toml /LICENSE '/src/' '/include/'
  git -C "$SRC" fetch -q --depth 1 --filter=blob:none origin "$COMMIT"
  git -C "$SRC" checkout -q FETCH_HEAD
fi

cargo rustc --manifest-path "$SRC/Cargo.toml" --lib --release --features c-api --crate-type cdylib
mkdir -p "$OUT"
case "$(uname -s)" in
  Darwin)
    cp "$SRC/target/release/libtinyasr.dylib" "$OUT/"
    install_name_tool -id @rpath/libtinyasr.dylib "$OUT/libtinyasr.dylib"
    codesign -f -s - "$OUT/libtinyasr.dylib" 2>/dev/null
    ;;
  *)
    cp "$SRC/target/release/libtinyasr.so" "$OUT/"
    ;;
esac
echo "built $OUT; now: export CGO_LDFLAGS=\"-L$PWD/$OUT -Wl,-rpath,$PWD/$OUT\""
