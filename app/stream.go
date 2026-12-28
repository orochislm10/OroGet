package main

import (
	"bufio"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Limits for playlists, so that a hostile one cannot use up the memory.
const (
	maxSegs  = 50000
	maxLines = 500000
	maxURL   = 16 << 10
	maxList  = 256 << 20 // everything one playlist becomes
)

// budget counts the memory that the parts of one playlist take.
type budget int

func (b *budget) add(s Seg) error {
	if *b += budget(112 + len(s.URL) + len(s.Range) + len(s.IV)); *b > maxList || len(s.URL) > maxURL {
		return fatal("片段太多")
	}
	return nil
}

const drmMsg = "呢條片有 DRM 版權保護，唔支援下載"

type Seg struct {
	URL, Range string
	Key, IV    string // Key = URL of an AES-128 key
	Init       string // URL + "|" + range of the init section
	IKey, IIV  string // key for an encrypted init section
}
type Variant struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	BW    int64  `json:"bw"`
	URL   string `json:"url"`
	Group string `json:"group"`
	Size  int64  `json:"size"`
	audio string
	segs  []Seg
	asegs []Seg
}

func (t *Task) text(ctx context.Context, u string) (string, string, error) {
	var err error
	for i := 0; i < 3 && ctx.Err() == nil; i++ {
		sleepCtx(ctx, time.Duration(i)*time.Second)
		resp, e := t.get(ctx, u, "")
		if e != nil {
			if err = e; isFatal(e) {
				return "", "", e
			}
			continue
		}
		if resp.StatusCode != 200 {
			resp.Body.Close()
			if err = statusErr(resp.StatusCode); isFatal(err) {
				return "", "", err
			}
			continue
		}
		b, e := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		resp.Body.Close()
		if e == nil {
			at := resp.Request.URL.String()
			if len(at) > maxURL {
				return "", "", fatal("呢個唔係影片播放清單")
			}
			return string(b), at, nil
		}
		err = e
	}
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	return "", "", err
}

func resolve(base, ref string) string {
	b, e1 := url.Parse(base)
	r, e2 := url.Parse(strings.TrimSpace(ref))
	if e1 != nil || e2 != nil {
		return ref
	}
	return b.ResolveReference(r).String()
}

// ---- HLS ----

var attrRe = regexp.MustCompile(`([A-Z0-9-]+)=("[^"]*"|[^,]*)`)

func attrs(s string) map[string]string {
	m := map[string]string{}
	for _, a := range attrRe.FindAllStringSubmatch(s, -1) {
		m[a[1]] = strings.Trim(a[2], `"`)
	}
	return m
}

func lines(s string) []string {
	var o []string
	sc := bufio.NewScanner(strings.NewReader(strings.TrimPrefix(s, "\ufeff")))
	sc.Buffer(make([]byte, 1<<20), 32<<20)
	for len(o) < maxLines && sc.Scan() {
		if l := strings.TrimSpace(sc.Text()); l != "" {
			o = append(o, l)
		}
	}
	return o
}

func hlsVariants(body, base string) []Variant {
	var vs []Variant
	audio := map[string]string{}
	var cur map[string]string
	for _, l := range lines(body) {
		if s, ok := strings.CutPrefix(l, "#EXT-X-MEDIA:"); ok {
			a := attrs(s)
			if a["TYPE"] == "AUDIO" && a["URI"] != "" && (audio[a["GROUP-ID"]] == "" || a["DEFAULT"] == "YES") {
				audio[a["GROUP-ID"]] = resolve(base, a["URI"])
			}
		} else if s, ok := strings.CutPrefix(l, "#EXT-X-STREAM-INF:"); ok {
			cur = attrs(s)
		} else if l[0] != '#' && cur != nil && len(vs) < 100 && len(l) < maxURL {
			bw, _ := strconv.ParseInt(cur["BANDWIDTH"], 10, 64)
			lab := ""
			if _, h, ok := strings.Cut(cur["RESOLUTION"], "x"); ok {
				lab = h + "p"
			}
			vs = append(vs, Variant{ID: resolve(base, l), URL: resolve(base, l), BW: bw, Label: label(lab, bw), audio: cur["AUDIO"]})
			cur = nil
		}
	}
	for i := range vs {
		vs[i].audio = audio[vs[i].audio]
	}
	sort.SliceStable(vs, func(i, j int) bool { return vs[i].BW > vs[j].BW })
	return vs
}

