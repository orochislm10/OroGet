package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Every Chinese text in the code must be in the table, with the same placeholders in each language.
func TestMessages(t *testing.T) {
	fs, _ := filepath.Glob("*.go")
	str := regexp.MustCompile("\"(?:[^\"\\\\\n]|\\\\.)*\\p{Han}(?:[^\"\\\\\n]|\\\\.)*\"")
	verb := regexp.MustCompile(`%[.\d]*[a-z]`)
	seen := map[string]bool{}
	for _, f := range fs {
		if f == "i18n.go" || f == "uitest_windows.go" || strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f)
		for _, q := range str.FindAllString(string(b), -1) {
			s := strings.ReplaceAll(q[1:len(q)-1], `\\`, `\`)
			seen[s] = true
			if _, ok := messages[s]; !ok && s != "大会员" && !strings.HasPrefix(s, "繁體") && !strings.HasPrefix(s, "简体") && s != "廣東話" {
				t.Errorf("%s: not translated: %s", f, s)
			}
		}
	}
	for k, m := range messages {
		if !seen[k] {
			t.Errorf("unused: %s", k)
		}
		for i, v := range m {
			if v == "" || strings.Join(verb.FindAllString(v, -1), "") != strings.Join(verb.FindAllString(k, -1), "") {
				t.Errorf("%d: %q does not match %q", i, v, k)
			}
		}
	}
	for l, want := range map[string]string{"en": "Settings", "zh-Hans": "设置", "zh-Hant": "設定", "yue": "設定"} {
		setLang(l)
		if tr("設定") != want {
			t.Errorf("%s: %s", l, tr("設定"))
		}
	}
}
