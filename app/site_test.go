package main

import "testing"

func TestSiteURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://www.bilibili.com/zh-Hans/video/BV1qDS8zWEwN/?spm_id_from=1": "https://www.bilibili.com/video/BV1qDS8zWEwN?p=1",
		"https://www.bilibili.com/video/BV1qDS8zWEwN?p=3":                    "https://www.bilibili.com/video/BV1qDS8zWEwN?p=3",
		"https://www.bilibili.com/list/watchlater?bvid=BV1qDS8zWEwN&oid=1":   "https://www.bilibili.com/video/BV1qDS8zWEwN?p=1",
		"https://www.bilibili.com/en/bangumi/play/ep123":                     "https://www.bilibili.com/bangumi/play/ep123",
		"https://www.bilibili.com/zh-Hans":                                   "",
		"https://www.youtube.com/watch?v=aqz-KE-bpKQ&list=PL1&index=2":       "https://www.youtube.com/watch?v=aqz-KE-bpKQ",
		"https://www.youtube.com/shorts/qrzihMEbcOI":                         "https://www.youtube.com/watch?v=qrzihMEbcOI",
		"https://evil.example/watch?v=aqz-KE-bpKQ":                           "",
	} {
		if got, _ := siteURL(in); got != want {
			t.Errorf("%s -> %q, want %q", in, got, want)
		}
	}
}
