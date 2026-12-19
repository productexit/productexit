#!/bin/sh
# Fails the build when the API's address is missing or can't work. A build phase runs it.
# APIConfiguration in ProductExitKit checks again at launch.
url="$PE_API_BASE_URL"

fail() {
	echo "error: $1"
	exit 1
}

if [ "$CONFIGURATION" = Release ]; then
	how="Pass PE_RELEASE_API_BASE_URL=https://... to xcodebuild. See clients/mobile/ios/README.md."
else
	how="Set PE_DEBUG_API_BASE_URL in Config/Local.xcconfig. See clients/mobile/ios/README.md."
fi

case "$url" in
"") fail "The API base URL isn't set. $how" ;;
http: | https:) fail "The API base URL was cut off at //, which starts a comment in an .xcconfig file. Write http:/\$()/ instead." ;;
esac

case "$CONFIGURATION:$url" in
Release:https://?* | Debug:https://?* | Debug:http://?*) ;;
Release:*) fail "A Release build needs an https API base URL, not '$url'. $how" ;;
*) fail "The API base URL must start with http:// or https://, not '$url'. $how" ;;
esac

# Only a scheme, host and port.
host=${url#*://}
case "${host%/}" in
"" | */* | *\?* | *\#* | *@* | *\ *) fail "The API base URL must be only a scheme, host and port, not '$url'. $how" ;;
localhost | localhost:* | 127.*) fail "On a phone, '$url' is the phone itself. Use the Mac's .local name or its address on your network. $how" ;;
esac
