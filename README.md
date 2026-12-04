<p align="center">
  <img src="assets/icon.png" width="96" alt="Godownloader icon">
</p>

<h1 align="center">Godownloader</h1>

<p align="center">
  Download videos from YouTube and most websites as MP4.<br>
  A desktop app for Windows and Linux, with a one-click browser extension.
</p>

<p align="center">
  <a href="https://github.com/jithu2001/Godownloader/releases/latest"><b>⬇ Download the latest release</b></a>
</p>

<p align="center">
  <img src="docs/screenshot.png" width="720" alt="Godownloader showing a video preview and quality choices">
</p>

## Features

- **Works on YouTube and most other sites.** yt-dlp knows about 1,800 sites and also handles plain HLS/DASH streams (`.m3u8`, `.mpd`).
- **Browser extension.** Play a video on any page and click the icon. The extension catches the video stream as the page loads it, so sites yt-dlp doesn't know still work.
- **Pick a quality** from 144p up to 4K, with an estimated file size and a preview thumbnail.
- **Fast downloads.** Streams are fetched 8 pieces at a time, with live speed and progress.
- **Nothing else to install.** yt-dlp, FFmpeg and Deno are bundled, and yt-dlp updates itself each time the app starts.
- **Runs locally.** Downloads go straight from the site to your computer through no outside server. Other websites can't control the app.
- **Light and dark themes**, a keyboard-friendly layout, and a tray icon.

## Download

| System | File | How to install |
|---|---|---|
| **Windows** 10/11 (64-bit) | [`Godownloader-1.0.0-windows-amd64.zip`](https://github.com/jithu2001/Godownloader/releases/download/v1.0.0/Godownloader-1.0.0-windows-amd64.zip) | Unzip anywhere and run `godownloader.exe` |
| **Ubuntu / Debian** (64-bit) | [`godownloader_1.0.0_amd64.deb`](https://github.com/jithu2001/Godownloader/releases/download/v1.0.0/godownloader_1.0.0_amd64.deb) | Double-click it, or `sudo apt install ./godownloader_1.0.0_amd64.deb` |
| **Other Linux** (64-bit) | [`godownloader-1.0.0-linux-amd64.tar.gz`](https://github.com/jithu2001/Godownloader/releases/download/v1.0.0/godownloader-1.0.0-linux-amd64.tar.gz) | `tar -xzf godownloader-*.tar.gz && ./godownloader/godownloader` |

All versions are on the [Releases page](https://github.com/jithu2001/Godownloader/releases).

> **Windows SmartScreen:** the app isn't code-signed yet, so Windows may say *"Windows protected your PC"*. Click **More info → Run anyway**.

## Usage

1. Start **Godownloader**: run `godownloader.exe` on Windows, or open it from the apps menu on Linux. A window opens, and a blue arrow icon appears in the system tray.
2. Paste a link to a page where a video plays and click **Get qualities**.
3. Choose a quality and click **Download MP4**. Your browser saves the file to its Downloads folder.

To quit, use **Quit** in the window header or in the tray menu.

## Browser extension (Chrome, Edge, Brave)

The extension adds a toolbar button that sends the video on the current page to Godownloader. It isn't on the Chrome Web Store, because the store doesn't allow YouTube downloaders, so you load it once yourself:

1. Open `chrome://extensions` (`edge://extensions` in Edge).
2. Turn on **Developer mode**.
3. Click **Load unpacked** and choose the `extension` folder from your install:

   | Install | Folder |
   |---|---|
   | Windows zip | `Godownloader\extension` in the folder you unzipped it into |
   | `.deb` | `/opt/godownloader/extension` |
   | `.tar.gz` | `godownloader/extension` in the folder you unpacked it into |

4. Pin the **Godownloader** icon from the puzzle-piece menu.

Then play a video on any page and click the icon. The badge shows how many streams were found. Godownloader must be running.

Don't move or delete the folder after loading it. Chrome reads the extension from there every time it starts.

## Limitations

- Videos protected by DRM (Netflix, Prime Video, Disney+, and so on) can't be downloaded.
- Sites that require a login may fail, because your browser cookies aren't passed to the app.
- On a page with several videos, the extension picks the first stream it saw.
- 64-bit (x86-64) only: there are no ARM builds yet.
- The extension only works while the app is running. The app doesn't start automatically when you log in.

## Building from source

You need **Go 1.27+**, plus `curl`, `tar`, `xz`, `unzip`, `zip` and `dpkg-deb` (all standard on Ubuntu/Debian). To also build the Windows installer, install NSIS (`sudo apt install nsis`).

```bash
git clone https://github.com/jithu2001/Godownloader.git
cd Godownloader
./build.sh 1.0.0
```

`build.sh` downloads pinned versions of yt-dlp and Deno, plus the current FFmpeg 8.1 build, and checks each against its published SHA-256 checksum. It then runs the tests, builds both systems without cgo, and writes the packages to `dist/`:

```
dist/godownloader_1.0.0_amd64.deb
dist/godownloader-1.0.0-linux-amd64.tar.gz
dist/Godownloader-1.0.0-windows-amd64.zip
dist/Godownloader-1.0.0-setup.exe        (only when NSIS is installed)
```

### Development

With `yt-dlp`, `ffmpeg` (7.1+) and `node` on your `PATH`:

```bash
go run .              # opens the window, adds the tray icon
go run . --background # tray only
go test ./...
```

The app serves its page at `http://127.0.0.1:47823`. The extension expects this fixed address.

### Project layout

| Path | What it is |
|---|---|
| `main.go` | HTTP handlers: quality lookup, download jobs, progress, file delivery, thumbnails |
| `app.go` | Desktop plumbing: bundled tools, single instance, tray, request guard, cleanup |
| `proc_windows.go`, `proc_other.go` | Hidden console windows on Windows and killing whole process trees |
| `index.html` | The user interface (embedded in the binary) |
| `extension/` | Chrome extension (Manifest V3) |
| `packaging/` | `.desktop` file, NSIS installer script and the end-user README |
| `tools/mkicon/` | Generates `assets/icon.png` and `assets/icon.ico` |
| `build.sh` | Fetches tools, builds and packages everything |

## Legal

Only download videos you own or have permission to save, and respect each site's terms of service and your local copyright law.

Godownloader bundles [yt-dlp](https://github.com/yt-dlp/yt-dlp) (Unlicense), [FFmpeg](https://ffmpeg.org) (GPL v3, builds from [BtbN/FFmpeg-Builds](https://github.com/BtbN/FFmpeg-Builds)) and [Deno](https://deno.com) (MIT). Their licenses are in the `licenses` folder of each package.
