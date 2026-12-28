# OroGet

[繁體中文](#繁體中文) · [English](#english)

## 繁體中文

Windows 下載工具，配合 Chrome / Edge 擴充功能使用。主程式用 Go 編寫，只用標準函式庫，介面是原生 Windows 視窗。

**功能**
- 多線程下載、續傳、限速
- 自動接管瀏覽器下載（程式檔除外，會留給瀏覽器做安全檢查）
- 找出網頁上的影片和音樂，支援 HLS（AES-128）和 DASH
- 透過 yt-dlp 支援 YouTube 和 Bilibili
- 介面語言：廣東話、繁體中文、簡體中文、英文；淺色和深色外觀

**不支援：** DRM 保護內容、直播、BitTorrent。

**安裝**
1. 安裝 [Go](https://go.dev/dl/) 1.27 或以上和 [Git for Windows](https://git-scm.com/)，在 Git Bash 執行 `sh build.sh`。
2. 將以下程式放到 `dist/OroGet`，與 `OroGet.exe` 同一個資料夾：
   - [ffmpeg.exe](https://ffmpeg.org/download.html)：合併影片、轉 MP3
   - [yt-dlp.exe](https://github.com/yt-dlp/yt-dlp/releases) 和 [deno.exe](https://github.com/denoland/deno/releases)：YouTube 和 Bilibili 需要
3. 開啟 `OroGet.exe`。
4. 在 `chrome://extensions` 或 `edge://extensions` 開啟「開發人員模式」，按「載入未封裝項目」，選擇 `dist/OroGet/extension`。

**安全和私隱**
- 只在本機 `127.0.0.1:17865` 接受連線，而且只接受同一個 Windows 使用者的程式。
- 設定和下載清單存在 `%APPDATA%\OroGet`。當中的 `state.json` 有本機控制碼和金鑰，請勿分享。
- 網站登入不會寫入設定。只有開啟「使用我的登入」時，才會為 yt-dlp 建立暫存 cookie 檔，用完即刪。
- 擴充功能會信任首次配對時回應的程式，所以請先開啟 OroGet，再載入擴充功能。

**使用責任：** 請只下載你有權下載的內容，並遵守網站條款和當地法律。

**授權：** [MIT](LICENSE)，© 2026 OROCHI（orochislm10）。可以自由使用、修改和分享，包括商業用途；分享時必須保留 [LICENSE](LICENSE) 內的版權和授權聲明。ffmpeg、yt-dlp 和 Deno 各有自己的授權，並不包含在此專案內。

## English

A download manager for Windows with a Chrome / Edge extension. The program is written in Go with the standard library only and has a native Windows window.

**Features**
- Several connections per file, resume, speed limit
- Takes over browser downloads (except programs, which are left to the browser's own checks)
- Finds video and music on web pages, including HLS (AES-128) and DASH
- YouTube and Bilibili through yt-dlp
- Cantonese, Traditional Chinese, Simplified Chinese and English; light and dark

**Not supported:** DRM-protected content, live streams, BitTorrent.

**Install**
1. Install [Go](https://go.dev/dl/) 1.27 or newer and [Git for Windows](https://git-scm.com/), then run `sh build.sh` in Git Bash.
2. Put these into `dist/OroGet`, beside `OroGet.exe`:
   - [ffmpeg.exe](https://ffmpeg.org/download.html): joins video and sound, makes MP3
   - [yt-dlp.exe](https://github.com/yt-dlp/yt-dlp/releases) and [deno.exe](https://github.com/denoland/deno/releases): needed for YouTube and Bilibili
3. Start `OroGet.exe`.
4. In `chrome://extensions` or `edge://extensions`, switch on Developer mode, press "Load unpacked" and choose `dist/OroGet/extension`.

**Security and privacy**
- Listens on `127.0.0.1:17865` only, and only talks to programs of the same Windows user.
- Settings and the download list are in `%APPDATA%\OroGet`. Its `state.json` holds a local token and key: do not share it.
- Site logins are never saved in the settings. A temporary cookie file is made for yt-dlp only when "Use my login" is on, and deleted afterwards.
- The extension trusts the program that answers at the first pairing, so start OroGet before loading the extension.

**Your responsibility:** only download what you have the right to download, and follow the site's terms and your local law.

**License:** [MIT](LICENSE), © 2026 OROCHI (orochislm10). You may use, change and share it, also commercially, as long as the copyright and license notice in [LICENSE](LICENSE) stays with it. ffmpeg, yt-dlp and Deno have their own licenses and are not part of this project.
