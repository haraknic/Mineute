#!/usr/bin/env bash
# Run from the repository root after generating ios/Mineute.xcodeproj.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"
stage="$(mktemp -d "${TMPDIR:-/tmp}/mineute-device.XXXXXXXX")"
trap 'rm -rf -- "$stage"' EXIT

xcodebuild -quiet -project ios/Mineute.xcodeproj -scheme Mineute \
  -configuration Release -sdk iphoneos -destination 'generic/platform=iOS' \
  -derivedDataPath "$stage/DerivedData" ARCHS=arm64 ONLY_ACTIVE_ARCH=NO \
  CODE_SIGNING_ALLOWED=NO CODE_SIGNING_REQUIRED=NO CODE_SIGN_IDENTITY= build

mkdir "$stage/Payload"
ditto "$stage/DerivedData/Build/Products/Release-iphoneos/Mineute.app" "$stage/Payload/Mineute.app"
ipa="$stage/Mineute-unsigned.ipa"
ditto -c -k --norsrc --keepParent "$stage/Payload" "$ipa"

# Verify the delivered archive, including its layout and executable permissions.
unzip -tq "$ipa"
unzip -q "$ipa" -d "$stage/unpacked"
app="$stage/unpacked/Payload/Mineute.app"
info="$app/Info.plist"
privacy="$app/PrivacyInfo.xcprivacy"
test -x "$app/Mineute"
test -s "$app/Assets.car"
test ! -e "$app/embedded.mobileprovision"
test ! -d "$app/_CodeSignature"
plutil -lint "$info" "$privacy"
check_value() {
  local actual
  actual="$(plutil -extract "$2" raw -o - "$1")"
  if [[ "$actual" != "$3" ]]; then
    echo "Expected $2 to be $3, got $actual" >&2
    exit 1
  fi
}
check_value "$info" CFBundleExecutable Mineute
check_value "$info" CFBundleIdentifier com.haraknic.mineute.ios
check_value "$info" CFBundlePackageType APPL
check_value "$info" CFBundleSupportedPlatforms.0 iPhoneOS
check_value "$info" DTPlatformName iphoneos
version="$(tr -d '\r\n' < VERSION)"
marketing="${version#v}"
check_value "$info" CFBundleShortVersionString "${marketing%%-*}"
check_value "$info" CFBundleVersion 60001
check_value "$info" MineuteVersion "$version"
check_value "$privacy" NSPrivacyAccessedAPITypes.0.NSPrivacyAccessedAPIType NSPrivacyAccessedAPICategoryUserDefaults
check_value "$privacy" NSPrivacyAccessedAPITypes.0.NSPrivacyAccessedAPITypeReasons.0 CA92.1
xcrun lipo "$app/Mineute" -verify_arch arm64
# Both Simulator and device executables can be arm64. Check the Mach-O platform.
xcrun vtool -show-build "$app/Mineute" | grep -E '^[[:space:]]*platform[[:space:]]+IOS[[:space:]]*$'

mkdir -p packages
mv "$ipa" packages/Mineute-unsigned.ipa
shasum -a 256 packages/Mineute-unsigned.ipa
