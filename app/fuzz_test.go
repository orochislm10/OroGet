package main

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Hostile names and playlists must never escape the folder or crash the app.
func FuzzName(f *testing.F) {
	for _, s := range []string{`..\..\Startup\con.exe`, "a:b", "nul.txt", "...", "", "大檔.mp4", "x\u202egpj.exe", "aux"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		n := cleanName(s)
		stem, _, _ := strings.Cut(n, ".")
		if n == "" || n != filepath.Base(n) || strings.ContainsAny(n, `/\:*?"<>|`+"\x00") || n == "." || n == ".." || reserved.MatchString(strings.TrimSpace(stem)) || len([]rune(n)) > 140 || strings.TrimRight(n, " .") != n {
			t.Fatalf("%q -> %q", s, n)
		}
	})
}

var siteOK = regexp.MustCompile(`^https://(www\.youtube\.com/watch\?v=[\w-]{11}|www\.bilibili\.com/video/(BV\w{10}|av\d+)\?p=\d+|www\.bilibili\.com/bangumi/play/(ep|ss)\d+|b23\.tv/\w+)$`)

func FuzzPlaylists(f *testing.F) {
	f.Add("https://www.bilibili.com/video/BV1gJSTz7Ez4/?p=2&x=1")
	f.Add("https://youtu.be/aqz-KE-bpKQ?t=1")
	f.Add("https://b23.tv/abc123")
	f.Add("#EXTM3U\n#EXT-X-KEY:METHOD=AES-128,URI=\"k\"\n#EXT-X-BYTERANGE:5@1\n#EXTINF:1,\na.ts\n#EXT-X-ENDLIST")
	f.Add(`<MPD mediaPresentationDuration="PT9S"><Period><AdaptationSet mimeType="video/mp4"><SegmentTemplate media="$Number%05d$" duration="2"/><Representation id="1" bandwidth="1"/></AdaptationSet></Period></MPD>`)
	f.Add(`<MPD mediaPresentationDuration="PT9S"><Period><AdaptationSet mimeType="video/mp4"><SegmentTemplate media="$Time$" timescale="1"><SegmentTimeline><S d="1" r="-1"/></SegmentTimeline></SegmentTemplate><Representation id="1"/></AdaptationSet></Period></MPD>`)
	f.Fuzz(func(t *testing.T, s string) {
		hlsVariants(s, "https://a.b/c")
		hlsSegs(s, "https://a.b/c")
		dashVariants(s, "https://a.b/c")
		if y, _ := siteURL(s); y != "" {
			if z, _ := siteURL(y); z != y || !siteOK.MatchString(y) {
				t.Fatal(y)
			}
		}
	})
}
