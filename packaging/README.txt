Godownloader
============

Download videos from YouTube and most websites as MP4.

Start
-----
Windows: Start menu > Godownloader (or run Godownloader.exe in the portable folder).
Linux:   Applications menu > Godownloader (or run ./godownloader in the unpacked folder).

The app opens in a window and keeps running in the system tray (the blue arrow icon).
Use "Quit" in the window header or the tray menu to stop it.

Browser extension (optional, Chrome / Edge / Brave)
---------------------------------------------------
Lets you download the video on the page you are watching with one click, including
sites that only stream video (HLS/DASH).

1. Open chrome://extensions (edge://extensions in Edge).
2. Turn on "Developer mode".
3. Click "Load unpacked" and choose the "extension" folder inside the Godownloader
   install folder:
     Windows: %LOCALAPPDATA%\Programs\Godownloader\extension
     Linux:   /opt/godownloader/extension
4. Play a video on any site, then click the Godownloader icon in the toolbar.
   Godownloader must be running.

Notes
-----
- Only download videos you have the right to save.
- Videos protected by DRM (Netflix, Prime Video, ...) cannot be downloaded.
- The downloader (yt-dlp) updates itself automatically when the app starts.
- Log file: %LOCALAPPDATA%\Godownloader\godownloader.log (Windows),
            ~/.cache/Godownloader/godownloader.log (Linux).

Bundled software: yt-dlp (Unlicense), FFmpeg (GPL v3), Deno (MIT). See the licenses folder.
FFmpeg source code: the bundled build comes from https://github.com/BtbN/FFmpeg-Builds
(build scripts) using FFmpeg release 8.1 from https://ffmpeg.org/download.html.
