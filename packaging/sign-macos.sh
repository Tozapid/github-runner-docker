#!/bin/bash
# Signs an application for macOS. With a Developer ID certificate in the
# environment it is also notarized by Apple, otherwise the signature is ad hoc.
set -euo pipefail

app="${1:?application}"

if [[ -z "${CERTIFICATE:-}" ]]; then
  codesign --force --deep --sign - "$app"
  exit 0
fi

tmp="$(mktemp -d)"
keychain="$tmp/signing.keychain-db"
trap 'security delete-keychain "$keychain" 2>/dev/null || true; rm -rf "$tmp"' EXIT
password="$(uuidgen)"
security create-keychain -p "$password" "$keychain"
security set-keychain-settings -t 3600 "$keychain"
security unlock-keychain -p "$password" "$keychain"
base64 --decode <<< "$CERTIFICATE" > "$tmp/certificate.p12"
security import "$tmp/certificate.p12" -k "$keychain" -P "$CERTIFICATE_PASSWORD" -T /usr/bin/codesign
security set-key-partition-list -S apple-tool:,apple: -s -k "$password" "$keychain" > /dev/null
# codesign looks for the chain of the certificate in the search list.
security list-keychains -d user -s "$keychain" login.keychain-db

identity="$(security find-identity -v -p codesigning "$keychain" | awk '/Developer ID Application/ { print $2; exit }')"
[[ -n "$identity" ]] || { echo "No Developer ID Application certificate" >&2; exit 1; }
codesign --force --deep --options runtime --timestamp --keychain "$keychain" --sign "$identity" "$app"

ditto -c -k --keepParent "$app" "$tmp/app.zip"
xcrun notarytool submit "$tmp/app.zip" --wait --timeout 30m \
  --apple-id "$APPLE_ID" --team-id "$APPLE_TEAM_ID" --password "$APPLE_APP_PASSWORD" | tee "$tmp/result"
grep -q 'status: Accepted' "$tmp/result" || { echo "Not notarized" >&2; exit 1; }
xcrun stapler staple "$app"
echo "notarized=true" >> "${GITHUB_OUTPUT:-/dev/null}"