func label(l string, bw int64) string {
	if bw > 0 {
		l = strings.TrimSpace(fmt.Sprintf("%s %.1f Mbps", l, float64(bw)/1e6))
	}
	if l == "" {
		l = "" // the window shows its own word for a single choice
	}
	return l
}

func byteRange(s string, next int64) (string, int64) {
	l, o, ok := strings.Cut(s, "@")
	n, _ := strconv.ParseInt(l, 10, 64)
	if ok {
		next, _ = strconv.ParseInt(o, 10, 64)
	}
	return fmt.Sprintf("bytes=%d-%d", next, next+n-1), next + n
}

func hlsSegs(body, base string) ([]Seg, error) {
	var out []Seg
	var seq uint64
	var key, iv, init, ikey, iiv, rng string
	var next int64
	end := false
	var use budget
	for _, l := range lines(body) {
		tag, v, _ := strings.Cut(l, ":")
		switch {
		case tag == "#EXT-X-MEDIA-SEQUENCE":
			seq, _ = strconv.ParseUint(v, 10, 64)
		case tag == "#EXT-X-KEY":
			a := attrs(v)
			kf := a["KEYFORMAT"]
			switch {
			case a["METHOD"] == "NONE":
				key, iv = "", ""
			case a["METHOD"] == "AES-128" && (kf == "" || kf == "identity"):
				key, iv = resolve(base, a["URI"]), a["IV"]
			default:
				return nil, fatal(drmMsg)
			}
		case tag == "#EXT-X-MAP":
			a := attrs(v)
			r := ""
			if a["BYTERANGE"] != "" {
				r, _ = byteRange(a["BYTERANGE"], 0)
			}
			init, ikey, iiv = resolve(base, a["URI"])+"|"+r, "", ""
			if iv != "" {
				ikey, iiv = key, iv
			}
		case tag == "#EXT-X-BYTERANGE":
			rng, next = byteRange(v, next)
		case tag == "#EXT-X-ENDLIST":
			end = true
		case l[0] != '#':
			s := Seg{URL: resolve(base, l), Range: rng, Key: key, IV: iv, Init: init, IKey: ikey, IIV: iiv}
			if key != "" && iv == "" {
				s.IV = fmt.Sprintf("0x%032x", seq)
			}
			if err := use.add(s); err != nil || len(out) >= maxSegs {
				return nil, fatal("片段太多")
			}
			out = append(out, s)
			seq++
			rng = ""
		}
	}
	if len(out) == 0 {
		return nil, fatal("播放清單入面冇影片片段")
	}
	if !end {
		return nil, fatal("呢個係直播，暫時唔支援")
	}
	return out, nil
}

// ---- DASH ----

