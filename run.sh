#!/bin/sh
# Fetches one fixed version of doorlet into your own cache folder, checks it,
# and runs it. No administrator rights. All code is inside functions, so that a
# download cut short runs nothing.
set -eu

version='@VERSION@'
sums='@SUMS@'

main() {
    base=${DOORLET_BASE:-https://github.com/Ifitpossible/doorlet/releases/download/$version}
    cache=${DOORLET_CACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/doorlet}

    case $(uname -s) in
        Linux) os=linux ;;
        Darwin) os=darwin ;;
        MINGW* | MSYS* | CYGWIN*) stop 'this line is for macOS and Linux. On Windows, also in Git Bash, use:
  powershell -c "irm https://github.com/Ifitpossible/doorlet/releases/latest/download/run.ps1 | iex"' ;;
        *) stop "this system is not supported: $(uname -s)" ;;
    esac
    case $(uname -m) in
        x86_64 | amd64) arch=amd64 ;;
        aarch64 | arm64) arch=arm64 ;;
        armv6l | armv7l | armv8l) arch=arm ;;
        i386 | i686) arch=386 ;;
        *) stop "this processor is not supported: $(uname -m)" ;;
    esac
    name=doorlet-$os-$arch

    want=$(echo "$sums" | awk -v name="$name" '$2 == name { print $1 }')
    [ ${#want} -eq 64 ] || stop "no checksum for $name"

    mask=$(umask)
    umask 077
    mkdir -p "$cache"
    cache=$(cd "$cache" && pwd -P)
    # Nobody else may be able to swap the program between the check and the run.
    [ -O "$cache" ] || stop "$cache belongs to somebody else"
    case $(ls -ld "$cache") in
        ?????w* | ????????w*) stop "others can change $cache (fix: chmod 700)" ;;
    esac

    program=$cache/$name
    if [ ! -f "$program" ] || [ "$(sum "$program")" != "$want" ]; then
        echo "Downloading doorlet $version from $base ..."
        new=$(mktemp "$cache/new.XXXXXX")
        trap 'rm -f "$new"' EXIT
        trap 'exit 1' HUP INT TERM
        get "$base/$name" "$new"
        [ "$(sum "$new")" = "$want" ] || stop "the download does not match its checksum; nothing was run"
        chmod 700 "$new"
        mv -f "$new" "$program"
        trap - EXIT HUP INT TERM
    fi
    export DOORLET_CACHE="$cache"
    umask "$mask" # For the files that commands make.
    case ${1-} in
        pair | call | moved | forget) ;; # These read what is piped to them.
        # After "curl ... | sh" the input is this script, so ask the terminal.
        *) if [ ! -t 0 ] && (: </dev/tty) 2>/dev/null; then exec "$program" "$@" </dev/tty; fi ;;
    esac
    exec "$program" "$@"
}

stop() {
    echo "doorlet: $1" >&2
    exit 1
}

get() {
    if command -v curl >/dev/null 2>&1; then
        case $1 in https:*) only='=https' ;; *) only='=http,https' ;; esac
        curl -fsSL --proto "$only" --proto-redir "$only" -o "$2" "$1" || stop "cannot download $1"
    elif command -v wget >/dev/null 2>&1; then
        wget -q -O "$2" "$1" || stop "cannot download $1"
    else
        stop "curl or wget is needed"
    fi
}

sum() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$1" | cut -d' ' -f1
    elif command -v shasum >/dev/null 2>&1; then
        shasum -a 256 "$1" | cut -d' ' -f1
    elif command -v openssl >/dev/null 2>&1; then
        openssl dgst -sha256 "$1" | sed 's/.* //'
    else
        stop "no tool to check SHA-256 (sha256sum, shasum or openssl)"
    fi
}

{ main "$@"; exit; }
