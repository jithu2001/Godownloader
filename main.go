// Godownloader: paste a video page link (YouTube or other sites) in the web page, pick a quality, get the video file back.
// Downloading is delegated to yt-dlp, which keeps up with YouTube's frequent changes.
package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed index.html
var page []byte

// shortcut: a page with several videos yields only its first one; add a video picker if pages like that matter.
var ytArgs = []string{"--no-playlist", "--playlist-items", "1"} // setupTools adds tool locations

var ytBin, ffmpegBin string // set by setupTools

// isWebURL accepts any http(s) link; yt-dlp knows ~1800 sites and falls back to scanning the page for a video.
// shortcut: no block on private/LAN addresses; fine because the server only listens on localhost and guard
// rejects other websites, so only the user can submit links. Add one before ever listening beyond localhost.
func isWebURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != ""
}

// refArgs passes the page a sniffed stream came from; many video hosts refuse requests without it.
func refArgs(r *http.Request) []string {
	if ref := strings.TrimSpace(r.FormValue("referer")); isWebURL(ref) {
		return []string{"--referer", ref}
	}
	return nil
}

// ytFormat is the part of yt-dlp's -J format entry we use.
type ytFormat struct {
	ID       string  `json:"format_id"`
	Ext      string  `json:"ext"`
	Height   int     `json:"height"`
	VCodec   string  `json:"vcodec"`
	ACodec   string  `json:"acodec"`
	Note     string  `json:"format_note"`
	Protocol string  `json:"protocol"`
	TBR      float64 `json:"tbr"`
	Size     int64   `json:"filesize"`
	Approx   int64   `json:"filesize_approx"`
}

func (f ytFormat) size() int64 {
	if f.Size > 0 {
		return f.Size
	}
	return f.Approx
}

type option struct {
	Format string `json:"format"` // yt-dlp -f value
	Label  string `json:"label"`
	Size   int64  `json:"size"` // bytes, 0 = unknown
}

// options returns one choice per video height (highest first), with video and audio merged by ffmpeg.
func options(fs []ytFormat) []option {
	if out := pick(fs, true); out != nil { // YouTube-style: plain mp4 + m4a over https
		return out
	}
	if out := pick(fs, false); out != nil { // other sites: any container or protocol (often HLS only)
		return out
	}
	return []option{{Format: "bv*+ba/b", Label: "Best available"}}
}

func pick(fs []ytFormat, strict bool) []option {
	var audio *ytFormat
	best := map[int]ytFormat{}
	for i, f := range fs {
		if strings.Contains(f.Note, "Premium") || strings.HasSuffix(f.ID, "-drc") {
			continue // Premium needs a login; -drc is volume-compressed audio
		}
		if strict && strings.HasPrefix(f.Protocol, "m3u8") {
			continue // HLS is slow fragment-by-fragment when a direct file exists
		}
		switch {
		case f.VCodec == "none":
			if (!strict || f.Ext == "m4a") && (audio == nil || f.TBR > audio.TBR) {
				audio = &fs[i]
			}
		case f.Height > 0 && (!strict || f.ACodec == "none" && f.Ext == "mp4"):
			if b, ok := best[f.Height]; !ok || f.TBR > b.TBR {
				best[f.Height] = f
			}
		}
	}
	if len(best) == 0 || strict && audio == nil {
		return nil
	}
	heights := make([]int, 0, len(best))
	for h := range best {
		heights = append(heights, h)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(heights)))
	out := make([]option, 0, len(heights))
	for _, h := range heights {
		v, o := best[h], option{best[h].ID, fmt.Sprintf("%dp", h), best[h].size()}
		if v.ACodec == "none" && audio != nil { // video-only stream: add the audio
			o.Format += "+" + audio.ID
			if o.Size = v.size() + audio.size(); v.size() == 0 || audio.size() == 0 {
				o.Size = 0
			}
		}
		out = append(out, o)
	}
	return out
}