type mpdTemplate struct {
	Media    string `xml:"media,attr"`
	Init     string `xml:"initialization,attr"`
	Start    *int64 `xml:"startNumber,attr"`
	Scale    int64  `xml:"timescale,attr"`
	Dur      int64  `xml:"duration,attr"`
	Timeline *struct {
		S []struct {
			T *int64 `xml:"t,attr"`
			D int64  `xml:"d,attr"`
			R int64  `xml:"r,attr"`
		} `xml:"S"`
	} `xml:"SegmentTimeline"`
}
type mpdList struct {
	Init struct {
		URL   string `xml:"sourceURL,attr"`
		Range string `xml:"range,attr"`
	} `xml:"Initialization"`
	Segs []struct {
		Media string `xml:"media,attr"`
		Range string `xml:"mediaRange,attr"`
	} `xml:"SegmentURL"`
}
type mpdRep struct {
	ID       string       `xml:"id,attr"`
	BW       int64        `xml:"bandwidth,attr"`
	Height   int          `xml:"height,attr"`
	Mime     string       `xml:"mimeType,attr"`
	Base     string       `xml:"BaseURL"`
	Template *mpdTemplate `xml:"SegmentTemplate"`
	List     *mpdList     `xml:"SegmentList"`
	CP       []struct{}   `xml:"ContentProtection"`
}
type mpdSet struct {
	Mime     string       `xml:"mimeType,attr"`
	Type     string       `xml:"contentType,attr"`
	Base     string       `xml:"BaseURL"`
	Template *mpdTemplate `xml:"SegmentTemplate"`
	List     *mpdList     `xml:"SegmentList"`
	CP       []struct{}   `xml:"ContentProtection"`
	Reps     []mpdRep     `xml:"Representation"`
}
type mpdDoc struct {
	Type    string `xml:"type,attr"`
	Dur     string `xml:"mediaPresentationDuration,attr"`
	Base    string `xml:"BaseURL"`
	Periods []struct {
		Dur  string   `xml:"duration,attr"`
		Base string   `xml:"BaseURL"`
		Sets []mpdSet `xml:"AdaptationSet"`
	} `xml:"Period"`
}

var durRe = regexp.MustCompile(`^P(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:([\d.]+)S)?)?$`)

func isoDur(s string) float64 {
	m := durRe.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	f := func(i int) float64 { v, _ := strconv.ParseFloat(m[i], 64); return v }
	return f(1)*86400 + f(2)*3600 + f(3)*60 + f(4)
}

var tplRe = regexp.MustCompile(`\$(RepresentationID|Number|Time|Bandwidth|)(?:%0(\d+)d)?\$`)

func fill(s string, r *mpdRep, num, tm int64) string {
	return tplRe.ReplaceAllStringFunc(s, func(x string) string {
		m := tplRe.FindStringSubmatch(x)
		w, _ := strconv.Atoi(m[2])
		w = min(w, 20)
		switch m[1] {
		case "RepresentationID":
			return r.ID
		case "Number":
			return fmt.Sprintf("%0*d", w, num)
		case "Time":
			return fmt.Sprintf("%0*d", w, tm)
		case "Bandwidth":
			return fmt.Sprintf("%0*d", w, r.BW)
		}
		return "$"
	})
}

