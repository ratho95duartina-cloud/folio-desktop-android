#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
SDK="${ANDROID_HOME:-/opt/android-sdk}"
BT="$SDK/build-tools/35.0.0"
PLATFORM="$SDK/platforms/android-35/android.jar"
BUILD="$ROOT/build"
OUT="${1:-/home/antigravity/Folio.apk}"
KEYSTORE="$ROOT/folio-android.jks"
KS_PASS="${FOLIO_KS_PASS:-folio-local}"

rm -rf "$BUILD"
mkdir -p "$BUILD/gen" "$BUILD/classes" "$BUILD/dex"

echo "1/6 Compiling resources (aapt2 compile)..."
"$BT/aapt2" compile --dir "$ROOT/res" -o "$BUILD/res.zip"

echo "2/6 Linking APK & assets (aapt2 link)..."
"$BT/aapt2" link \
  -o "$BUILD/base.apk" \
  -I "$PLATFORM" \
  --manifest "$ROOT/AndroidManifest.xml" \
  --java "$BUILD/gen" \
  -A "$ROOT/assets" \
  -0 webp -0 woff2 -0 png -0 bin -0 bcmap \
  "$BUILD/res.zip"

echo "3/6 Compiling Java sources (javac)..."
javac --release 11 \
  -Xlint:deprecation \
  -cp "$PLATFORM" \
  -d "$BUILD/classes" \
  "$BUILD/gen/io/folio/reader/R.java" \
  "$ROOT/src/io/folio/reader/MainActivity.java"

echo "4/6 Dexing bytecode (d8)..."
mapfile -t CLASS_FILES < <(find "$BUILD/classes" -name '*.class')
"$BT/d8" \
  --release \
  --lib "$PLATFORM" \
  --min-api 24 \
  --output "$BUILD/dex" \
  "${CLASS_FILES[@]}"

echo "5/6 Packaging classes.dex & aligning..."
(cd "$BUILD/dex" && zip -q -u "$BUILD/base.apk" classes.dex)
"$BT/zipalign" -f -p 4 "$BUILD/base.apk" "$BUILD/aligned.apk"

if [ ! -f "$KEYSTORE" ]; then
  echo "Generating local signing keystore..."
  keytool -genkeypair -v \
    -keystore "$KEYSTORE" \
    -alias folio \
    -keyalg RSA \
    -keysize 2048 \
    -validity 10000 \
    -storepass "$KS_PASS" \
    -keypass "$KS_PASS" \
    -dname "CN=Folio, OU=Reader, O=Folio, C=BR" >/dev/null 2>&1
fi

echo "6/6 Signing APK (apksigner)..."
"$BT/apksigner" sign \
  --ks "$KEYSTORE" \
  --ks-key-alias folio \
  --ks-pass "pass:$KS_PASS" \
  --key-pass "pass:$KS_PASS" \
  --out "$OUT" \
  "$BUILD/aligned.apk"

echo "Done: $OUT"
