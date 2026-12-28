# OroGet

[繁體中文](#繁體中文) · [简体中文](#简体中文) · [English](#english)

**[⬇ 下載 / 下载 / Download](https://github.com/orochislm10/OroGet/releases/latest)**

## 繁體中文

Windows 下載工具，配合 Chrome / Edge 擴充功能使用。主程式用 Go 編寫，只用標準函式庫，介面是原生 Windows 視窗。

**功能**
- 多線程下載、續傳、限速
- 自動接管瀏覽器下載（程式檔除外，會留給瀏覽器做安全檢查）
- 找出網頁上的影片和音樂，支援 HLS（AES-128）和 DASH
- 透過 yt-dlp 支援 YouTube 和 Bilibili
- 介面語言：廣東話、繁體中文、簡體中文、英文；淺色和深色外觀

**不支援：** DRM 保護內容、直播、BitTorrent。

**下載安裝**

適用於 Windows 10 / 11（64 位元）。

1. 到 [Releases](https://github.com/orochislm10/OroGet/releases/latest) 下載最新的 `OroGet-…-windows-x64.zip`，然後解壓縮。
2. 將以下程式放到 `OroGet.exe` 同一個資料夾（只下載一般檔案的話可以略過）：
   - [ffmpeg.exe](https://ffmpeg.org/download.html)：合併影片、轉 MP3
   - [yt-dlp.exe](https://github.com/yt-dlp/yt-dlp/releases) 和 [deno.exe](https://github.com/denoland/deno/releases)：YouTube 和 Bilibili 需要
3. 開啟 `OroGet.exe`。程式沒有數碼簽署，Windows 可能會顯示警告，可先用 Releases 頁面上的 SHA-256 核對檔案。
4. 在 `chrome://extensions` 或 `edge://extensions` 開啟「開發人員模式」，按「載入未封裝項目」，選擇解壓縮後的 `extension` 資料夾。

**自行編譯**

安裝 [Go](https://go.dev/dl/) 1.27 或以上和 [Git for Windows](https://git-scm.com/)，在 Git Bash 執行 `sh build.sh`，成品在 `dist/OroGet`。之後跟上面第 2 至 4 步。

**安全和私隱**
- 只在本機 `127.0.0.1:17865` 接受連線，而且只接受同一個 Windows 使用者的程式。
- 設定和下載清單存在 `%APPDATA%\OroGet`。當中的 `state.json` 有本機控制碼和金鑰，請勿分享。
- 網站登入不會寫入設定。只有開啟「使用我的登入」時，才會為 yt-dlp 建立暫存 cookie 檔，用完即刪。
- 擴充功能會信任首次配對時回應的程式，所以請先開啟 OroGet，再載入擴充功能。

**使用責任：** 請只下載你有權下載的內容，並遵守網站條款和當地法律。

**授權：** [MIT](LICENSE)，© 2026 OROCHI（orochislm10）。可以自由使用、修改和分享，包括商業用途；分享時必須保留 [LICENSE](LICENSE) 內的版權和授權聲明。ffmpeg、yt-dlp 和 Deno 各有自己的授權，並不包含在此專案內。

## 简体中文

Windows 下载工具，配合 Chrome / Edge 扩展使用。主程序用 Go 编写，只用标准库，界面是原生 Windows 窗口。

**功能**
- 多线程下载、断点续传、限速
- 自动接管浏览器下载（程序文件除外，会留给浏览器做安全检查）
- 找出网页上的视频和音乐，支持 HLS（AES-128）和 DASH
- 通过 yt-dlp 支持 YouTube 和 Bilibili
- 界面语言：粤语、繁体中文、简体中文、英文；浅色和深色外观

**不支持：** DRM 保护内容、直播、BitTorrent。

**下载安装**

适用于 Windows 10 / 11（64 位）。

1. 到 [Releases](https://github.com/orochislm10/OroGet/releases/latest) 下载最新的 `OroGet-…-windows-x64.zip`，然后解压。
2. 将以下程序放到 `OroGet.exe` 同一个文件夹（只下载普通文件的话可以跳过）：
   - [ffmpeg.exe](https://ffmpeg.org/download.html)：合并视频、转 MP3
   - [yt-dlp.exe](https://github.com/yt-dlp/yt-dlp/releases) 和 [deno.exe](https://github.com/denoland/deno/releases)：YouTube 和 Bilibili 需要
3. 打开 `OroGet.exe`。程序没有数字签名，Windows 可能会显示警告，可先用 Releases 页面上的 SHA-256 核对文件。
4. 在 `chrome://extensions` 或 `edge://extensions` 打开“开发者模式”，点“加载已解压的扩展程序”，选择解压后的 `extension` 文件夹。

**自行编译**

安装 [Go](https://go.dev/dl/) 1.27 或以上和 [Git for Windows](https://git-scm.com/)，在 Git Bash 运行 `sh build.sh`，成品在 `dist/OroGet`。之后按上面第 2 至 4 步操作。

**安全和隐私**
- 只在本机 `127.0.0.1:17865` 接受连接，而且只接受同一个 Windows 用户的程序。
- 设置和下载列表保存在 `%APPDATA%\OroGet`。其中的 `state.json` 有本机令牌和密钥，请勿分享。
- 网站登录不会写入设置。只有打开“使用我的登录”时，才会为 yt-dlp 创建临时 cookie 文件，用完即删。
- 扩展会信任首次配对时应答的程序，所以请先打开 OroGet，再加载扩展。

**使用责任：** 请只下载你有权下载的内容，并遵守网站条款和当地法律。

**许可证：** [MIT](LICENSE)，© 2026 OROCHI（orochislm10）。可以自由使用、修改和分享，包括商业用途；分享时必须保留 [LICENSE](LICENSE) 内的版权和许可声明。ffmpeg、yt-dlp 和 Deno 各有自己的许可证，并不包含在此项目内。

## English

A download manager for Windows with a Chrome / Edge extension. The program is written in Go with the standard library only and has a native Windows window.

**Features**
- Several connections per file, resume, speed limit
- Takes over browser downloads (except programs, which are left to the browser's own checks)
- Finds video and music on web pages, including HLS (AES-128) and DASH
- YouTube and Bilibili through yt-dlp
- Cantonese, Traditional Chinese, Simplified Chinese and English; light and dark

**Not supported:** DRM-protected content, live streams, BitTorrent.

**Download and install**

For Windows 10 / 11 (64-bit).

1. Get the newest `OroGet-…-windows-x64.zip` from [Releases](https://github.com/orochislm10/OroGet/releases/latest) and unpack it.
2. Put these beside `OroGet.exe` (not needed for ordinary file downloads):
   - [ffmpeg.exe](https://ffmpeg.org/download.html): joins video and sound, makes MP3
   - [yt-dlp.exe](https://github.com/yt-dlp/yt-dlp/releases) and [deno.exe](https://github.com/denoland/deno/releases): needed for YouTube and Bilibili
3. Start `OroGet.exe`. It is not digitally signed, so Windows may show a warning; you can check the file against the SHA-256 on the Releases page first.
4. In `chrome://extensions` or `edge://extensions`, switch on Developer mode, press "Load unpacked" and choose the unpacked `extension` folder.

**Build it yourself**

Install [Go](https://go.dev/dl/) 1.27 or newer and [Git for Windows](https://git-scm.com/), then run `sh build.sh` in Git Bash. The result is in `dist/OroGet`. Then follow steps 2 to 4 above.

**Security and privacy**
- Listens on `127.0.0.1:17865` only, and only talks to programs of the same Windows user.
- Settings and the download list are in `%APPDATA%\OroGet`. Its `state.json` holds a local token and key: do not share it.
- Site logins are never saved in the settings. A temporary cookie file is made for yt-dlp only when "Use my login" is on, and deleted afterwards.
- The extension trusts the program that answers at the first pairing, so start OroGet before loading the extension.

**Your responsibility:** only download what you have the right to download, and follow the site's terms and your local law.

**License:** [MIT](LICENSE), © 2026 OROCHI (orochislm10). You may use, change and share it, also commercially, as long as the copyright and license notice in [LICENSE](LICENSE) stays with it. ffmpeg, yt-dlp and Deno have their own licenses and are not part of this project.
