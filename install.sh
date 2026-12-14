#!/usr/bin/env bash
set -euo pipefail

GITHUB_REPO="jakesmd/hobnob"
INSTALL_DIR="${HOBNOB_INSTALL_DIR:-$HOME/.local/bin}"
VERSION="${HOBNOB_VERSION:-latest}" # stamped at release time

_detect_os() {
    case "$(uname -s)" in
        Darwin) echo "darwin" ;;
        Linux)  echo "linux"  ;;
        *) echo "error: unsupported OS: $(uname -s)" >&2; exit 1 ;;
    esac
}

_detect_arch() {
    case "$(uname -m)" in
        x86_64)         echo "amd64" ;;
        arm64|aarch64)  echo "arm64" ;;
        *) echo "error: unsupported arch: $(uname -m)" >&2; exit 1 ;;
    esac
}

# GitHub redirects latest/download/<file> to the newest release, so "latest"
# needs no API call, whose anonymous rate limit CI runners often hit.
_release_url() {
    if [[ "$VERSION" == "latest" ]]; then
        echo "https://github.com/${GITHUB_REPO}/releases/latest/download"
    else
        echo "https://github.com/${GITHUB_REPO}/releases/download/${VERSION}"
    fi
}

_download() {
    local os arch url tmp
    os="$(_detect_os)"
    arch="$(_detect_arch)"
    url="$(_release_url)/hobnob_${os}_${arch}.tar.gz"
    tmp="$(mktemp -d)"

    echo "Downloading hobnob ${VERSION} (${os}/${arch})..."
    curl -fsSL "$url" | tar -xz -C "$tmp"
    install -m755 "$tmp/hobnob" "$INSTALL_DIR/hobnob"
    rm -rf "$tmp"
    echo "Installed: $("$INSTALL_DIR/hobnob" --version) at $INSTALL_DIR/hobnob"
}

main() {
    if ! command -v curl &>/dev/null; then
        echo "error: curl not found on PATH" >&2
        exit 1
    fi
    mkdir -p "$INSTALL_DIR"
    _download
    echo ""

    # The rest is hobnob's own setup task. Piped in by curl, this script is
    # stdin, so setup reads the terminal; without one it takes its defaults.
    # CI sets up PATH itself, and a pinned release older than --setup has no
    # setup task to run.
    if [[ "${CI:-}" == "true" ]] || ! grep -qa -- --setup "$INSTALL_DIR/hobnob"; then
        return
    elif { : </dev/tty; } 2>/dev/null; then
        "$INSTALL_DIR/hobnob" --setup </dev/tty
    else
        "$INSTALL_DIR/hobnob" --setup --no-input
    fi
}

main
