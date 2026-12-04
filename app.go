// Desktop-app plumbing: bundled tools, single instance, tray icon, opening the UI, cleanup.
package main

import (
	"context"
	_ "embed"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"fyne.io/systray"
)

// addr is fixed because the browser extension hardcodes it (extension/background.js).
const addr = "127.0.0.1:47823"

var version = "dev" // set by build.sh with -ldflags "-X main.version=…"

var (
	//go:embed assets/icon.png
	iconPNG []byte
	//go:embed assets/icon.ico
	iconICO []byte
)

// appCtx is cancelled on quit so running yt-dlp/ffmpeg children are killed with the app.
var appCtx, stopApp = context.WithCancel(context.Background())

var exeExt = map[bool]string{true: ".exe"}[runtime.GOOS == "windows"]

// tool returns the bundled copy of a helper program next to the executable, else the name for a PATH lookup (go run).
func tool(name string) string {
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), "bin", name+exeExt)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return name
}

// dataDir holds the log and the self-updating yt-dlp copy (the install folder may be read-only, e.g. /opt).
func dataDir() string {
	d, err := os.UserCacheDir()
	if err != nil {
		d = os.TempDir()
	}
	d = filepath.Join(d, "Godownloader")
	os.MkdirAll(filepath.Join(d, "bin"), 0o755)
	return d
}

// setupTools fills ytBin and ytArgs and fails if a required program is missing.
func setupTools(data string) error {
	ytBin = tool("yt-dlp")
	if filepath.IsAbs(ytBin) { // bundled: run a user-writable copy so yt-dlp -U can keep up with site changes
		copyPath := filepath.Join(data, "bin", "yt-dlp"+exeExt)
		if _, err := os.Stat(copyPath); err != nil {
			if err := copyFile(ytBin, copyPath); err != nil {
				log.Printf("copy yt-dlp: %v (using the bundled one)", err)
				copyPath = ytBin
			}
		}
		ytBin = copyPath
	}
	ffmpegBin = tool("ffmpeg")
	for _, p := range []string{ytBin, ffmpegBin} {
		if _, err := exec.LookPath(p); err != nil {
			return errors.New(p + " not found: reinstall Godownloader")
		}
	}
	if filepath.IsAbs(ffmpegBin) {
		ytArgs = append(ytArgs, "--ffmpeg-location", ffmpegBin)
	}
	if deno := tool("deno"); filepath.IsAbs(deno) {
		ytArgs = append(ytArgs, "--js-runtimes", "deno:"+deno) // YouTube needs a JS runtime to solve its challenges
	} else if _, err := exec.LookPath("node"); err == nil {
		ytArgs = append(ytArgs, "--js-runtimes", "node")
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err == nil {
		err = out.Close()
	} else {
		out.Close()
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// updateYtDlp keeps the user copy current; sites like YouTube break old versions within weeks.
func updateYtDlp() {
	if !filepath.IsAbs(ytBin) {
		return // a system yt-dlp is the package manager's job
	}
	ctx, cancel := context.WithTimeout(appCtx, 5*time.Minute)
	defer cancel()
	out, err := command(ctx, ytBin, "-U").CombinedOutput()
	log.Printf("yt-dlp -U: %v\n%s", err, out)
}

// command runs a helper that dies with ctx, children included, and has no console window on Windows (proc_*.go).
func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	hideWindow(cmd)
	return cmd
}

func setupLog(data string) {
	path := filepath.Join(data, "godownloader.log")
	if fi, err := os.Stat(path); err == nil && fi.Size() > 5<<20 {
		os.Rename(path, path+".old")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	// file first: on Windows GUI builds stderr is invalid and MultiWriter stops at the first failing writer.
	log.SetOutput(io.MultiWriter(f, os.Stderr))
}

// sweepTemp removes download folders left by a crash or a kill; safe because only one instance runs.
func sweepTemp() {
	dirs, _ := filepath.Glob(filepath.Join(os.TempDir(), "godl-*"))
	for _, d := range dirs {
		os.RemoveAll(d)
	}
}

// alreadyRunning reports whether addr is held by another Godownloader.
func alreadyRunning() bool {
	c := http.Client{Timeout: 2 * time.Second}
	r, err := c.Get("http://" + addr + "/health")
	if err != nil {
		return false
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 64))
	return string(b) == "godownloader"
}

// openUI shows the page in a Chromium app window (looks like a desktop app), else the default browser.
func openUI() {
	url := "http://" + addr + "/"
	for _, b := range browsers() {
		if p, err := exec.LookPath(b); err == nil {
			if err := exec.Command(p, "--app="+url, "--window-size=1000,860").Start(); err == nil {
				return
			}
		}
	}
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	} else {
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		log.Printf("open browser: %v", err)
	}
}

func browsers() []string {
	if runtime.GOOS != "windows" {
		return []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "brave-browser"}
	}
	var out []string
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
		if base := os.Getenv(env); base != "" {
			out = append(out, filepath.Join(base, `Google\Chrome\Application\chrome.exe`), filepath.Join(base, `Microsoft\Edge\Application\msedge.exe`))
		}
	}
	return out
}

// fatal logs and, since a GUI app has no console, also shows the reason to the user (proc_*.go).
func fatal(msg string) {
	log.Print(msg)
	alert(msg + "\n\nLog: " + filepath.Join(dataDir(), "godownloader.log"))
	os.Exit(1)
}

var quitOnce sync.Once

// quit stops downloads, removes their temp files and exits.
func quit() {
	quitOnce.Do(func() {
		stopApp()
		time.Sleep(500 * time.Millisecond) // let killed children release their files (Windows locks open files)
		sweepTemp()
		systray.Quit()
		os.Exit(0)
	})
}

func runTray() {
	systray.Run(func() {
		if runtime.GOOS == "windows" {
			systray.SetIcon(iconICO)
		} else {
			systray.SetIcon(iconPNG)
		}
		systray.SetTitle("Godownloader")
		systray.SetTooltip("Godownloader " + version)
		open := systray.AddMenuItem("Open Godownloader", "Show the window")
		systray.AddSeparator()
		exit := systray.AddMenuItem("Quit", "Stop downloads and exit")
		systray.SetOnTapped(openUI) // left click on Windows
		// onReady must return: on Linux the menu is not served until it does.
		go func() {
			for {
				select {
				case <-open.ClickedCh:
					openUI()
				case <-exit.ClickedCh:
					quit()
				}
			}
		}()
	}, nil)
}

// guard keeps other websites from driving the app: the server only answers its own page.
// Host check blocks DNS rebinding; Sec-Fetch-Site (sent by all current browsers) blocks cross-site requests.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, port, _ := net.SplitHostPort(r.Host)
		if (host != "127.0.0.1" && host != "localhost") || port != strings.Split(addr, ":")[1] {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		site := r.Header.Get("Sec-Fetch-Site")
		page := r.Method == http.MethodGet && r.URL.Path == "/"
		if page && r.URL.RawQuery != "" && (site == "cross-site" || site == "same-site") {
			// A link from another website must not start a lookup by itself (yt-dlp/ffmpeg would fetch an
			// address it chose): move the query into the fragment, which the page only prefills.
			http.Redirect(w, r, "/#"+r.URL.RawQuery, http.StatusSeeOther)
			return
		}
		open := page || r.Method == http.MethodGet && r.URL.Path == "/health"
		if !open && site != "same-origin" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}
