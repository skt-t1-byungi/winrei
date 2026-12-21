#!/bin/sh
# Only run on a reviewed candidate with a dedicated, already approved test PC.
set -eu
if [ "$#" -ne 2 ] || [ "$1" != "--target" ] || [ -z "$2" ]; then
    echo 'usage: check-pair.sh --target PAIRED_TEST_DEVICE_ID' >&2
    exit 2
fi
target=$2
cd "$(dirname "$0")"
umask 077
out=$(mktemp -d "${TMPDIR:-/tmp}/winrei-pair.XXXXXXXX")
echo "Keep for status lookup and review: $out"
project="$out/작업 공간"
mkdir "$project"
cp console/main.go "$project/"
paired() {
    op=$1
    shift
    winrei "$op" --project "$project" --target "$target" "$@"
}

# A fresh source copy, one equal-length edit, then an unchanged run.
paired run --json -- go build -o console.exe main.go
paired pull --out "$out/returned.go" main.go
cmp "$project/main.go" "$out/returned.go"
sed 's/console-A/console-B/' console/main.go > "$project/main.go"
paired run --json -- go build -o console.exe main.go
printf '%s\n' 'console-B ["한 글" "" "\"quoted\""]' > "$out/want"
paired run --raw -- '.\console.exe' '한 글' '' '"quoted"' > "$out/stdout" 2> "$out/stderr" || {
    echo "inspect $out/stderr before taking further action" >&2
    exit 1
}
cmp "$out/want" "$out/stdout"
test ! -s "$out/stderr"

code=0
paired exec --raw -- '.\console.exe' --fail > "$out/stdout7" 2> "$out/stderr7" || code=$?
printf '%s\n' 'console-B ["--fail"]' > "$out/want7"
printf '%s\n' 'expected failure' > "$out/wantErr7"
if [ "$code" -ne 7 ]; then
    echo "inspect $out/stderr7 before taking further action" >&2
    echo "expected exit 7, got $code" >&2
    exit 1
fi
cmp "$out/want7" "$out/stdout7"
cmp "$out/wantErr7" "$out/stderr7"
echo 'Console bytes, edited output, argument boundaries and exit codes matched.'
