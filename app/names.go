package main

import (
	"mime"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, x := range strings.Fields(s) {
		m["."+x] = true
	}
	return m
}

// Files that Windows reads by itself as soon as the folder is shown, or that lead somewhere else when opened.
var shellTypes = set("lnk url scf library-ms searchconnector-ms search-ms theme themepack deskthemepack website webpnp local settingcontent-ms desklink mapimail contact")

// Files that can run code when opened.
var programTypes = set(`exe com scr pif cpl msi msp mst msix msixbundle appx appxbundle appinstaller application appref-ms gadget dll ocx sys drv ax
	bat cmd ps1 ps1xml ps2 psc1 psm1 psd1 vb vbs vbe js jse ws wsf wsh wsc sct hta reg inf ins isp job msc chm hlp jar jnlp py pyw pyz rdp udl xll diagcab diagcfg diagpkg grp shb shs`)

var mediaTypes = set("mp4 m4v webm mkv mov flv avi wmv mpg mpeg ts mts m2ts 3gp ogv mp3 m4a aac flac ogg oga opus wav weba mka wma")

var clsidEnd = regexp.MustCompile(`(?i)\.\{[0-9a-f-]+\}$`)

func ext(name string) string { return strings.ToLower(path.Ext(name)) }

func shellFile(name string) bool {
	return shellTypes[ext(name)] || strings.EqualFold(name, "desktop.ini") || clsidEnd.MatchString(name)
}

// program tells whether opening the file can run something.
func program(name string) bool { return programTypes[ext(name)] || shellFile(name) }

// harmless gives a file an ending that does nothing, where its own would act without being opened:
// types that Explorer reads by itself, and programs or DLLs beside OroGet.exe, where Windows or yt-dlp could load them.
func harmless(dir, name string) string {
	if shellFile(name) || (program(name) && besideUs(dir)) {
		return name + ".download"
	}
	return name
}

func besideUs(dir string) bool {
	exe, err := os.Executable()
	if err != nil {
		return true
	}
	a, e1 := os.Stat(filepath.Dir(exe))
	b, e2 := os.Stat(dir)
	return e1 == nil && e2 == nil && os.SameFile(a, b)
}

// withExt adds the ending that fits. media is "video" or "audio" for something offered as that: then the ending is always
// one of a video or sound, whatever the page or the server calls it. A picture never ends up as a program either.
func withExt(name, ct, media string) string {
	m, _, _ := mime.ParseMediaType(ct)
	kind, _, _ := strings.Cut(m, "/")
	e := path.Ext(name)
	force := media != "" && !mediaTypes[strings.ToLower(e)] || (kind == "video" || kind == "audio" || kind == "image") && program(name)
	if !force {
		if len(e) > 1 && len(e) <= 6 {
			return name
		}
		return name + mimeExt[m]
	}
	add := mimeExt[m]
	if media != "" && !mediaTypes[add] {
		add = ""
	}
	if add == "" {
		add = ".mp4"
		if media == "audio" || media == "" && kind == "audio" {
			add = ".mp3"
		} else if media == "" && kind == "image" {
			add = ".jpg"
		}
	}
	return name + add
}
