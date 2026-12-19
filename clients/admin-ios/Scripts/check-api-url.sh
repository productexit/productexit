#!/bin/sh
# Build phase: stops the build when PE_API_BASE_URL can't work. Release needs https.
url="${PE_API_BASE_URL}"
config="${SRCROOT}/Config"

if [ "${CONFIGURATION}" = "Debug" ]; then
    if [ -z "$url" ]; then
        echo "error: No API address. Copy Local.xcconfig.example to Local.xcconfig in ${config} and set PE_DEBUG_API_BASE_URL."
        exit 1
    fi
    case "$url" in
        *YOUR-MAC*)
            echo "error: Set PE_DEBUG_API_BASE_URL in ${config}/Local.xcconfig to your Mac's own name or address."
            exit 1 ;;
        http://?* | https://?*) exit 0 ;;
    esac
    echo "error: PE_DEBUG_API_BASE_URL is \"$url\", which is not a full URL. In an .xcconfig, // starts a comment: write http:/\$()/my-mac.local:8080"
    exit 1
fi

case "$url" in
    https://?*) exit 0 ;;
esac
echo "error: A ${CONFIGURATION} build needs an https API address, and PE_API_BASE_URL is \"$url\". Set it in ${config}/Release.xcconfig (as https:/\$()/example.com), or pass PE_API_BASE_URL=https://example.com to xcodebuild."
exit 1
