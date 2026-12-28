package main

import "strings"

// User-Agent: the name a download gives to the website. The setting holds "" (automatic), one of these keys, or the user's own text.
const chromeUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36"

var agents = [][3]string{ // key, name on the button, text
	{"chrome", "Chrome", chromeUA},
	{"edge", "Edge", chromeUA + " Edg/159.0.0.0"},
	{"firefox", "Firefox", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:162.0) Gecko/20100101 Firefox/162.0"},
	{"safari", "Safari (Mac)", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/27.3 Safari/605.1.15"},
	{"iphone", "iPhone", "Mozilla/5.0 (iPhone; CPU iPhone OS 18_7 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/27.3 Mobile/15E148 Safari/604.1"},
	{"android", "Android", "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Mobile Safari/537.36"},
}

func agentKey(s string) bool {
	for _, a := range agents {
		if a[0] == s {
			return true
		}
	}
	return s == ""
}

// userAgent picks the text to send; browser is what the page's own browser said, if the download came from one.
func userAgent(set, browser string) string {
	for _, a := range agents {
		if a[0] == set {
			return a[2]
		}
	}
	if set != "" {
		return set
	}
	if browser != "" {
		return browser
	}
	return chromeUA
}

func checkAgent(s string) (string, error) {
	s = strings.TrimSpace(s)
	if len(s) > 500 {
		return s, fatal("User-Agent 太長，最多 500 個字")
	}
	for _, c := range s {
		if c < 32 || c > 126 {
			return s, fatal("User-Agent 只可以用英文、數字同符號")
		}
	}
	return s, nil
}