func dashSegs(base string, s *mpdSet, r *mpdRep, dur float64, use *budget) ([]Seg, error) {
	tp, ls := r.Template, r.List
	if tp == nil {
		tp = s.Template
	}
	if ls == nil {
		ls = s.List
	}
	if tp != nil {
		// inherit what the representation level leaves out
		c := *tp
		if s.Template != nil {
			if c.Media == "" {
				c.Media = s.Template.Media
			}
			if c.Init == "" {
				c.Init = s.Template.Init
			}
			if c.Scale == 0 {
				c.Scale = s.Template.Scale
			}
			if c.Dur == 0 {
				c.Dur = s.Template.Dur
			}
			if c.Start == nil {
				c.Start = s.Template.Start
			}
			if c.Timeline == nil {
				c.Timeline = s.Template.Timeline
			}
		}
		if len(c.Media)+len(c.Init)+len(base) > maxURL || len(r.ID) > 1024 || strings.Count(c.Media+c.Init, "$") > 32 {
			return nil, fatal("MPD 格式有錯")
		}
		scale, num := max(c.Scale, 1), int64(1)
		if c.Start != nil {
			num = *c.Start
		}
		init := ""
		if c.Init != "" {
			init = resolve(base, fill(c.Init, r, 0, 0)) + "|"
		}
		var out []Seg
		add := func(tm int64) error {
			out = append(out, Seg{URL: resolve(base, fill(c.Media, r, num, tm)), Init: init})
			num++
			return use.add(out[len(out)-1])
		}
		if c.Timeline != nil {
			var tm int64
			for i, e := range c.Timeline.S {
				if e.T != nil {
					tm = *e.T
				}
				if e.D <= 0 {
					return nil, fatal("MPD 格式有錯")
				}
				rep := e.R
				if rep < 0 {
					endT := int64(dur * float64(scale))
					if i+1 < len(c.Timeline.S) && c.Timeline.S[i+1].T != nil {
						endT = *c.Timeline.S[i+1].T
					}
					rep = (endT-tm+e.D-1)/e.D - 1
				}
				for k := int64(0); k <= rep; k++ {
					if len(out) > maxSegs {
						return nil, fatal("片段太多")
					}
					if err := add(tm); err != nil {
						return nil, err
					}
					tm += e.D
				}
			}
		} else if c.Dur > 0 && dur > 0 {
			n := int64(math.Ceil(dur*float64(scale)/float64(c.Dur) - 1e-6))
			if n > maxSegs {
				return nil, fatal("片段太多")
			}
			for k := int64(0); k < n; k++ {
				if err := add(k * c.Dur); err != nil {
					return nil, err
				}
			}
		}
		if len(out) == 0 {
			return nil, fatal("呢種 MPD 暫時唔支援")
		}
		return out, nil
	}
	if ls != nil && len(ls.Segs) > 0 {
		br := func(s string) string {
			if s != "" {
				s = "bytes=" + s
			}
			return s
		}
		init := ""
		if ls.Init.URL != "" || ls.Init.Range != "" {
			init = resolve(base, ls.Init.URL) + "|" + br(ls.Init.Range)
		}
		if len(ls.Segs) > maxSegs {
			return nil, fatal("片段太多")
		}
		var out []Seg
		for _, x := range ls.Segs {
			out = append(out, Seg{URL: resolve(base, x.Media), Range: br(x.Range), Init: init})
			if err := use.add(out[len(out)-1]); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	if r.Base != "" || s.Base != "" {
		return []Seg{{URL: base}}, nil
	}
	return nil, fatal("呢種 MPD 暫時唔支援")
}

func dashVariants(body, base string) ([]Variant, error) {
	var d mpdDoc
	if err := xml.Unmarshal([]byte(body), &d); err != nil {
		return nil, fatal("MPD 讀唔到：%v", err)
	}
	if d.Type == "dynamic" {
		return nil, fatal("呢個係直播，暫時唔支援")
	}
	if len(d.Periods) != 1 {
		return nil, fatal("呢條片分咗 %d 段（多數有插廣告），暫時唔支援", len(d.Periods))
	}
	p := d.Periods[0]
	dur := isoDur(p.Dur)
	if dur == 0 {
		dur = isoDur(d.Dur)
	}
	base = resolve(resolve(base, d.Base), p.Base)
	var vs []Variant
	var best []Seg
	var bestBW int64 = -1
	reps := 0
	var use budget
	for si := range p.Sets {
		s := &p.Sets[si]
		for ri := range s.Reps {
			r := &s.Reps[ri]
			mt := r.Mime + s.Mime + s.Type
			vid, aud := strings.Contains(mt, "video"), strings.Contains(mt, "audio")
			if !vid && !aud {
				continue
			}
			if len(s.CP)+len(r.CP) > 0 {
				return nil, fatal(drmMsg)
			}
			if reps++; reps > 100 {
				return nil, fatal("呢個 MPD 太大")
			}
			segs, err := dashSegs(resolve(resolve(base, s.Base), r.Base), s, r, dur, &use)
			if err != nil {
				return nil, err
			}
			if vid {
				l := ""
				if r.Height > 0 {
					l = fmt.Sprintf("%dp", r.Height)
				}
				vs = append(vs, Variant{ID: "v:" + r.ID, Label: label(l, r.BW), BW: r.BW, segs: segs})
			} else if r.BW > bestBW {
				bestBW, best = r.BW, segs
			}
		}
	}
	if len(vs) == 0 && best != nil {
		return []Variant{{ID: "audio", Label: "", segs: best}}, nil
	}
	if len(vs) == 0 {
		return nil, fatal("MPD 入面冇影片")
	}
	for i := range vs {
		vs[i].asegs = best
	}
	sort.SliceStable(vs, func(i, j int) bool { return vs[i].BW > vs[j].BW })
	return vs, nil
}

// inspect lists the qualities. For a plain HLS media playlist it returns one variant.
func (t *Task) inspect(ctx context.Context) ([]Variant, error) {
	body, base, err := t.text(ctx, t.URL)
	if err != nil {
		return nil, err
	}
	if strings.Contains(body[:min(len(body), 2000)], "<MPD") {
		app.locked(func() { t.Kind = "dash" })
		return dashVariants(body, base)
	}
	if !strings.Contains(body[:min(len(body), 200)], "#EXTM3U") {
		return nil, fatal("呢個唔係影片播放清單")
	}
	app.locked(func() { t.Kind = "hls" })
	if strings.Contains(body, "#EXT-X-SESSION-KEY") && !strings.Contains(body, "METHOD=AES-128") {
		return nil, fatal(drmMsg)
	}
	if vs := hlsVariants(body, base); len(vs) > 0 {
		return vs, nil
	}
	segs, err := hlsSegs(body, base)
	if err != nil {
		return nil, err
	}
	return []Variant{{ID: "", Label: "", segs: segs}}, nil
}

// ---- segment download + merge ----

type keyCache struct {
	mu sync.Mutex
	m  map[string][]byte
}

func (t *Task) aesKey(ctx context.Context, kc *keyCache, u string) ([]byte, error) {
	kc.mu.Lock()
	defer kc.mu.Unlock()
	if k := kc.m[u]; k != nil {
		return k, nil
	}
	s, _, err := t.text(ctx, u)
	if err != nil {
		return nil, err
	}
	if len(s) != 16 {
		return nil, fatal("攞唔到解密鎖匙")
	}
	kc.m[u] = []byte(s)
	return kc.m[u], nil
}

func (t *Task) fetchSeg(ctx context.Context, kc *keyCache, s Seg, out string) error {
	if exists(out) {
		return nil
	}
	var last error
	for try := 0; try < 6; try++ {
		if try > 0 {
			sleepCtx(ctx, time.Duration(try*try)*400*time.Millisecond)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if last = t.fetchOnce(ctx, kc, s, out); last == nil || isFatal(last) {
			return last
		}
	}
	return last
}

func (t *Task) fetchOnce(ctx context.Context, kc *keyCache, s Seg, out string) (err error) {
	resp, err := t.get(ctx, s.URL, s.Range)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var body io.Reader = resp.Body
	switch {
	case resp.StatusCode == 206 && s.Range != "":
	case resp.StatusCode == 200 && s.Range != "":
		var a, b int64
		if _, e := fmt.Sscanf(s.Range, "bytes=%d-%d", &a, &b); e != nil {
			return fatal("片段範圍有錯")
		}
		if _, e := io.CopyN(io.Discard, body, a); e != nil {
			return e
		}
		body = io.LimitReader(body, b-a+1)
	case resp.StatusCode != 200:
		return statusErr(resp.StatusCode)
	}
	atomic.AddInt32(&t.Conns, 1)
	defer atomic.AddInt32(&t.Conns, -1)
	var n int64
	defer func() {
		if err != nil {
			atomic.AddInt64(&t.Done, -n)
		}
	}()
	tmp := out + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return fatal("寫唔到檔案：%v", err)
	}
	defer f.Close()
	if s.Key == "" {
		if n, err = io.Copy(io.MultiWriter(f, counter{t}), body); err != nil {
			return err
		}
	} else {
		k, e := t.aesKey(ctx, kc, s.Key)
		if e != nil {
			return e
		}
		var sb strings.Builder
		n, err = io.Copy(io.MultiWriter(&sb, counter{t}), io.LimitReader(body, 512<<20))
		if err != nil {
			return err
		}
		d := []byte(sb.String())
		h := strings.TrimPrefix(strings.ToLower(s.IV), "0x")
		iv, e := hex.DecodeString(strings.Repeat("0", max(0, 32-len(h))) + h)
		if e != nil || len(iv) != 16 {
			return fatal("解密參數有錯")
		}
		if len(d) == 0 || len(d)%16 != 0 {
			return errors.New(tr("片段唔完整"))
		}
		c, _ := aes.NewCipher(k)
		cipher.NewCBCDecrypter(c, iv).CryptBlocks(d, d)
		if p := int(d[len(d)-1]); p >= 1 && p <= 16 {
			d = d[:len(d)-p]
		}
		if _, err = f.Write(d); err != nil {
			return fatal("寫唔到檔案：%v", err)
		}
	}
	if err = f.Close(); err != nil {
		return fatal("寫唔到檔案：%v", err)
	}
	return os.Rename(tmp, out)
}

func (t *Task) runStream(ctx context.Context, conns int) error {
	vs, err := t.inspect(ctx)
	if err != nil {
		return err
	}
	v := vs[0]
	for _, x := range vs {
		if x.ID == t.Variant {
			v = x
		}
	}
	load := func(u string) ([]Seg, error) {
		b, base, err := t.text(ctx, u)
		if err != nil {
			return nil, err
		}
		return hlsSegs(b, base)
	}
	if v.segs == nil {
		if v.segs, err = load(v.URL); err != nil {
			return err
		}
		if v.audio != "" && v.audio != v.URL {
			if v.asegs, err = load(v.audio); err != nil {
				return err
			}
		}
	}
	type job struct {
		s   Seg
		out string
	}
	var jobs []job
	tracks := [][]string{}
	for ti, segs := range [][]Seg{v.segs, v.asegs} {
		if len(segs) == 0 {
			continue
		}
		dir := filepath.Join(t.work(), fmt.Sprintf("t%d", ti))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fatal("開唔到資料夾：%v", err)
		}
		var files []string
		init, ni := "", 0
		for i, s := range segs {
			if s.Init != "" && s.Init != init {
				init = s.Init
				j := strings.LastIndex(init, "|")
				u, r := init[:j], init[j+1:]
				o := filepath.Join(dir, fmt.Sprintf("i%05d", ni))
				ni++
				is := Seg{URL: u, Range: r, Key: s.IKey, IV: s.IIV}
				jobs, files = append(jobs, job{is, o}), append(files, o)
			}
			o := filepath.Join(dir, fmt.Sprintf("s%06d", i))
			jobs, files = append(jobs, job{s, o}), append(files, o)
		}
		tracks = append(tracks, files)
	}
	var have, haveN int64
	for _, j := range jobs {
		if st, e := os.Stat(j.out); e == nil {
			have += st.Size()
			haveN++
		}
	}
	atomic.StoreInt64(&t.Done, have)
	atomic.StoreInt64(&t.SegDone, haveN)
	atomic.StoreInt64(&t.SegTotal, int64(len(jobs)))
	ctx2, stop := context.WithCancel(ctx)
	defer stop()
	kc := &keyCache{m: map[string][]byte{}}
	var idx int64 = -1
	var once sync.Once
	var ferr error
	var wg sync.WaitGroup
	for w := 0; w < min(conns, len(jobs)); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx2.Err() == nil {
				i := atomic.AddInt64(&idx, 1)
				if i >= int64(len(jobs)) {
					return
				}
				if exists(jobs[i].out) {
					continue
				}
				if e := t.fetchSeg(ctx2, kc, jobs[i].s, jobs[i].out); e != nil {
					once.Do(func() { ferr = e; stop() })
					return
				}
				atomic.AddInt64(&t.SegDone, 1)
			}
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if ferr != nil {
		return ferr
	}
	app.setStatus(t, "merging")
	var ins []string
	for i, fs := range tracks {
		p := filepath.Join(t.work(), fmt.Sprintf("track%d", i))
		if err := concat(ctx, fs, p); err != nil {
			return err
		}
		ins = append(ins, p)
	}
	return t.mux(ctx, ins)
}

func concat(ctx context.Context, files []string, out string) error {
	o, err := os.Create(out)
	if err != nil {
		return fatal("寫唔到檔案：%v", err)
	}
	defer o.Close()
	for _, p := range files {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		f, err := os.Open(p)
		if err != nil {
			return fatal("片段唔見咗：%v", err)
		}
		_, err = io.Copy(o, f)
		f.Close()
		if err != nil {
			return fatal("合併寫入失敗（磁碟滿？）：%v", err)
		}
	}
	return o.Close()
}

func rawExt(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ".bin"
	}
	defer f.Close()
	b := make([]byte, 12)
	io.ReadFull(f, b)
	switch {
	case b[0] == 0x47:
		return ".ts"
	case string(b[4:8]) == "ftyp" || string(b[4:8]) == "styp" || string(b[4:8]) == "moov":
		return ".mp4"
	case binary.BigEndian.Uint32(b) == 0x1A45DFA3:
		return ".webm"
	case b[0] == 0xff || string(b[:3]) == "ID3":
		return ".aac"
	}
	return ".ts"
}

