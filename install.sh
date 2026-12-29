#!/bin/sh
# Installs oac from a release of open-agentic-canvas:
#
#   curl -fsSL https://raw.githubusercontent.com/NemetonCollective/open-agentic-canvas/main/install.sh | sh
#
# OAC_VERSION   the release to install, such as v0.1.0; the newest without it
# OAC_BIN_DIR   where oac goes; $HOME/.local/bin without it
# OAC_BASE_URL  where the releases are, for a mirror
#
# It asks for no privileges and changes no shell profile.

# Everything is in functions and the last line starts them: a download cut short runs nothing.

set -eu

say() {
	printf '%s\n' "$*"
}

die() {
	printf 'oac install: %s\n' "$*" >&2
	exit 1
}

has() {
	command -v "$1" >/dev/null 2>&1
}

# platform prints the part of the archive's name that says what it runs on.
platform() {
	system=$(uname -s)
	machine=$(uname -m)
	case $system in
	Linux) system=linux ;;
	Darwin) system=darwin ;;
	MINGW* | MSYS* | CYGWIN*) die "Windows is not supported: run this inside WSL" ;;
	*) die "there is no release for $system: oac runs on Linux and macOS" ;;
	esac
	case $machine in
	x86_64 | amd64) machine=amd64 ;;
	aarch64 | arm64) machine=arm64 ;;
	*) die "there is no release for $machine: oac runs on amd64 and arm64" ;;
	esac
	# Under Rosetta, uname names the processor it imitates.
	if [ "$system" = darwin ] && [ "$(sysctl -n hw.optional.arm64 2>/dev/null)" = 1 ]; then
		machine=arm64
	fi
	printf '%s_%s\n' "$system" "$machine"
}

# download saves an address into a file. The downloader says what went wrong.
download() {
	if has curl; then
		curl -fsSL -o "$2" "$1"
	else
		wget -q -O "$2" "$1"
	fi
}

# landing prints where an address leads after its redirections.
landing() {
	if has curl; then
		curl -fsSL -o /dev/null -w '%{url_effective}' "$1"
	else
		# wget only tells in the headers it received.
		headers=$(wget -S -O /dev/null "$1" 2>&1) || return 1
		printf '%s\n' "$headers" | sed -n 's/^ *[Ll]ocation: *\([^ ]*\).*/\1/p' | tail -n 1
	fi
}

# newest prints the tag of the latest release, without an API that asks for a token.
newest() {
	address=$(landing "$1/releases/latest") || die "cannot reach $1/releases/latest"
	case $address in
	*/releases/tag/*) printf '%s\n' "${address##*/tag/}" | tr -d '\r' ;;
	*) die "there is no published release at $1/releases" ;;
	esac
}

checksum() {
	if has sha256sum; then
		sha256sum "$1"
	else
		shasum -a 256 "$1"
	fi | awk '{ print $1 }'
}

# verify refuses a file whose checksum is not the one the release lists for it.
verify() {
	expected=$(awk -v name="$2" '$2 == name || $2 == "*" name { print $1 }' "$3")
	[ -n "$expected" ] || die "SHA256SUMS does not list $2: nothing was installed"
	actual=$(checksum "$1")
	[ "$actual" = "$expected" ] ||
		die "the checksum of $2 is wrong (expected $expected, got $actual): nothing was installed"
}

require() {
	has curl || has wget || die "curl or wget is needed"
	has sha256sum || has shasum || die "sha256sum or shasum is needed to check the download"
	for tool in awk sed tail tr tar gzip mktemp uname mkdir cp chmod mv rm; do
		has "$tool" || die "$tool is needed"
	done
}

