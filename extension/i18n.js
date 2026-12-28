"use strict";
// Texts are written in Cantonese; this table holds English, Simplified and Traditional Chinese. The app decides the language.
var TEXTS = {
  "Chrome 限制咗 OroGet 喺網頁度運作，所以影片上面冇下載掣。": ["Chrome is keeping OroGet off web pages, so videos have no download button.", "Chrome 限制了 OroGet 在网页上运行，所以视频上没有下载按钮。", "Chrome 限制了 OroGet 在網頁上運作，所以影片上沒有下載按鈕。"],
  "允許": ["Allow", "允许", "允許"], "開返": ["Turn on", "重新打开", "重新開啟"], "打開詳細資料": ["Open details", "打开详情", "開啟詳細資料"],
  "喺擴展嘅詳細資料度，將「網站存取權」改做「所有網站」。": ["In the extension's details, set site access to “On all sites”.", "在扩展详情中，将“网站访问权限”改为“在所有网站上”。", "在擴充功能詳細資料中，將「網站存取權」改為「所有網站」。"],
  "影片上面嘅下載掣熄咗。": ["The download button on videos is switched off.", "视频上的下载按钮已关闭。", "影片上的下載按鈕已關閉。"],
  "下載影片": ["Download video", "下载视频", "下載影片"], "下載": ["Download", "下载", "下載"], "睇緊…": ["Looking…", "正在查看…", "正在查看…"], "已加入": ["Added", "已添加", "已加入"], "再試": ["Try again", "重试", "重試"], "收埋": ["Hide", "隐藏", "隱藏"],
  "網頁遮住咗呢個掣。撳瀏覽器右上角嘅 OroGet 圖示下載。": ["The page covers this button. Use the OroGet icon at the top right of the browser.", "网页遮住了此按钮。请点浏览器右上角的 OroGet 图标下载。", "網頁遮住了此按鈕。請按瀏覽器右上角的 OroGet 圖示下載。"],
  "影片": ["Video", "视频", "影片"], "音訊": ["Audio", "音频", "音訊"], "約 ": ["about ", "约 ", "約 "],
  "睇緊呢頁有咩可以下載…": ["Looking for downloads on this page…", "正在查看此页可下载的内容…", "正在查看此頁可下載的內容…"], "再睇一次…": ["Looking again…", "正在重新查看…", "正在重新查看…"],
  "未搵到影片或者音樂。撳播放先，再開返呢度。": ["No video or music found yet. Start playing it, then open this again.", "还没找到视频或音乐。请先点播放，再打开这里。", "還沒找到影片或音樂。請先按播放，再開啟這裡。"],
  "用我嘅登入：": ["Use my login: ", "使用我的登录：", "使用我的登入："],
  "會將你呢個網站嘅登入資料交畀呢部電腦嘅 yt-dlp。用得多，網站有可能限制你個帳號，唔好用主帳號大量下載。": ["This passes your login for this site to yt-dlp on this computer. Heavy use may get your account limited, so avoid your main account.", "会把你在此网站的登录信息交给这台电脑上的 yt-dlp。使用过多，网站可能限制你的账号，请勿用主账号大量下载。", "會把你在此網站的登入資料交給這台電腦上的 yt-dlp。使用過多，網站可能限制你的帳號，請勿用主帳號大量下載。"],
  "自動接管瀏覽器下載": ["Take over browser downloads", "自动接管浏览器下载", "自動接管瀏覽器下載"], "影片上面顯示下載掣": ["Show a button on videos", "在视频上显示下载按钮", "在影片上顯示下載按鈕"], "打開下載清單": ["Open the download list", "打开下载列表", "開啟下載清單"],
  "已連接": ["Connected", "已连接", "已連線"], "未連接": ["Not connected", "未连接", "未連線"], "下載中": ["Downloading", "下载中", "下載中"], "已暫停": ["Paused", "已暂停", "已暫停"], "已完成": ["Finished", "已完成", "已完成"], "失敗": ["Failed", "失败", "失敗"], "合併緊…": ["Joining…", "正在合并…", "正在合併…"], "等緊…": ["Waiting…", "等待中…", "等待中…"], "設定": ["Settings", "设置", "設定"], "暫停": ["Pause", "暂停", "暫停"], "繼續": ["Resume", "继续", "繼續"],
  "連接埠上面嘅程式唔係之前嗰個 OroGet，所以冇交任何資料畀佢。": ["The program answering is not the OroGet paired before, so nothing was given to it.", "应答的程序不是之前配对的 OroGet，因此没有把任何数据交给它。", "回應的程式不是之前配對的 OroGet，因此沒有把任何資料交給它。"],
  "如果你啱啱重裝過 OroGet 或者刪過佢嘅設定，先至撳「重新配對」。唔係嘅話，可能有另一個程式扮佢。": ["Pair again only if you have just reinstalled OroGet or deleted its settings. Otherwise another program may be pretending to be it.", "只有刚重装过 OroGet 或删除过它的设置时，才点“重新配对”。否则可能有其他程序在冒充它。", "只有剛重裝過 OroGet 或刪除過它的設定時，才按「重新配對」。否則可能有其他程式在冒充它。"],
  "重新配對": ["Pair again", "重新配对", "重新配對"], "OroGet.exe 太舊，要開新版先用得。": ["OroGet.exe is too old. Start the new version.", "OroGet.exe 版本太旧，请打开新版。", "OroGet.exe 版本太舊，請開啟新版。"],
  "搵唔到呢個帳號，重新打開再試。": ["That account was not found. Open this again and retry.", "找不到这个账号，请重新打开再试。", "找不到這個帳號，請重新開啟再試。"],
  "Google 要你再登入一次。喺啱啱開嗰頁登入，再返嚟揀。": ["Google wants you to sign in again. Do it on the page that just opened, then choose again.", "Google 要求你重新登录。请在刚打开的页面登录，然后再回来选择。", "Google 要求你重新登入。請在剛開啟的頁面登入，然後再回來選擇。"],
  "轉唔到帳號。喺 YouTube 右上角轉咗，再返嚟就得。": ["Could not switch the account. Switch it at the top right of YouTube, then come back.", "无法切换账号。请在 YouTube 右上角切换后再回来。", "無法切換帳號。請在 YouTube 右上角切換後再回來。"],
  "讀唔到帳號清單。會用你喺 YouTube 揀緊嗰個帳號。": ["Cannot read the account list. The account now chosen on YouTube is used.", "无法读取账号列表。会使用你在 YouTube 当前选择的账号。", "無法讀取帳號清單。會使用你在 YouTube 目前選擇的帳號。"],
  "加另一個帳號": ["Add another account", "添加其他账号", "新增其他帳號"],
  "登入 YouTube": ["Sign in to YouTube", "登录 YouTube", "登入 YouTube"],
  "呢個瀏覽器未登入 YouTube。": ["This browser is not signed in to YouTube.", "此浏览器尚未登录 YouTube。", "此瀏覽器尚未登入 YouTube。"],
  "用邊個帳號": ["Which account to use", "使用哪个账号", "使用哪個帳號"],
  "睇緊有邊啲帳號…": ["Looking for your accounts…", "正在查看账号…", "正在查看帳號…"],
  "轉緊帳號…": ["Switching account…", "正在切换账号…", "正在切換帳號…"],
  "用 OroGet 下載": ["Download with OroGet", "用 OroGet 下载", "用 OroGet 下載"],
  "OroGet 唔認得呢個擴展，可能版本唔夾。": ["OroGet does not know this extension. The versions may not match.", "OroGet 无法识别此扩展，版本可能不匹配。", "OroGet 無法識別此擴充功能，版本可能不符。"],
  "OroGet 未開。喺桌面資料夾撳兩下 OroGet.exe。": ["OroGet is not running. Double-click OroGet.exe.", "OroGet 未启动。请双击 OroGet.exe。", "OroGet 未啟動。請按兩下 OroGet.exe。"], "OroGet 太耐冇回應。": ["OroGet did not answer in time.", "OroGet 太久没有响应。", "OroGet 太久沒有回應。"], "出錯": ["Something went wrong", "出错", "發生錯誤"],
  "呢個項目已經過期，重新載入網頁再試。": ["This item has expired. Reload the page and try again.", "此项目已过期，请重新加载网页后再试。", "此項目已過期，請重新載入網頁後再試。"], "呢個連結唔可以直接下載，試下撳擴展圖示揀。": ["This link cannot be downloaded directly. Try the OroGet icon instead.", "此链接无法直接下载，请点扩展图标选择。", "此連結無法直接下載，請按擴充功能圖示選擇。"],
};
var LANG = /^zh-(HK|MO)/i.test(navigator.language) ? "yue" : /^zh-(TW|Hant)/i.test(navigator.language) ? "zh-Hant" : /^zh/i.test(navigator.language) ? "zh-Hans" : "en";
var T = (s) => TEXTS[s]?.[["en", "zh-Hans", "zh-Hant"].indexOf(LANG)] ?? s;
// in web pages the language comes with the first answer of background.js instead
var langReady = location.protocol === "chrome-extension:" ? chrome.storage.local.get("lang").then((v) => { if (v.lang) LANG = v.lang; }).catch(() => {}) : Promise.resolve();
if (location.protocol === "chrome-extension:") chrome.storage.onChanged.addListener((c, area) => { if (area === "local" && c.lang) LANG = c.lang.newValue; });
