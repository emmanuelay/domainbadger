#!/usr/bin/env bash
# Runs domainbadger against real registries and checks the answers.
#
#   scripts/live-test.sh                 use the whois version in go.mod
#   scripts/live-test.sh ../whois        use a local checkout of emmanuelay/whois
#   scripts/live-test.sh whois@v0.2.0    use a released version of emmanuelay/whois
#
# go.mod is never changed. Set DELAY (ms) to change the pace, default 1500.
set -euo pipefail
cd "$(dirname "$0")/.."

repo=$PWD
source=${1:-}
delay=${DELAY:-1500}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

case $source in
"") go build -o "$tmp/domainbadger" . ;;
whois@*)
	cp go.mod "$tmp/go.mod" && cp go.sum "$tmp/go.sum"
	go mod edit -require="github.com/emmanuelay/whois@${source#whois@}" "$tmp/go.mod"
	go build -mod=mod -modfile="$tmp/go.mod" -o "$tmp/domainbadger" .
	;;
*)
	whois=$(cd "$source" && pwd)
	(cd "$tmp" && go work init "$repo" "$whois")
	GOWORK="$tmp/go.work" go build -o "$tmp/domainbadger" .
	;;
esac
echo "whois package: $(go version -m "$tmp/domainbadger" | awk '$2 == "github.com/emmanuelay/whois" {print $3}') ${source:+($source)}"

failed=0
report() { # ok|FAIL, description
	printf '%-5s %s\n' "$1" "$2"
	[ "$1" = ok ] || failed=$((failed + 1))
}

# expect <domain> <registered|available|for sale> <output file>
expect() {
	local row text
	case $2 in
	registered) text=🛑 ;;
	available) text=✅ ;;
	"for sale") text="EUR " ;; # the demo domain has a price
	esac
	row=$(grep -F "│ $1 " "$3" || true)
	if [[ $row == *"$text"* ]]; then
		report ok "$1 is $2"
	else
		report FAIL "$1 should be $2, got: ${row:-no result}"
	fi
}

# rejects <tld> <expected message>
rejects() {
	local out
	if out=$("$tmp/domainbadger" -t "$1" hello 2>&1); then
		report FAIL "TLD \"$1\" should be rejected"
	elif [[ $out == *"$2"* ]]; then
		report ok "TLD \"$1\" is rejected"
	else
		report FAIL "TLD \"$1\" should give '$2', got: $out"
	fi
}

free="zzlivetest$(date +%s)"
tlds="com se nl de ch li io dev co.uk jp"
suffixes="za.com com.se" # have another registry than their parent

echo "Looking up names, this takes a while ..."
# --details, so that the registries are asked instead of DNS
"$tmp/domainbadger" --details -d "$delay" -t "$(echo $tlds | tr ' ' ,)" google "$free" >"$tmp/names" 2>/dev/null &
"$tmp/domainbadger" --details -d "$delay" -t "$(echo $suffixes | tr ' ' ,)" "$free" >"$tmp/suffixes" 2>/dev/null &
wait
"$tmp/domainbadger" --details -d "$delay" -t com za kr >"$tmp/zones" 2>/dev/null || true
"$tmp/domainbadger" -d "$delay" -t nl example >"$tmp/forsale" 2>/dev/null || true

echo; echo "=== Output from domainbadger"
cat "$tmp/names" "$tmp/suffixes" "$tmp/zones" "$tmp/forsale"

echo; echo "=== Checks"
echo "Registered and free names"
for tld in $tlds; do
	expect "google.$tld" registered "$tmp/names"
	expect "$free.$tld" available "$tmp/names"
done
for tld in $suffixes; do expect "$free.$tld" available "$tmp/suffixes"; done

echo; echo "Names that are also suffixes"
expect za.com registered "$tmp/zones"
expect kr.com registered "$tmp/zones"

echo; echo "For sale"
expect example.nl "for sale" "$tmp/forsale"

echo; echo "Suffixes that must be rejected"
rejects gr "unsupported TLD"
rejects google.com "invalid TLD"
rejects zzzz "invalid TLD"

echo
if [ "$failed" -gt 0 ]; then
	echo "$failed failed. A registry may be throttling, so try again with a higher DELAY."
	exit 1
fi
echo "All passed"
