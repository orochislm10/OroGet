package main

import "sync/atomic"

// Every message is written in Cantonese in the code; this table holds English, Simplified and Traditional Chinese.
// Languages: "yue", "en", "zh-Hans", "zh-Hant". An empty setting follows Windows.

var langNow atomic.Value

func lang() string {
	if s, ok := langNow.Load().(string); ok {
		return s
	}
	return "yue"
}

func setLang(s string) {
	if s == "" {
		s = systemLang()
	}
	langNow.Store(s)
}

func validLang(s string) bool {
	return s == "" || s == "yue" || s == "en" || s == "zh-Hans" || s == "zh-Hant"
}

func tr(s string) string {
	if i, ok := map[string]int{"en": 0, "zh-Hans": 1, "zh-Hant": 2}[lang()]; ok {
		if m, ok := messages[s]; ok {
			return m[i]
		}
	}
	return s
}

var messages = map[string][3]string{
	// download core
	"磁碟空間不足":  {"Not enough disk space", "磁盘空间不足", "磁碟空間不足"},
	"私人視窗嘅下載": {"Download from a private window", "无痕窗口的下载", "無痕視窗的下載"},
	"網站想叫 OroGet 連去你部機或者屋企網絡，已經擋住":          {"Blocked: the site tried to send OroGet to this PC or your home network", "已拦截：网站试图让 OroGet 连接到本机或家庭网络", "已攔截：網站試圖讓 OroGet 連到本機或家用網路"},
	"程式檔留返畀瀏覽器檢查同下載":                        {"Programs are left to the browser, which checks them", "程序文件留给浏览器检查和下载", "程式檔留給瀏覽器檢查和下載"},
	"呢隻碟記唔到「來自互聯網」標記，Windows 唔會警告。請喺資料夾自己開": {"This drive cannot keep the “from the internet” mark, so Windows would not warn. Open the file from the folder yourself", "此磁盘无法保存“来自互联网”标记，Windows 不会警告。请在文件夹中自行打开", "此磁碟無法保存「來自網際網路」標記，Windows 不會警告。請在資料夾中自行開啟"},
	"儲存位置只可以喺 OroGet 視窗改":                   {"The download folder can only be changed in the OroGet window", "保存位置只能在 OroGet 窗口中更改", "儲存位置只能在 OroGet 視窗中變更"},
	"轉址太多次":               {"Too many redirects", "重定向次数过多", "重新導向次數過多"},
	"只支援 http / https 連結": {"Only http and https links work", "只支持 http / https 链接", "只支援 http / https 連結"},
	"伺服器拒絕（%d）：連結可能過期或者要登入，返網頁重新撳一次下載": {"The server refused (%d). The link may have expired or need a login. Start the download from the web page again", "服务器拒绝（%d）：链接可能已过期或需要登录，请回到网页重新点一次下载", "伺服器拒絕（%d）：連結可能已過期或需要登入，請回到網頁重新按一次下載"},
	"搵唔到檔案（404）":       {"File not found (404)", "找不到文件（404）", "找不到檔案（404）"},
	"伺服器回應 %d":         {"The server answered %d", "服务器返回 %d", "伺服器回應 %d"},
	"開唔到資料夾：%v":        {"Cannot open the folder: %v", "无法打开文件夹：%v", "無法開啟資料夾：%v"},
	"寫唔到檔案：%v":         {"Cannot write the file: %v", "无法写入文件：%v", "無法寫入檔案：%v"},
	"磁碟空間不足或者寫唔到：%v":   {"Not enough disk space, or cannot write: %v", "磁盘空间不足或无法写入：%v", "磁碟空間不足或無法寫入：%v"},
	"寫入失敗：%v":          {"Writing failed: %v", "写入失败：%v", "寫入失敗：%v"},
	"檔案大細唔啱（%d / %d）":  {"Wrong file size (%d / %d)", "文件大小不符（%d / %d）", "檔案大小不符（%d / %d）"},
	"搬唔到完成檔：%v":        {"Cannot move the finished file: %v", "无法移动已完成的文件：%v", "無法移動已完成的檔案：%v"},
	"連線斷咗，未完成":         {"The connection dropped before the end", "连接中断，未完成", "連線中斷，未完成"},
	"伺服器上面個檔案改咗，要重新下載": {"The file changed on the server. Download it again", "服务器上的文件已更改，需要重新下载", "伺服器上的檔案已更改，需要重新下載"},
	"伺服器畀錯咗範圍，唔可以分段下載": {"The server sent the wrong part of the file", "服务器返回的范围有误，无法分段下载", "伺服器傳回的範圍有誤，無法分段下載"},
	"寫唔到磁碟：%v":         {"Cannot write to the disk: %v", "无法写入磁盘：%v", "無法寫入磁碟：%v"},
	"連線逾時":             {"The connection timed out", "连接超时", "連線逾時"},
	"搵唔到伺服器：":          {"Server not found: ", "找不到服务器：", "找不到伺服器："},
	// streams
	"呢條片有 DRM 版權保護，唔支援下載":      {"This video is protected by DRM and cannot be downloaded", "此视频有 DRM 版权保护，不支持下载", "此影片有 DRM 版權保護，不支援下載"},
	"播放清單入面冇影片片段":              {"The playlist holds no video parts", "播放列表中没有视频片段", "播放清單中沒有影片片段"},
	"呢個係直播，暫時唔支援":              {"Live streams are not supported yet", "这是直播，暂不支持", "這是直播，暫不支援"},
	"MPD 格式有錯":                 {"The MPD file is damaged", "MPD 格式有误", "MPD 格式有誤"},
	"片段太多":                     {"Too many parts", "片段太多", "片段太多"},
	"呢種 MPD 暫時唔支援":             {"This kind of MPD is not supported yet", "暂不支持这种 MPD", "暫不支援這種 MPD"},
	"MPD 讀唔到：%v":               {"Cannot read the MPD: %v", "无法读取 MPD：%v", "無法讀取 MPD：%v"},
	"呢條片分咗 %d 段（多數有插廣告），暫時唔支援": {"This video is split into %d periods (usually for ads), which is not supported yet", "此视频分为 %d 段（通常插有广告），暂不支持", "此影片分為 %d 段（通常插有廣告），暫不支援"},
	"呢個 MPD 太大":                {"This MPD is too large", "此 MPD 太大", "此 MPD 太大"},
	"MPD 入面冇影片":                {"The MPD holds no video", "MPD 中没有视频", "MPD 中沒有影片"},
	"呢個唔係影片播放清單":               {"This is not a video playlist", "这不是视频播放列表", "這不是影片播放清單"},
	"攞唔到解密鎖匙":                  {"Cannot get the decryption key", "无法获取解密密钥", "無法取得解密金鑰"},
	"片段範圍有錯":                   {"Wrong part range", "片段范围有误", "片段範圍有誤"},
	"解密參數有錯":                   {"Wrong decryption settings", "解密参数有误", "解密參數有誤"},
	"片段唔完整":                    {"A part is incomplete", "片段不完整", "片段不完整"},
	"片段唔見咗：%v":                 {"A part is missing: %v", "片段丢失：%v", "片段遺失：%v"},
	"合併寫入失敗（磁碟滿？）：%v":          {"Joining failed (disk full?): %v", "合并写入失败（磁盘已满？）：%v", "合併寫入失敗（磁碟已滿？）：%v"},
	"ffmpeg 合併失敗：":             {"ffmpeg could not join the file: ", "ffmpeg 合并失败：", "ffmpeg 合併失敗："},
	"搵唔到 ffmpeg，所以未轉做 mp4":     {"ffmpeg is missing, so this was not turned into mp4", "找不到 ffmpeg，因此未转为 mp4", "找不到 ffmpeg，因此未轉為 mp4"},
	// video sites
	"搵唔到 yt-dlp.exe 或者 deno.exe，要放喺 OroGet.exe 隔籬": {"yt-dlp.exe or deno.exe is missing. Put them next to OroGet.exe", "找不到 yt-dlp.exe 或 deno.exe，请放在 OroGet.exe 旁边", "找不到 yt-dlp.exe 或 deno.exe，請放在 OroGet.exe 旁邊"},
	"寫唔到臨時檔：%v": {"Cannot write a temporary file: %v", "无法写入临时文件：%v", "無法寫入暫存檔：%v"},
	"網站唔畀直接攞。喺瀏覽器播住條片幾秒，再撳影片上面嘅下載掣": {"The site refused a direct request. Play the video in the browser for a few seconds, then press the download button on it", "网站拒绝直接获取。请在浏览器播放视频几秒，再点视频上的下载按钮", "網站拒絕直接取得。請在瀏覽器播放影片幾秒，再按影片上的下載按鈕"},
	"片段格式有錯":                                       {"Wrong part format", "片段格式有误", "片段格式有誤"},
	"寫唔到磁碟，可能已經滿咗":                                 {"Cannot write to the disk, it may be full", "无法写入磁盘，可能已满", "無法寫入磁碟，可能已滿"},
	"影片頁面關咗，未攞齊。返去條片再撳一次下載":                        {"The video page was closed before everything arrived. Go back to the video and press download again", "视频页面已关闭，未获取完整。请返回视频再点一次下载", "影片頁面已關閉，未取得完整。請返回影片再按一次下載"},
	"YouTube 今次唔畀呢個畫質，揀第二個試下":                      {"YouTube did not give this quality. Try another one", "YouTube 这次没有提供此画质，请试其他画质", "YouTube 這次沒有提供此畫質，請試其他畫質"},
	"頁面已經轉咗第二條片。播返想要嗰條幾秒，再撳下載":                     {"The page has moved to another video. Play the one you want for a few seconds, then press download", "页面已换到其他视频。请播放想要的视频几秒，再点下载", "頁面已換到其他影片。請播放想要的影片幾秒，再按下載"},
	"YouTube 要重新載入頁面。撳重新整理，播幾秒，再撳下載":               {"YouTube wants the page reloaded. Reload it, play for a few seconds, then press download", "YouTube 要求重新加载页面。请刷新，播放几秒，再点下载", "YouTube 要求重新載入頁面。請重新整理，播放幾秒，再按下載"},
	"YouTube 未畀晒成條片（%s）。過一陣再試，或者撳繼續用另一個方法":         {"YouTube did not give the whole video (%s). Try later, or press continue to use another way", "YouTube 没有提供完整视频（%s）。请稍后再试，或点继续改用其他方法", "YouTube 沒有提供完整影片（%s）。請稍後再試，或按繼續改用其他方法"},
	"YouTube 未信任呢個瀏覽器，只畀咗開頭一段。照常播多陣再試，或者撳繼續用另一個方法": {"YouTube does not trust this browser yet and gave only the beginning. Play on for a while and try again, or press continue to use another way", "YouTube 尚未信任此浏览器，只提供了开头一段。请继续播放一会儿再试，或点继续改用其他方法", "YouTube 尚未信任此瀏覽器，只提供了開頭一段。請繼續播放一會兒再試，或按繼續改用其他方法"},
	"搵唔到 ffmpeg.exe，合併唔到影片同聲音":                     {"ffmpeg.exe is missing, so picture and sound cannot be joined", "找不到 ffmpeg.exe，无法合并视频和声音", "找不到 ffmpeg.exe，無法合併影片和聲音"},
	"合併失敗：%s": {"Joining failed: %s", "合并失败：%s", "合併失敗：%s"},
	"Bilibili 暫時擋住呢個網絡，過一陣再試或者轉條節點": {"Bilibili is blocking this network for now. Try later or switch your proxy", "Bilibili 暂时拦截了此网络，请稍后再试或更换节点", "Bilibili 暫時封鎖了此網路，請稍後再試或更換節點"},
	"呢條片要大會員先睇到":                    {"This video needs a premium membership", "此视频需要大会员", "此影片需要大會員"},
	"呢條係私人影片":                       {"This video is private", "这是私享视频", "這是私人影片"},
	"呢條片睇唔到（可能有地區限制或者已經刪除）":         {"This video is unavailable (blocked in your region or deleted)", "此视频无法观看（可能有地区限制或已删除）", "此影片無法觀看（可能有地區限制或已刪除）"},
	"網站可能改咗嘢。去設定撳「更新」再試":            {"The site may have changed. Choose “Update” in Settings and try again", "网站可能有改动。请到设置点“更新”后再试", "網站可能有改動。請到設定按「更新」後再試"},
	"yt-dlp 出錯，冇講原因":                {"yt-dlp failed without a reason", "yt-dlp 出错，未说明原因", "yt-dlp 出錯，未說明原因"},
	"網站回覆：%s":                       {"The site said: %s", "网站回复：%s", "網站回覆：%s"},
	"讀唔到影片資料":                       {"Cannot read the video details", "无法读取视频信息", "無法讀取影片資料"},
	"呢個係合集，請開返其中一集再試":               {"This is a collection. Open one episode and try again", "这是合集，请打开其中一集再试", "這是合集，請開啟其中一集再試"},
	"網站冇畀到可以下載嘅影片":                  {"The site offered no video to download", "网站没有提供可下载的视频", "網站沒有提供可下載的影片"},
	"搵唔到 ffmpeg.exe，轉唔到 MP3":        {"ffmpeg.exe is missing, so MP3 is not possible", "找不到 ffmpeg.exe，无法转为 MP3", "找不到 ffmpeg.exe，無法轉為 MP3"},
	"轉 MP3 失敗：%s":                   {"Converting to MP3 failed: %s", "转换 MP3 失败：%s", "轉換 MP3 失敗：%s"},
	"yt-dlp 完成咗，但係搵唔到檔案":            {"yt-dlp finished, but the file is missing", "yt-dlp 已完成，但找不到文件", "yt-dlp 已完成，但找不到檔案"},
	"開唔到 yt-dlp：%v":                 {"Cannot start yt-dlp: %v", "无法启动 yt-dlp：%v", "無法啟動 yt-dlp：%v"},
	"檢查時有錯，請播放睇下":                   {"The check found a problem. Please play it to see", "检查时出错，请播放确认", "檢查時出錯，請播放確認"},
	"落到嘅檔案冇畫面，請再試或者揀第二個畫質":          {"The file has no picture. Try again or choose another quality", "下载的文件没有画面，请重试或选择其他画质", "下載的檔案沒有畫面，請重試或選擇其他畫質"},
	"落到嘅檔案冇聲，請再試":                   {"The file has no sound. Try again", "下载的文件没有声音，请重试", "下載的檔案沒有聲音，請重試"},
	" · 有畫面有聲":                      {" · picture and sound OK", " · 有画面有声音", " · 有畫面有聲音"},
	" · 呢條片冇聲":                      {" · this video has no sound", " · 此视频没有声音", " · 此影片沒有聲音"},
	"有聲":                            {"Sound OK", "有声音", "有聲音"},
	"搵唔到 yt-dlp.exe":                {"yt-dlp.exe is missing", "找不到 yt-dlp.exe", "找不到 yt-dlp.exe"},
	"等影片下載完先更新":                     {"Wait for the video downloads to finish first", "请等视频下载完再更新", "請等影片下載完再更新"},
	// requests and settings
	"連結唔啱，要 http 或者 https 開頭":       {"That is not a link. It must start with http or https", "链接不对，需以 http 或 https 开头", "連結不正確，需以 http 或 https 開頭"},
	"呢個唔係 YouTube 或者 Bilibili 影片連結": {"This is not a YouTube or Bilibili video link", "这不是 YouTube 或 Bilibili 视频链接", "這不是 YouTube 或 Bilibili 影片連結"},
	"影片.mp4": {"Video.mp4", "视频.mp4", "影片.mp4"},
	"同瀏覽器見到嘅檔案唔同，留返畀瀏覽器下載":                                  {"Not the same file the browser sees, so the browser keeps it", "与浏览器看到的文件不同，留给浏览器下载", "與瀏覽器看到的檔案不同，留給瀏覽器下載"},
	"下載資料夾用唔到：%v":                                           {"Cannot use the download folder: %v", "下载文件夹无法使用：%v", "下載資料夾無法使用：%v"},
	"搵唔到呢個項目":                                               {"This item is gone", "找不到此项目", "找不到此項目"},
	"檔案唔喺度":                                                 {"The file is not there any more", "文件已不在原处", "檔案已不在原處"},
	"唔識呢個動作":                                                {"Unknown action", "未知操作", "未知操作"},
	"資料夾要寫完整路徑，例如 D:\\下載":                                   {"Give the full folder path, such as D:\\Downloads", "文件夹需填写完整路径，例如 D:\\下载", "資料夾需填寫完整路徑，例如 D:\\下載"},
	"資料夾用唔到：%v":                                             {"Cannot use the folder: %v", "文件夹无法使用：%v", "資料夾無法使用：%v"},
	"代理格式：http://127.0.0.1:7890 或者 socks5://127.0.0.1:7890": {"Proxy format: http://127.0.0.1:7890 or socks5://127.0.0.1:7890", "代理格式：http://127.0.0.1:7890 或 socks5://127.0.0.1:7890", "代理格式：http://127.0.0.1:7890 或 socks5://127.0.0.1:7890"},
	"改唔到開機自動開，可能俾防毒軟件攔咗":                                    {"Cannot change the startup setting. Your antivirus may be blocking it", "无法更改开机启动，可能被杀毒软件拦截", "無法更改開機啟動，可能被防毒軟體攔截"},
	// window
	"下載": {"Download", "下载", "下載"}, "設定": {"Settings", "设置", "設定"}, "下載中": {"Downloading", "下载中", "下載中"}, "未完成": {"Not finished", "未完成", "未完成"}, "已完成": {"Finished", "已完成", "已完成"},
	"清空清單": {"Clear list", "清空列表", "清空清單"}, "只清走清單，檔案會保留": {"Only clears the list. Your files stay", "只清空列表，文件会保留", "只清空清單，檔案會保留"},
	"貼上檔案、YouTube 或者 Bilibili 連結": {"Paste a file, YouTube or Bilibili link", "粘贴文件、YouTube 或 Bilibili 链接", "貼上檔案、YouTube 或 Bilibili 連結"},
	"未有下載": {"No downloads yet", "暂无下载", "尚無下載"}, "複製條連結，喺呢度撳 Ctrl + V 就會開始": {"Copy a link, then press Ctrl + V here to start", "复制链接，在这里按 Ctrl + V 即可开始", "複製連結，在這裡按 Ctrl + V 即可開始"},
	"睇緊有咩畫質…": {"Finding the qualities…", "正在查看可选画质…", "正在查看可選畫質…"}, "大約要幾秒": {"This takes a few seconds", "大约需要几秒", "大約需要幾秒"},
	"影片": {"Video", "视频", "影片"}, "音訊": {"Audio", "音频", "音訊"}, "約 ": {"about ", "约 ", "約 "}, "取消": {"Cancel", "取消", "取消"},
	"開啟": {"Open", "打开", "開啟"}, "喺資料夾顯示": {"Show in folder", "在文件夹中显示", "在資料夾中顯示"}, "暫停": {"Pause", "暂停", "暫停"}, "繼續": {"Resume", "继续", "繼續"}, "再試": {"Try again", "重试", "重試"},
	"由清單移除（檔案會保留）": {"Remove from the list (the file stays)", "从列表移除（文件会保留）", "從清單移除（檔案會保留）"}, "取消下載": {"Cancel the download", "取消下载", "取消下載"}, "刪除？": {"Delete?", "删除？", "刪除？"},
	"檔案已經搬走或者刪除": {"The file was moved or deleted", "文件已移走或删除", "檔案已移走或刪除"}, "等緊前面嘅下載": {"Waiting for earlier downloads", "等待前面的下载", "等待前面的下載"}, "合併緊影片…": {"Joining picture and sound…", "正在合并视频…", "正在合併影片…"},
	"已暫停": {"Paused", "已暂停", "已暫停"}, "連接緊…": {"Connecting…", "正在连接…", "正在連線…"}, "剩返 %s": {"%s left", "剩余 %s", "剩餘 %s"}, "%d 線程": {"%d connections", "%d 线程", "%d 線程"},
	"%d 秒": {"%d s", "%d 秒", "%d 秒"}, "%d 分鐘": {"%d min", "%d 分钟", "%d 分鐘"}, "%.1f 小時": {"%.1f h", "%.1f 小时", "%.1f 小時"},
	"搵唔到 ffmpeg.exe，串流影片轉唔到 mp4": {"ffmpeg.exe is missing, so streams cannot become mp4", "找不到 ffmpeg.exe，流媒体视频无法转为 mp4", "找不到 ffmpeg.exe，串流影片無法轉為 mp4"},
	"語言": {"Language", "语言", "語言"}, "跟 Windows": {"Same as Windows", "跟随 Windows", "跟隨 Windows"}, "儲存位置": {"Save to", "保存位置", "儲存位置"}, "揀…": {"Browse…", "浏览…", "瀏覽…"}, "揀儲存位置": {"Choose where to save", "选择保存位置", "選擇儲存位置"},
	"一般 8 條就夠。太多可能會俾網站封。": {"8 is usually enough. Too many may get you blocked.", "一般 8 条就够。太多可能会被网站封锁。", "一般 8 條就夠。太多可能會被網站封鎖。"},
	"開機自動開": {"Start with Windows", "开机自动启动", "開機自動啟動"},

	"自動": {"Automatic", "自动", "自動"},
	"下載時同網站講你用邊個瀏覽器。平時用自動就得；有啲網站認住瀏覽器先畀下載，先至要轉。YouTube 同 Bilibili 唔受影響。": {"Tells websites which browser you use. Automatic is best; change it only for sites that allow downloads from certain browsers. YouTube and Bilibili are not affected.", "下载时告诉网站你使用哪个浏览器。平时用自动即可；只有某些网站限定浏览器才需要更改。YouTube 和 Bilibili 不受影响。", "下載時告訴網站你使用哪個瀏覽器。平時用自動即可；只有某些網站限定瀏覽器才需要更改。YouTube 和 Bilibili 不受影響。"},
	"User-Agent 太長，最多 500 個字": {"The User-Agent is too long, 500 characters at most", "User-Agent 太长，最多 500 个字符", "User-Agent 太長，最多 500 個字元"}, "User-Agent 只可以用英文、數字同符號": {"The User-Agent can only hold English letters, digits and symbols", "User-Agent 只能使用英文、数字和符号", "User-Agent 只能使用英文、數字和符號"},
	"更新緊…": {"Updating…", "正在更新…", "正在更新…"}, "而家係最新版：%s": {"Up to date: %s", "已是最新版：%s", "已是最新版：%s"},
	"結束 OroGet": {"Quit OroGet", "退出 OroGet", "結束 OroGet"}, "打開 OroGet": {"Open OroGet", "打开 OroGet", "開啟 OroGet"},
	"下載完成": {"Download finished", "下载完成", "下載完成"}, "下載失敗": {"Download failed", "下载失败", "下載失敗"}, "OroGet 仲喺度行緊": {"OroGet is still running", "OroGet 仍在运行", "OroGet 仍在執行"}, "撳呢個圖示就可以打開返。右擊可以結束。": {"Click this icon to open it again. Right-click to quit.", "点击此图标可重新打开，右键可退出。", "按此圖示可重新開啟，按右鍵可結束。"},
	"另一個程式用咗 OroGet 嘅埠（%d），開唔到。": {"Another program is using OroGet's port (%d), so it cannot start.", "OroGet 的端口（%d）被其他程序占用，无法启动。", "OroGet 的連接埠（%d）被其他程式佔用，無法啟動。"},
	"一般": {"General", "常规", "一般"}, "網絡": {"Network", "网络", "網路"}, "結束": {"Quit", "退出", "結束"},
	"全部": {"All", "全部", "全部"}, "音樂": {"Music", "音乐", "音樂"}, "檔案": {"Files", "文件", "檔案"}, "磁碟剩返 %s": {"%s free on disk", "磁盘剩余 %s", "磁碟剩餘 %s"}, "%d 個下載緊": {"%d downloading", "%d 个正在下载", "%d 個正在下載"},
	"全部暫停": {"Pause all", "全部暂停", "全部暫停"}, "全部繼續": {"Resume all", "全部继续", "全部繼續"}, "外觀": {"Appearance", "外观", "外觀"}, "淺色": {"Light", "浅色", "淺色"}, "深色": {"Dark", "深色", "深色"},
	"每個檔案用幾多線程": {"Connections per file", "每个文件使用的线程", "每個檔案使用的線程"}, "同時下載幾多個": {"Downloads at once", "同时下载数量", "同時下載數量"}, "限速": {"Speed limit", "限速", "限速"}, "唔限": {"None", "不限", "不限"},
	"代理": {"Proxy", "代理", "代理"}, "唔用代理": {"No proxy", "不使用代理", "不使用代理"}, "自己填": {"Custom", "自定义", "自訂"}, "套用": {"Apply", "应用", "套用"},
	"影片網站元件": {"Video site support", "视频网站组件", "影片網站元件"}, "YouTube 或者 Bilibili 突然下載唔到，先試更新。": {"If YouTube or Bilibili suddenly stops working, try updating first.", "YouTube 或 Bilibili 突然无法下载时，请先尝试更新。", "YouTube 或 Bilibili 突然無法下載時，請先嘗試更新。"}, "更新": {"Update", "更新", "更新"},
}
