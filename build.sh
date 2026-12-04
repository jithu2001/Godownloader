#!/usr/bin/env bash
# Builds Godownloader for Linux and Windows (amd64) with yt-dlp, ffmpeg and deno bundled, then packages it:
#   dist/godownloader_<v>_amd64.deb          Debian/Ubuntu installer
#   dist/godownloader-<v>-linux-amd64.tar.gz  any Linux distro (unpack and run)
#   dist/Godownloader-<v>-windows-amd64.zip   Windows portable
#   dist/Godownloader-<v>-setup.exe           Windows installer (only if makensis is installed: apt install nsis)
# Usage: ./build.sh [version]     Needs: go, curl, sha256sum, tar, xz, unzip, zip, dpkg-deb
set -euo pipefail
cd "$(dirname "$0")"

VERSION="${1:-1.0.0}"
YTDLP_VERSION="2026.11.23"
DENO_VERSION="v2.9.8"
# FFmpeg-Builds keeps only rolling "latest" assets (dated builds are pruned), so this is verified, not pinned.
FFMPEG_BASE="https://github.com/BtbN/FFmpeg-Builds/releases/download/latest"
FFMPEG_LINUX="ffmpeg-n8.1-latest-linux64-gpl-8.1"
FFMPEG_WIN="ffmpeg-n8.1-latest-win64-gpl-8.1"

CACHE=build/cache STAGE=build/stage DIST=dist
mkdir -p "$CACHE" "$DIST"
rm -rf "$STAGE"

# fetch URL FILE: download once into the cache.
fetch() { [[ -s "$CACHE/$2" ]] || { echo "↓ $2"; curl -fsSL --retry 3 -o "$CACHE/$2.part" "$1" && mv "$CACHE/$2.part" "$CACHE/$2"; }; }
# verify FILE SUMSFILE: the hash on FILE's line, or the only hash in a one-file sums file (deno), must match.
verify() {
	local want got
	want=$(awk -v f="$1" '$2 == f || $2 == "*" f { print $1; exit }' "$CACHE/$2")
	[[ -n "$want" ]] || want=$(grep -oiE '[0-9a-f]{64}' "$CACHE/$2" | head -1)
	got=$(sha256sum "$CACHE/$1" | cut -d' ' -f1)
	if [[ "${want,,}" != "$got" ]]; then echo "checksum mismatch for $1" >&2; rm -f "$CACHE/$1"; exit 1; fi
	echo "✓ $1"
}

echo "== Downloading bundled tools"
YT="https://github.com/yt-dlp/yt-dlp/releases/download/$YTDLP_VERSION"
fetch "$YT/SHA2-256SUMS" "yt-dlp-$YTDLP_VERSION.sums"
fetch "$YT/yt-dlp_linux" "yt-dlp_linux-$YTDLP_VERSION" && cp "$CACHE/yt-dlp_linux-$YTDLP_VERSION" "$CACHE/yt-dlp_linux"
fetch "$YT/yt-dlp.exe" "yt-dlp-$YTDLP_VERSION.exe" && cp "$CACHE/yt-dlp-$YTDLP_VERSION.exe" "$CACHE/yt-dlp.exe"
verify yt-dlp_linux "yt-dlp-$YTDLP_VERSION.sums"
verify yt-dlp.exe "yt-dlp-$YTDLP_VERSION.sums"
fetch "https://raw.githubusercontent.com/yt-dlp/yt-dlp/$YTDLP_VERSION/LICENSE" "yt-dlp-LICENSE"

DENO="https://github.com/denoland/deno/releases/download/$DENO_VERSION"
for t in x86_64-unknown-linux-gnu x86_64-pc-windows-msvc; do
	fetch "$DENO/deno-$t.zip" "deno-$DENO_VERSION-$t.zip"
	fetch "$DENO/deno-$t.zip.sha256sum" "deno-$DENO_VERSION-$t.zip.sha256sum"
	verify "deno-$DENO_VERSION-$t.zip" "deno-$DENO_VERSION-$t.zip.sha256sum"
done
fetch "https://raw.githubusercontent.com/denoland/deno/$DENO_VERSION/LICENSE.md" "deno-LICENSE.md"

rm -f "$CACHE/ffmpeg.sums" # rolling release: always re-check against today's sums
fetch "$FFMPEG_BASE/checksums.sha256" "ffmpeg.sums"
for f in "$FFMPEG_LINUX.tar.xz" "$FFMPEG_WIN.zip"; do
	fetch "$FFMPEG_BASE/$f" "$f"
	if ! verify "$f" ffmpeg.sums 2>/dev/null; then # stale cached copy of a rolling asset: fetch again once
		fetch "$FFMPEG_BASE/$f" "$f" && verify "$f" ffmpeg.sums
	fi
done