func formats(w http.ResponseWriter, r *http.Request) {
	link := strings.TrimSpace(r.FormValue("url"))
	if !isWebURL(link) {
		http.Error(w, "Please enter a valid http(s) link.", http.StatusBadRequest)
		return
	}
	type attempt struct{ url, referer string }
	tries := []attempt{{link, r.FormValue("referer")}}
	if ref := refArgs(r); ref != nil { // a sniffed stream: try its page first, yt-dlp's site extractors (e.g. embedded Dailymotion) beat a raw stream
		tries = append([]attempt{{ref[1], ""}}, tries...)
	}
	type video struct {
		Title     string     `json:"title"`
		Thumbnail string     `json:"thumbnail"`
		Formats   []ytFormat `json:"formats"`
	}
	for _, t := range tries {
		var stderr bytes.Buffer
		args := []string{"-J", "--", t.url}
		if isWebURL(t.referer) {
			args = append([]string{"--referer", t.referer}, args...)
		}
		cmd := command(r.Context(), ytBin, slices.Concat(ytArgs, args)...)
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		var info struct {
			video
			Entries []video `json:"entries"` // set when the page holds several videos
		}
		if err == nil {
			err = json.Unmarshal(out, &info)
		}
		if err == nil && len(info.Formats) == 0 && len(info.Entries) > 0 {
			info.video = info.Entries[0]
		}
		if err != nil {
			log.Printf("yt-dlp -J %s failed: %v\n%s", t.url, err, stderr.Bytes())
			continue
		}
		// url/referer tell the page which attempt worked, so /start downloads the same thing.
		writeJSON(w, map[string]any{"title": info.Title, "thumbnail": info.Thumbnail, "options": options(info.Formats), "url": t.url, "referer": t.referer})
		return
	}
	http.Error(w, "No downloadable video found at that link (the site may be unsupported, need a login, or use DRM).", http.StatusBadGateway)
}