func ffmpegPath() string {
	exe, _ := os.Executable()
	if p := filepath.Join(filepath.Dir(exe), ffmpegName()); exists(p) {
		return p
	}
	p, _ := exec.LookPath(ffmpegName())
	return p
}

func (t *Task) mux(ctx context.Context, ins []string) error {
	name := t.Name
	switch e := strings.ToLower(filepath.Ext(name)); e {
	case ".m3u8", ".mpd", ".mp4", ".ts", ".mkv", ".webm":
		name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	if ff := ffmpegPath(); ff != "" {
		for _, ext := range []string{".mp4", ".mkv"} {
			out := filepath.Join(t.work(), "out"+ext)
			args := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}
			for _, i := range ins {
				args = append(args, "-protocol_whitelist", "file", "-i", i)
			}
			if len(ins) == 2 {
				args = append(args, "-map", "0:v:0", "-map", "1:a:0")
			} else {
				args = append(args, "-map", "0:v:0?", "-map", "0:a:0?")
			}
			args = append(args, "-c", "copy")
			if ext == ".mp4" {
				args = append(args, "-movflags", "+faststart")
			}
			b, err := hidden(exec.CommandContext(ctx, ff, append(args, out)...)).CombinedOutput()
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if st, e := os.Stat(out); err == nil && e == nil && st.Size() > 0 {
				if err := t.checkMedia(ctx, out, false); err != nil && err.Error() != tr("落到嘅檔案冇聲，請再試") {
					return err
				}
				return t.finish(out, name+ext)
			}
			app.locked(func() { t.Note = tr("ffmpeg 合併失敗：") + strings.ToValidUTF8(string(b[:min(len(b), 200)]), "") })
		}
	} else {
		app.locked(func() { t.Note = tr("搵唔到 ffmpeg，所以未轉做 mp4") })
	}
	if len(ins) == 2 { // keep the separate sound file as well
		markWeb(ins[1])
		if _, err := place(ins[1], t.Dir, name+".audio"+rawExt(ins[1])); err != nil {
			return err
		}
	}
	return t.finish(ins[0], name+rawExt(ins[0]))
}

func (a *App) locked(f func()) { a.mu.Lock(); f(); a.mu.Unlock() }
