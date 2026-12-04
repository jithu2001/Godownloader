package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestIsWebURL(t *testing.T) {
	for link, want := range map[string]bool{
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ": true,
		"https://vimeo.com/76979871":                  true,
		"http://example.com/video/page":               true,
		"file:///etc/passwd":                          false,
		"ftp://example.com/a.mp4":                     false,
		"https://":                                    false,
		"--exec=rm":                                   false,
	} {
		if got := isWebURL(link); got != want {
			t.Errorf("isWebURL(%q) = %v, want %v", link, got, want)
		}
	}
}

func TestOptions(t *testing.T) {
	got := options([]ytFormat{
		{ID: "140", Ext: "m4a", VCodec: "none", ACodec: "mp4a", TBR: 129, Size: 1_000},
		{ID: "140-drc", Ext: "m4a", VCodec: "none", ACodec: "mp4a", TBR: 130, Size: 1_000},
		{ID: "139", Ext: "m4a", VCodec: "none", ACodec: "mp4a", TBR: 48, Size: 400},
		{ID: "137", Ext: "mp4", ACodec: "none", Height: 1080, TBR: 1890, Size: 80_000},
		{ID: "399", Ext: "mp4", ACodec: "none", Height: 1080, TBR: 1010, Size: 40_000},
		{ID: "270", Ext: "mp4", ACodec: "none", Height: 1080, TBR: 3660, Protocol: "m3u8_native"},
		{ID: "616", Ext: "mp4", ACodec: "none", Height: 1080, TBR: 9999, Note: "Premium"},
		{ID: "136", Ext: "mp4", ACodec: "none", Height: 720, TBR: 502},
		{ID: "247", Ext: "webm", ACodec: "none", Height: 720, TBR: 722, Size: 9},
	})
	want := []option{{"137+140", "1080p", 81_000}, {"136+140", "720p", 0}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("options = %+v, want %+v", got, want)
	}
	if got := options(nil); got[0].Format != "bv*+ba/b" {
		t.Fatalf("fallback = %+v", got)
	}
}

func TestOptionsOtherSites(t *testing.T) {
	got := options([]ytFormat{ // HLS-only site: combined streams plus one video-only + separate audio
		{ID: "hls-1080", Ext: "mp4", Protocol: "m3u8_native", Height: 1080, VCodec: "avc1", ACodec: "mp4a", TBR: 5000, Approx: 500},
		{ID: "hls-720", Ext: "mp4", Protocol: "m3u8_native", Height: 720, VCodec: "avc1", ACodec: "none", TBR: 2000, Approx: 200},
		{ID: "hls-audio", Ext: "mp4", Protocol: "m3u8_native", VCodec: "none", ACodec: "mp4a", TBR: 128, Approx: 20},
		{ID: "dash-480", Ext: "webm", Height: 480, ACodec: "opus", VCodec: "vp9", TBR: 900},
	})
	want := []option{{"hls-1080", "1080p", 500}, {"hls-720+hls-audio", "720p", 220}, {"dash-480", "480p", 0}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("options = %+v, want %+v", got, want)
	}
}

func TestTracker(t *testing.T) {
	var tr tracker
	steps := []struct {
		line string
		want float64
	}{
		{"PROG 400 800", 40},         // video half done (expected total 1000)
		{"PROG 800 800", 80},         // video done
		{"PROG 100 200 52000.5", 90}, // audio started: 800 + 100; speed field ignored here
		{"PROG 300 NA", 90},          // unparsable total: ignored
		{"[Merger] x", 90},           // not a progress line
		{"PROG 200 200", 99},         // capped until the job is really done
	}
	last := 0.0
	for _, s := range steps {
		if p, ok := tr.update(s.line, 1000); ok {
			last = p
		}
		if last != s.want {
			t.Fatalf("after %q: %v, want %v", s.line, last, s.want)
		}
	}
}

func TestRefArgs(t *testing.T) {
	for ref, want := range map[string]int{"https://site.example/watch/1": 2, "": 0, "--exec=rm": 0, "javascript:alert(1)": 0} {
		r, _ := http.NewRequest("POST", "/", strings.NewReader(url.Values{"referer": {ref}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if got := refArgs(r); len(got) != want {
			t.Errorf("refArgs(%q) = %v", ref, got)
		}
	}
}

func TestGuard(t *testing.T) {
	ok := guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for _, c := range []struct {
		method, host, path, site string
		want                     int
	}{
		{"GET", addr, "/", "", 200},                                // typed URL / extension tab
		{"GET", addr, "/", "cross-site", 200},                      // a link from another site only shows the page
		{"GET", addr, "/?url=http://10.0.0.1/", "cross-site", 303}, // …and cannot start a lookup (prefill only)
		{"GET", addr, "/?url=https://a.example/", "none", 200},     // extension tab / typed: lookup runs
		{"GET", "localhost:47823", "/health", "", 200},             // second instance probe
		{"POST", addr, "/start", "same-origin", 200},               // the page itself
		{"GET", addr, "/thumb", "same-origin", 200},                // <img> on the page
		{"POST", addr, "/start", "cross-site", 403},                // another website
		{"POST", addr, "/quit", "", 403},                           // no fetch metadata
		{"GET", addr, "/file", "same-site", 403},                   // other localhost port
		{"GET", "evil.example:47823", "/", "", 403},                // DNS rebinding
		{"POST", "127.0.0.1:8080", "/formats", "same-origin", 403}, // wrong port
	} {
		r := httptest.NewRequest(c.method, "http://"+c.host+c.path, nil)
		if c.site != "" {
			r.Header.Set("Sec-Fetch-Site", c.site)
		}
		w := httptest.NewRecorder()
		ok.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s %s%s site=%q: %d, want %d", c.method, c.host, c.path, c.site, w.Code, c.want)
		}
	}
}