// thumb grabs one frame with ffmpeg, for raw streams where yt-dlp has no thumbnail.
func thumb(w http.ResponseWriter, r *http.Request) {
	link, ref := r.FormValue("url"), r.FormValue("referer")
	if !isWebURL(link) {
		http.Error(w, "bad link", http.StatusBadRequest)
		return
	}
	// whitelist: a playlist must not make ffmpeg read local files. extension_picky off (ffmpeg 7.1+):
	// some sites disguise HLS pieces as .jpeg; safe since the whitelist already blocks local files.
	args := []string{"-nostdin", "-loglevel", "error", "-protocol_whitelist", "http,https,tls,tcp,crypto", "-extension_picky", "0"}
	if isWebURL(ref) { // url.Parse rejects control characters, so no header injection
		args = append(args, "-headers", "Referer: "+ref+"\r\n")
	}
	// shortcut: frame at 10s skips black intros; a video under 10s gets no thumbnail.
	args = append(args, "-ss", "10", "-i", link, "-frames:v", "1", "-vf", "scale=480:-2", "-f", "image2", "-c:v", "mjpeg", "pipe:1")
	var stderr bytes.Buffer
	cmd := command(r.Context(), ffmpegBin, args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		log.Printf("ffmpeg thumbnail failed: %v\n%s", err, stderr.Bytes())
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Write(out)
}

type job struct {
	Percent float64 `json:"percent"`
	Speed   float64 `json:"speed"`  // bytes/s, 0 = unknown
	Status  string  `json:"status"` // downloading, merging, done, error
	dir     string
	file    string
}

var (
	mu   sync.Mutex // guards jobs and every job's fields
	jobs = map[string]*job{}
)

func setJob(j *job, fn func()) {
	mu.Lock()
	defer mu.Unlock()
	fn()
}

// tracker turns yt-dlp's per-stream byte counts into one overall percentage.
type tracker struct{ finished, lastD, lastT float64 }

func (t *tracker) update(line string, expected float64) (float64, bool) {
	f := strings.Fields(line)
	if len(f) < 3 || f[0] != "PROG" { // a 4th field, speed, is read by the caller
		return 0, false
	}
	d, err1 := strconv.ParseFloat(f[1], 64)
	tot, err2 := strconv.ParseFloat(f[2], 64)
	if err1 != nil || err2 != nil || tot <= 0 {
		return 0, false
	}
	if d < t.lastD { // next stream (e.g. audio after video) started
		t.finished += t.lastT
	}
	t.lastD, t.lastT = d, tot
	if expected <= 0 { // size unknown: show the current stream's progress
		return min(99, d/tot*100), true
	}
	return min(99, (t.finished+d)/expected*100), true
}

const jobTTL = 30 * time.Minute

var formatRe = regexp.MustCompile(`^[\w*/+-]+$`)

func start(w http.ResponseWriter, r *http.Request) {
	link := strings.TrimSpace(r.FormValue("url"))
	format := r.FormValue("format")
	expected, _ := strconv.ParseFloat(r.FormValue("size"), 64)
	if !isWebURL(link) || !formatRe.MatchString(format) {
		http.Error(w, "Invalid link or quality.", http.StatusBadRequest)
		return
	}
	dir, err := os.MkdirTemp("", "godl-")
	if err != nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	ref := refArgs(r)
	id := rand.Text()
	j := &job{Status: "downloading", dir: dir}
	setJob(j, func() { jobs[id] = j })

	go func() {
		var stderr bytes.Buffer
		cmd := command(appCtx, ytBin, slices.Concat(ytArgs, ref, []string{
			"-f", format, "--merge-output-format", "mp4", "--newline",
			"-N", "8", // HLS/DASH come in hundreds of small pieces: fetch 8 at once instead of one by one
			"--progress-template", "download:PROG %(progress.downloaded_bytes)s %(progress.total_bytes,progress.total_bytes_estimate)s %(progress.speed)s",
			"-o", filepath.Join(dir, "%(title)s.%(ext)s"), "--", link})...)
		cmd.Stderr = &stderr
		out, err := cmd.StdoutPipe()
		if err == nil {
			err = cmd.Start()
		}
		if err == nil {
			var t tracker
			sc := bufio.NewScanner(out)
			for sc.Scan() {
				if p, ok := t.update(sc.Text(), expected); ok {
					speed := 0.0
					if f := strings.Fields(sc.Text()); len(f) == 4 {
						speed, _ = strconv.ParseFloat(f[3], 64) // "NA" leaves 0
					}
					setJob(j, func() { j.Percent, j.Speed = p, speed })
				} else if strings.HasPrefix(sc.Text(), "[Merger]") {
					setJob(j, func() { j.Status = "merging" })
				}
			}
			err = cmd.Wait()
		}
		files, _ := filepath.Glob(filepath.Join(dir, "*"))
		if err != nil || len(files) != 1 {
			log.Printf("yt-dlp failed: %v\n%s", err, stderr.Bytes())
			os.RemoveAll(dir)
			setJob(j, func() { j.Status = "error" })
		} else {
			setJob(j, func() { j.Status, j.Percent, j.file = "done", 100, files[0] })
		}
		// A finished file nobody fetched (tab closed) would fill the disk: drop it after jobTTL.
		time.AfterFunc(jobTTL, func() {
			mu.Lock()
			expired := jobs[id] == j
			if expired {
				delete(jobs, id)
			}
			mu.Unlock()
			if expired {
				os.RemoveAll(dir)
			}
		})
	}()
	writeJSON(w, map[string]string{"id": id})
}

func progress(w http.ResponseWriter, r *http.Request) {
	mu.Lock()
	defer mu.Unlock()
	j, ok := jobs[r.FormValue("id")]
	if !ok {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, j)
}

func file(w http.ResponseWriter, r *http.Request) {
	id := r.FormValue("id")
	mu.Lock()
	j, ok := jobs[id]
	if ok && j.Status == "done" {
		delete(jobs, id) // one download per job
	}
	mu.Unlock()
	if !ok || j.Status != "done" {
		http.NotFound(w, r)
		return
	}
	defer os.RemoveAll(j.dir)
	w.Header().Set("Content-Disposition", `attachment; filename*=UTF-8''`+url.PathEscape(filepath.Base(j.file)))
	http.ServeFile(w, r, j.file)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func main() {
	background := flag.Bool("background", false, "start in the tray without opening a window")
	flag.Parse()
	data := dataDir()
	setupLog(data)
	log.Printf("Godownloader %s starting", version)

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		if alreadyRunning() { // second launch (e.g. Start menu click): just show the window
			openUI()
			return
		}
		fatal(fmt.Sprintf("Godownloader could not start: another program is using %s.\n%v", addr, err))
	}
	if err := setupTools(data); err != nil {
		fatal("Godownloader could not start: " + err.Error())
	}
	sweepTemp()
	go updateYtDlp()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
	})
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "godownloader") })
	mux.HandleFunc("POST /formats", formats)
	mux.HandleFunc("POST /start", start)
	mux.HandleFunc("GET /progress", progress)
	mux.HandleFunc("GET /file", file)
	mux.HandleFunc("GET /thumb", thumb)
	mux.HandleFunc("POST /quit", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		go quit()
	})
	srv := &http.Server{Handler: guard(mux), ReadHeaderTimeout: 10 * time.Second}
	go func() { fatal("Godownloader stopped: " + srv.Serve(ln).Error()) }()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() { <-sig; quit() }()

	log.Printf("listening on http://%s", addr)
	if !*background {
		openUI()
	}
	runTray() // blocks until quit
}