# stage OS DIR: lay out the app folder (executable + bin/ + extension/ + licenses/).
stage() {
	local os=$1 dir=$2 ext="" ldflags="-s -w -X main.version=$VERSION"
	[[ $os == windows ]] && ext=.exe ldflags="$ldflags -H windowsgui"
	echo "== Building $os"
	mkdir -p "$dir/bin" "$dir/licenses"
	CGO_ENABLED=0 GOOS=$os GOARCH=amd64 go build -trimpath -ldflags "$ldflags" -o "$dir/godownloader$ext" .
	cp -r extension "$dir/extension"
	cp packaging/README.txt "$dir/README.txt"
	cp "$CACHE/yt-dlp-LICENSE" "$dir/licenses/yt-dlp-LICENSE.txt"
	cp "$CACHE/deno-LICENSE.md" "$dir/licenses/deno-LICENSE.md"
	local tmp; tmp=$(mktemp -d)
	if [[ $os == linux ]]; then
		install -m755 "$CACHE/yt-dlp_linux" "$dir/bin/yt-dlp"
		unzip -q -o "$CACHE/deno-$DENO_VERSION-x86_64-unknown-linux-gnu.zip" -d "$dir/bin"
		tar -xJf "$CACHE/$FFMPEG_LINUX.tar.xz" -C "$tmp"
		install -m755 "$tmp/$FFMPEG_LINUX/bin/ffmpeg" "$tmp/$FFMPEG_LINUX/bin/ffprobe" "$dir/bin/"
		cp "$tmp/$FFMPEG_LINUX/LICENSE.txt" "$dir/licenses/ffmpeg-LICENSE.txt"
	else
		cp "$CACHE/yt-dlp.exe" "$dir/bin/yt-dlp.exe"
		cp assets/icon.ico "$dir/icon.ico"
		unzip -q -o "$CACHE/deno-$DENO_VERSION-x86_64-pc-windows-msvc.zip" -d "$dir/bin"
		unzip -q "$CACHE/$FFMPEG_WIN.zip" -d "$tmp"
		cp "$tmp/$FFMPEG_WIN/bin/ffmpeg.exe" "$tmp/$FFMPEG_WIN/bin/ffprobe.exe" "$dir/bin/"
		cp "$tmp/$FFMPEG_WIN/LICENSE.txt" "$dir/licenses/ffmpeg-LICENSE.txt"
	fi
	rm -rf "$tmp"
	chmod 755 "$dir/bin/"*
}

go test ./...
stage linux "$STAGE/linux/godownloader"
stage windows "$STAGE/windows/Godownloader"

echo "== Packaging"
tar -C "$STAGE/linux" -czf "$DIST/godownloader-$VERSION-linux-amd64.tar.gz" godownloader
(cd "$STAGE/windows" && rm -f "../../../$DIST/Godownloader-$VERSION-windows-amd64.zip" && zip -qr "../../../$DIST/Godownloader-$VERSION-windows-amd64.zip" Godownloader)

# .deb: app in /opt, launcher in /usr/bin, menu entry and icon.
DEB="$STAGE/deb"
mkdir -p "$DEB/DEBIAN" "$DEB/opt" "$DEB/usr/bin" "$DEB/usr/share/applications" "$DEB/usr/share/icons/hicolor/256x256/apps"
cp -r "$STAGE/linux/godownloader" "$DEB/opt/godownloader"
ln -s /opt/godownloader/godownloader "$DEB/usr/bin/godownloader"
cp packaging/godownloader.desktop "$DEB/usr/share/applications/"
cp assets/icon.png "$DEB/usr/share/icons/hicolor/256x256/apps/godownloader.png"
cat >"$DEB/DEBIAN/control" <<EOF
Package: godownloader
Version: $VERSION
Section: video
Priority: optional
Architecture: amd64
Maintainer: Godownloader <noreply@localhost>
Installed-Size: $(du -sk "$DEB" | cut -f1)
Recommends: xdg-utils
Description: Download videos from YouTube and most websites
 Paste a link or use the browser extension, pick a quality and save the video
 as MP4. Bundles yt-dlp, ffmpeg and deno.
EOF
dpkg-deb --root-owner-group --build "$DEB" "$DIST/godownloader_${VERSION}_amd64.deb" >/dev/null

if command -v makensis >/dev/null; then
	makensis -V2 -DVERSION="$VERSION" -DSRC="$(pwd)/$STAGE/windows/Godownloader" -DICON="$(pwd)/assets/icon.ico" \
		-DOUT="$(pwd)/$DIST/Godownloader-$VERSION-setup.exe" packaging/installer.nsi
else
	echo "!! makensis not found: skipped the Windows installer (sudo apt install nsis). The portable zip is built."
fi

echo "== Done"
ls -lh "$DIST"
