#!/bin/sh
set -eu

REPO="ayoisaiah/fob"
BINARY="fob"
BASE_URL="https://github.com/${REPO}/releases"
TMP_DIR=""

cleanup() {
  if [ -n "$TMP_DIR" ] && [ -d "$TMP_DIR" ]; then
    rm -rf "$TMP_DIR"
  fi
}

err() {
  printf 'error: %s\n' "$1" >&2
  exit 1
}

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || err "required command not found: $1"
}

usage() {
  cat <<EOF
Install ${BINARY} on Linux or macOS.

Usage:
  curl -fsSL https://raw.githubusercontent.com/${REPO}/master/install.sh | sh
  curl -fsSL https://raw.githubusercontent.com/${REPO}/master/install.sh | sh -s -- [options]

Options:
  -v, --version <version>  Version tag to install (default: latest, or "nightly")
  -d, --dir <path>         Installation directory (default: /usr/local/bin if writable, else ~/.local/bin)
  -h, --help               Show this help message

Environment variables:
  FOB_VERSION              Same as --version
  FOB_INSTALL_DIR          Same as --dir
EOF
}

detect_os() {
  os="$(uname -s)"
  case "$os" in
    Linux) printf 'linux' ;;
    Darwin) printf 'darwin' ;;
    *) err "unsupported operating system: ${os} (supported: Linux, macOS)" ;;
  esac
}

detect_arch() {
  arch="$(uname -m)"
  case "$arch" in
    x86_64 | amd64) printf 'amd64' ;;
    aarch64 | arm64) printf 'arm64' ;;
    *) err "unsupported architecture: ${arch} (supported: amd64, arm64)" ;;
  esac
}

resolve_latest_tag() {
  effective_url="$(curl -fsSLI -o /dev/null -w '%{url_effective}' "${BASE_URL}/latest")" ||
    err "failed to resolve latest release from GitHub"
  tag="${effective_url##*/}"
  case "$tag" in
    v*) printf '%s' "$tag" ;;
    *) err "could not determine latest release tag from ${effective_url}" ;;
  esac
}

default_install_dir() {
  if [ -d /usr/local/bin ] && [ -w /usr/local/bin ]; then
    printf '/usr/local/bin'
  elif [ -n "${HOME:-}" ]; then
    printf '%s/.local/bin' "$HOME"
  else
    err "could not determine install directory; set --dir or FOB_INSTALL_DIR"
  fi
}

find_archive_name() {
  checksums_file="$1"
  tag="$2"
  os="$3"
  arch="$4"

  if [ "$tag" = "nightly" ]; then
    archive="$(awk -v suffix="_${os}_${arch}.tar.gz" '
      index($2, "fob_") == 1 &&
      length($2) >= length(suffix) &&
      substr($2, length($2) - length(suffix) + 1) == suffix {
        print $2
        exit
      }
    ' "$checksums_file")"
  else
    version="${tag#v}"
    expected="fob_${version}_${os}_${arch}.tar.gz"
    archive="$(awk -v file="$expected" '$2 == file { print $2; exit }' "$checksums_file")"
  fi

  [ -n "$archive" ] || err "no release archive found for ${tag} (${os}/${arch})"
  printf '%s' "$archive"
}

verify_checksum() {
  checksums_file="$1"
  archive_path="$2"
  archive_name="$3"

  expected="$(awk -v file="$archive_name" '$2 == file { print $1; exit }' "$checksums_file")"
  [ -n "$expected" ] || err "checksum not found for ${archive_name}"

  if command -v sha256sum >/dev/null 2>&1; then
    actual="$(sha256sum "$archive_path" | awk '{ print $1 }')"
  elif command -v shasum >/dev/null 2>&1; then
    actual="$(shasum -a 256 "$archive_path" | awk '{ print $1 }')"
  else
    err "checksum verification requires sha256sum or shasum"
  fi

  if [ "$expected" != "$actual" ]; then
    err "checksum mismatch for ${archive_name} (expected ${expected}, got ${actual})"
  fi
}

main() {
  version="${FOB_VERSION:-latest}"
  install_dir="${FOB_INSTALL_DIR:-}"

  while [ "$#" -gt 0 ]; do
    case "$1" in
      -v | --version)
        [ "$#" -ge 2 ] || err "missing value for $1"
        version="$2"
        shift 2
        ;;
      --version=*)
        version="${1#--version=}"
        shift
        ;;
      -d | --dir)
        [ "$#" -ge 2 ] || err "missing value for $1"
        install_dir="$2"
        shift 2
        ;;
      --dir=*)
        install_dir="${1#--dir=}"
        shift
        ;;
      -h | --help)
        usage
        exit 0
        ;;
      *)
        err "unknown option: $1 (run with --help for usage)"
        ;;
    esac
  done

  need_cmd curl
  need_cmd tar
  need_cmd awk
  need_cmd mktemp
  need_cmd uname
  need_cmd install

  os="$(detect_os)"
  arch="$(detect_arch)"

  if [ -z "$install_dir" ]; then
    install_dir="$(default_install_dir)"
  fi

  if [ ! -d "$install_dir" ]; then
    mkdir -p "$install_dir" || err "failed to create directory: ${install_dir}"
  fi
  [ -w "$install_dir" ] || err "directory is not writable: ${install_dir} (use --dir or run with sudo)"

  case "$version" in
    latest) tag="$(resolve_latest_tag)" ;;
    nightly | v*) tag="$version" ;;
    *) tag="v${version}" ;;
  esac

  TMP_DIR="$(mktemp -d)"
  trap cleanup EXIT HUP INT TERM

  download_base="${BASE_URL}/download/${tag}"
  checksums_file="${TMP_DIR}/checksums.txt"

  printf 'Downloading %s %s (%s/%s)...\n' "$BINARY" "$tag" "$os" "$arch"
  curl -fsSL "${download_base}/checksums.txt" -o "$checksums_file" ||
    err "failed to download checksums.txt for ${tag}"

  archive="$(find_archive_name "$checksums_file" "$tag" "$os" "$arch")"
  archive_path="${TMP_DIR}/${archive}"

  curl -fsSL "${download_base}/${archive}" -o "$archive_path" ||
    err "failed to download ${archive}"

  verify_checksum "$checksums_file" "$archive_path" "$archive"

  tar -xzf "$archive_path" -C "$TMP_DIR" "$BINARY" ||
    err "failed to extract ${BINARY} from ${archive}"
  [ -f "${TMP_DIR}/${BINARY}" ] || err "extracted binary not found: ${BINARY}"

  install -m 0755 "${TMP_DIR}/${BINARY}" "${install_dir}/${BINARY}" ||
    err "failed to install ${BINARY} to ${install_dir}"

  printf 'Installed %s %s to %s/%s\n' "$BINARY" "$tag" "$install_dir" "$BINARY"

  case ":${PATH:-}:" in
    *":${install_dir}:"*) ;;
    *)
      printf 'Note: %s is not in your PATH. Add it with:\n' "$install_dir"
      # shellcheck disable=SC2016
      printf '  export PATH="%s:$PATH"\n' "$install_dir"
      ;;
  esac
}

main "$@"