# destination prints the folder to install in, as an absolute path.
destination() {
	folder=${OAC_BIN_DIR:-}
	if [ -z "$folder" ]; then
		[ -n "${HOME:-}" ] || die "HOME is not set: say where to install with OAC_BIN_DIR"
		folder=$HOME/.local/bin
	fi
	case $folder in
	/*) ;;
	*) folder=$(pwd)/$folder ;;
	esac
	printf '%s\n' "${folder%/}"
}

# The browsers that oac looks for by itself.
browser() {
	if [ -n "${OAC_CHROMIUM:-}" ]; then
		command -v "$OAC_CHROMIUM"
		return
	fi
	for name in chromium chromium-browser google-chrome google-chrome-stable; do
		if has "$name"; then
			command -v "$name"
			return
		fi
	done
	[ "$(uname -s)" = Darwin ] || return 1
	for folder in /Applications "${HOME:-}/Applications"; do
		for app in "Google Chrome" Chromium "Microsoft Edge"; do
			if [ -x "$folder/$app.app/Contents/MacOS/$app" ]; then
				printf '%s\n' "$folder/$app.app/Contents/MacOS/$app"
				return
			fi
		done
	done
	return 1
}

report_path() {
	case ":${PATH:-}:" in
	*":$1:"*)
		found=$(command -v oac || true)
		if [ -n "$found" ] && [ "$found" != "$1/oac" ]; then
			say "Another oac comes first on your PATH: $found"
		fi
		;;
	*)
		say "$1 is not on your PATH. Add this line to your shell's profile (~/.profile, ~/.bashrc or ~/.zshrc):"
		say "  export PATH=\"$1:\$PATH\""
		;;
	esac
}

report_browser() {
	if found=$(browser); then
		say "Browser: $found"
	else
		say "No Chromium or Chrome was found, and oac needs one to take screenshots and check designs. \`oac doctor\` says how to install it on this system."
	fi
}

clean() {
	rm -rf "${work:-}"
	rm -f "${staged:-}"
}

main() {
	require
	base=${OAC_BASE_URL:-https://github.com/NemetonCollective/open-agentic-canvas}
	base=${base%/}
	target=$(platform)
	folder=$(destination)
	tag=${OAC_VERSION:-}
	[ -n "$tag" ] || tag=$(newest "$base")
	case $tag in
	'' | *[!A-Za-z0-9._+-]*) die "\"$tag\" is not the name of a release, such as v0.1.0" ;;
	esac

	work=
	staged=
	trap clean EXIT
	# A signal ends the script through the trap above.
	trap 'exit 130' HUP INT TERM
	work=$(mktemp -d "${TMPDIR:-/tmp}/oac-install.XXXXXX") || die "cannot make a temporary folder"

	archive=oac_${tag}_$target.tar.gz
	from=$base/releases/download/$tag
	say "Downloading oac $tag for $target"
	download "$from/$archive" "$work/$archive" ||
		die "cannot download $from/$archive: see the releases at $base/releases"
	download "$from/SHA256SUMS" "$work/SHA256SUMS" ||
		die "cannot download $from/SHA256SUMS, so the download cannot be checked: nothing was installed"
	verify "$work/$archive" "$archive" "$work/SHA256SUMS"
	tar -xzf "$work/$archive" -C "$work" oac || die "$archive holds no oac"

	mkdir -p "$folder" || die "cannot make $folder"
	[ ! -d "$folder/oac" ] || die "$folder/oac is a folder: move it away, or set OAC_BIN_DIR"
	# A new file renamed over the old one: a running oac keeps its own, and no half file is left.
	staged=$folder/.oac.new.$$
	cp "$work/oac" "$staged" || die "cannot write in $folder: set OAC_BIN_DIR to a folder of yours"
	chmod 755 "$staged"
	version=$("$staged" version) || die "the downloaded oac does not run on this system: nothing was installed"
	mv -f "$staged" "$folder/oac" || die "cannot put oac in $folder"

	say "oac $version installed in $folder/oac"
	report_path "$folder"
	report_browser
	say "Next, in your project:"
	say "  oac init"
	say "  oac open"
}

main "$@"
