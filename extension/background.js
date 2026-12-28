"use strict";
importScripts("i18n.js", "accounts.js");
// the app's key and the switches are not for the scripts inside web pages; those get what they need by message
chrome.storage.local.setAccessLevel({ accessLevel: "TRUSTED_CONTEXTS" }).catch(() => {});
chrome.storage.onChanged.addListener(async (c, area) => {
  if (area !== "local" || !c.button) return;
  for (const t of await chrome.tabs.query({})) chrome.tabs.sendMessage(t.id, { do: "button", on: c.button.newValue !== false }).catch(() => {});
});
const APP = "http://127.0.0.1:17865";
const MAX_ITEMS = 60;
const MEDIA_EXT = /\.(mp4|m4v|webm|mkv|mov|flv|avi|wmv|mp3|m4a|aac|flac|ogg|opus|wav)$/i;
const SEGMENT = /\.(ts|m4s|m4f|cmfv|cmfa|init)$/i;
const DEFAULTS = { capture: true, button: true, minMB: 1, ytLogin: false, biliLogin: false };

// These sites send picture and sound in separate scrambled pieces, so the app hands the page address to yt-dlp.
function sitePage(raw) {
  let u;
  try { u = new URL(raw); } catch { return null; }
  const h = u.hostname, p = u.pathname.split("/").filter(Boolean);
  if (h === "youtu.be" || /^(www\.|m\.|music\.)?youtube\.com$/.test(h)) {
    const id = h === "youtu.be" ? p[0] : p[0] === "watch" ? u.searchParams.get("v") : /^(shorts|live|embed)$/.test(p[0]) ? p[1] : "";
    return /^[\w-]{11}$/.test(id || "") ? { site: "YouTube", url: "https://www.youtube.com/watch?v=" + id, login: "ytLogin", home: "https://www.youtube.com/" } : null;
  }
  if (/^(www\.|m\.)?bilibili\.com$/.test(h)) {
    const b = { site: "Bilibili", login: "biliLogin", home: "https://www.bilibili.com/" };
    if (p.length > 1 && /^[a-z]{2}(-[A-Za-z]{2,4})?$/.test(p[0])) p.shift(); // /zh-Hans/video/...
    const bv = u.searchParams.get("bvid") || "";
    if (p[0] !== "video" && /^(BV[0-9A-Za-z]{10}|av\d+)$/.test(bv)) return { ...b, url: `https://www.bilibili.com/video/${bv}?p=1` }; // watch later, lists
    if (p[0] === "video" && /^(BV[0-9A-Za-z]{10}|av\d+)$/.test(p[1] || "")) return { ...b, url: `https://www.bilibili.com/video/${p[1]}?p=${parseInt(u.searchParams.get("p"), 10) || 1}` };
    if (p[0] === "bangumi" && p[1] === "play" && /^(ep|ss)\d+$/.test(p[2] || "")) return { ...b, url: "https://www.bilibili.com/bangumi/play/" + p[2] };
  }
  return null;
}
// The only way cookies leave the browser. For YouTube and Bilibili, whatever the address looks like, only when the user has switched the login on.
function loginOf(url) {
  const h = new URL(url).hostname.replace(/\.$/, "");
  return /(^|\.)(youtube\.com|youtu\.be|youtube-nocookie\.com)$/.test(h) ? "ytLogin" : /(^|\.)(bilibili\.com|b23\.tv)$/.test(h) ? "biliLogin" : "";
}
async function cookiesOf(url, store, from, how) {
  const k = loginOf(url), pg = sitePage(url);
  if (k && !(await settings())[k]) return [];
  return cookiesFor(store, pg?.home || url, pg || sameSite(from, url) ? "" : how);
}
// roughly the same site: a.example.com and b.example.com, but a.co.uk and b.co.uk are two
function sameSite(a, b) {
  try {
    const cut = (x) => { const h = new URL(x).hostname; if (/^[\d.]+$|:/.test(h)) return h; const p = h.split("."); return p.slice(p.length > 2 && p.at(-1).length === 2 && p.at(-2).length < 4 ? -3 : -2).join("."); };
    return cut(a) === cut(b);
  } catch { return false; }
}
// a private window has its own cookies: never mix them with the ordinary ones. No store found means no cookies.
async function storeOf(tab) {
  if (!tab) return null;
  const l = await chrome.cookies.getAllCookieStores().catch(() => []);
  return l.find((s) => s.tabIds.includes(tab.id))?.id ?? (tab.incognito ? null : "0");
}
// frame: a page script only learns what its own frame has loaded, and only the page itself knows about the video site
async function itemsOf(tabId, frame) {
  await ready;
  const tab = await chrome.tabs.get(tabId).catch(() => null), y = tab ? sitePage(tab.url) : null; // private windows only get here when the user allowed it in Chrome
  if (y && frame) return [];
  return y ? [{ id: y.url, key: y.url, url: y.url, kind: "yt", size: -1, title: (tab.title || "").replace(/( - YouTube|_哔哩哔哩_bilibili)$/, ""), page: y.url, referer: "", origin: "" }] : (tabs.get(tabId) || []).filter((x) => frame === undefined || (x.frame || 0) === frame);
}
chrome.tabs.onUpdated.addListener((id, c) => {
  if (!c.url && c.status !== "complete") return;
  if (c.status === "complete") setTimeout(() => check(id), 1500);
  itemsOf(id).then((l) => l[0]?.kind === "yt" ? chrome.action.setBadgeText({ tabId: id, text: "1" }) : badge(id)).catch(() => {});
});

// ---- why is there no button? ----
// Chrome lets people limit an extension to "on click": then nothing can run on the page or read the app's answers
const access = () => chrome.permissions.contains({ origins: ["<all_urls>"] });
async function note(m) {
  if (await access()) await api("note", { ...m, v: chrome.runtime.getManifest().version }, 3000);
}
// check puts the button script into a video page where it is missing
async function check(id) {
  const tab = await chrome.tabs.get(id).catch(() => null);
  if (!tab || !sitePage(tab.url)) return;
  const target = { tabId: id };
  try {
    const [r] = await chrome.scripting.executeScript({ target, func: () => !!globalThis.__orogetStop });
    if (r?.result) return;
    await chrome.scripting.executeScript({ target, files: ["i18n.js", "content.js"] });
    note({ why: "script was missing, added" }).catch(() => {});
  } catch (e) { note({ why: "page refused: " + e.message.replace(/https?:\S+/g, "") }).catch(() => {}); }
}

// ---- talking to the app ----
// Any program could sit on OroGet's port while OroGet is closed. So the extension remembers OroGet's public key from the
// first pairing and locks everything it sends with it: only the real OroGet can read a login or give a valid answer.
let token = null, stranger = false;
const bytes = (s) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0));
const text64 = (b) => btoa(String.fromCharCode(...b));
const join = (...l) => {
  const p = l.map((x) => (typeof x === "string" ? new TextEncoder().encode(x) : new Uint8Array(x))), o = new Uint8Array(p.reduce((a, x) => a + x.length, 0));
  let i = 0;
  for (const x of p) { o.set(x, i); i += x.length; }
  return o;
};
const appKey = async () => (await chrome.storage.local.get("appKey")).appKey;
const notOurs = () => { token = null; stranger = true; return Error(T("連接埠上面嘅程式唔係之前嗰個 OroGet，所以冇交任何資料畀佢。")); };
async function lock(path) {
  const raw = bytes(await appKey()), curve = { name: "ECDH", namedCurve: "P-256" };
  const own = await crypto.subtle.generateKey(curve, false, ["deriveBits"]), pub = new Uint8Array(await crypto.subtle.exportKey("raw", own.publicKey));
  const shared = await crypto.subtle.deriveBits({ name: "ECDH", public: await crypto.subtle.importKey("raw", raw, curve, false, []) }, own.privateKey, 256);
  const key = await crypto.subtle.importKey("raw", await crypto.subtle.digest("SHA-256", join("OroGet lock 1", shared, pub, raw)), "AES-GCM", false, ["encrypt", "decrypt"]);
  const how = (iv, about) => ({ name: "AES-GCM", iv, additionalData: join(about) });
  return {
    pub: text64(pub),
    async seal(body) {
      const iv = crypto.getRandomValues(new Uint8Array(12));
      return new Blob([iv, await crypto.subtle.encrypt(how(iv, "ask " + path), key, join(JSON.stringify({ token, at: Date.now(), body })))]);
    },
    async open(status, data) {
      const b = new Uint8Array(data);
      return JSON.parse(new TextDecoder().decode(await crypto.subtle.decrypt(how(b.slice(0, 12), `answer ${status} ${path}`), key, b.slice(12))));
    },
  };
}
async function pair() {
  const r = await fetch(`${APP}/pair?v=${chrome.runtime.getManifest().version}&access=${+(await access())}&button=${+(await settings()).button}`, { method: "POST", credentials: "omit", signal: AbortSignal.timeout(2500) });
  if (!r.ok) throw Error(T("OroGet 唔認得呢個擴展，可能版本唔夾。"));
  const j = await r.json();
  if (!j.key) throw Error(T("OroGet.exe 太舊，要開新版先用得。"));
  const known = await appKey();
  if (known && known !== j.key) throw notOurs();
  if (!known) await chrome.storage.local.set({ appKey: j.key });
  token = j.token;
  stranger = false;
}
// follow takes over the app's language, and loads the new extension files once after the app was updated
async function follow({ lang, version }) {
  const o = await chrome.storage.local.get(["lang", "reloadedFor"]);
  if (lang && lang !== o.lang) { await chrome.storage.local.set({ lang }); LANG = lang; menus(); }
  const num = (v) => String(v).split(".").reduce((a, n) => a * 1000 + (+n || 0), 0);
  if (version && num(version) > num(chrome.runtime.getManifest().version) && o.reloadedFor !== version) {
    await chrome.storage.local.set({ reloadedFor: version });
    chrome.runtime.reload();
  }
}
async function api(path, body, ms = 25000) {
  try {
    if (!token) await pair();
  } catch (e) {
    throw Error(e.name === "TypeError" || e.name === "TimeoutError" ? T("OroGet 未開。喺桌面資料夾撳兩下 OroGet.exe。") : e.message);
  }
  let r, l, data;
  const go = async () => {
    l = await lock(path);
    r = await fetch(APP + "/api/" + path, { method: "POST", credentials: "omit", headers: { "X-OroGet-Key": l.pub }, body: await l.seal(body || {}), signal: AbortSignal.timeout(ms) });
    data = await r.arrayBuffer();
  };
  try {
    await go();
    if (r.status === 401) { await pair(); await go(); }
  } catch (e) {
    token = null;
    if (stranger) throw e;
    throw Error(e.name === "TimeoutError" ? T("OroGet 太耐冇回應。") : T("OroGet 未開。喺桌面資料夾撳兩下 OroGet.exe。"));
  }
  let j;
  try { j = await l.open(r.status, data); } catch { throw notOurs(); }
  if (!r.ok) throw Error(j.error || T("出錯"));
  return j;
}
// other: the request comes from another site. "link" leaves out the cookies a browser keeps from links there, "part" also those it keeps from pictures and videos there.
async function cookiesFor(storeId, url, other = "") {
  if (storeId == null) return [];
  const m = new Map();
  for (const c of (await chrome.cookies.getAll({ url, storeId }).catch(() => [])).filter((c) => !other || c.sameSite === "no_restriction" || (other === "link" && c.sameSite !== "strict")))
    m.set(c.domain + c.path + c.name, { name: c.name, value: c.value, domain: c.domain, path: c.path, secure: c.secure, hostOnly: c.hostOnly });
  return [...m.values()];
}
const settings = async () => ({ ...DEFAULTS, ...(await chrome.storage.local.get(DEFAULTS)) });

// ---- found media, kept per tab in session memory only ----
const tabs = new Map();
const ready = chrome.storage.session.get(null).then((all) => {
  for (const [k, v] of Object.entries(all)) if (k.startsWith("t")) tabs.set(+k.slice(1), v);
});
const store = (id) => chrome.storage.session.set({ ["t" + id]: tabs.get(id) || [] }).catch(() => {});
function badge(id) {
  const n = (tabs.get(id) || []).length;
  chrome.action.setBadgeBackgroundColor({ color: "#1d5fd6" });
  chrome.action.setBadgeText({ tabId: id, text: n ? String(n) : "" }).catch(() => {});
}
async function clearTab(id) {
  await ready;
  tabs.delete(id);
  chrome.storage.session.remove(["t" + id, "s" + id]);
  badge(id);
}
chrome.tabs.onRemoved.addListener(clearTab);

const reqs = new Map(); // request id -> headers the page itself sent
const posts = new Map(); // urls fetched by POST: these cannot be replayed
chrome.webRequest.onBeforeRequest.addListener((d) => {
  if (d.method !== "GET") {
    posts.set(d.url, Date.now());
    if (posts.size > 200) posts.delete(posts.keys().next().value);
  }
}, { urls: ["http://*/*", "https://*/*"], types: ["main_frame", "sub_frame"] });

// Only a page that really opened ends the old list. A link that turns into a file download leaves the page where it is.
const early = new Map(); // tab -> address of a page Chrome loads ahead, unseen
chrome.webNavigation.onCommitted.addListener((d) => {
  if (d.documentLifecycle === "prerender") { if (d.parentFrameId === -1) early.set(d.tabId, d.url); return; }
  if (d.frameId === 0) { early.delete(d.tabId); clearTab(d.tabId); }
});
chrome.tabs.onUpdated.addListener(async (id, c) => {
  if (!c.url || early.get(id) !== c.url) return;
  early.delete(id);
  await ready;
  tabs.set(id, (tabs.get(id) || []).filter((x) => x.early)); // the page loaded ahead is now the page on show
  store(id);
  badge(id);
});

const watch = { urls: ["http://*/*", "https://*/*"], types: ["media", "xmlhttprequest", "object", "other"] };
chrome.webRequest.onSendHeaders.addListener((d) => {
  if (d.tabId < 0 || d.method !== "GET") return;
  const h = {};
  for (const x of d.requestHeaders || []) {
    const n = x.name.toLowerCase();
    if (n === "referer" || n === "origin") h[n] = x.value;
  }
  reqs.set(d.requestId, h);
  if (reqs.size > 1000) reqs.delete(reqs.keys().next().value);
}, watch, ["requestHeaders", "extraHeaders"]);
chrome.webRequest.onErrorOccurred.addListener((d) => reqs.delete(d.requestId), watch);

function classify(url, ct, size) {
  const u = new URL(url), p = u.pathname;
  ct = (ct || "").split(";")[0].trim().toLowerCase();
  if (/mpegurl/.test(ct) || (/\.m3u8$/i.test(p) && !/^(video|image)\//.test(ct) && ct !== "text/html")) return "hls";
  if (ct === "application/dash+xml" || (/\.mpd$/i.test(p) && ct !== "text/html")) return "dash";
  if (SEGMENT.test(p) || ct === "video/mp2t" || ct === "video/iso.segment" || /(^|\.)googlevideo\.com$/.test(u.hostname)) return null;
  const media = /^(video|audio)\//.test(ct) || (MEDIA_EXT.test(p) && /^(|application\/octet-stream|binary\/octet-stream|application\/mp4)$/.test(ct));
  if (!media || (size >= 0 && size < 100 * 1024)) return null;
  return ct.startsWith("audio/") || /\.(mp3|m4a|aac|flac|ogg|opus|wav)$/i.test(p) ? "audio" : "video";
}

chrome.webRequest.onHeadersReceived.addListener((d) => {
  const sent = reqs.get(d.requestId) || {};
  reqs.delete(d.requestId);
  if (d.tabId < 0 || d.method !== "GET" || (d.statusCode !== 200 && d.statusCode !== 206)) return;
  let ct = "", len = -1, total = -1;
  for (const h of d.responseHeaders || []) {
    const n = h.name.toLowerCase();
    if (n === "content-type") ct = h.value;
    else if (n === "content-length") len = +h.value;
    else if (n === "content-range") total = +(/\/(\d+)$/.exec(h.value) || [])[1] || -1;
  }
  const size = total >= 0 ? total : d.statusCode === 200 ? len : -1;
  const kind = classify(d.url, ct, size);
  if (kind) remember(d, sent, kind, size, ct);
}, watch, ["responseHeaders"]);

async function remember(d, sent, kind, size, ct) {
  await ready;
  const tab = await chrome.tabs.get(d.tabId).catch(() => null);
  if (!tab) return;
  const list = tabs.get(d.tabId) || [];
  const u = new URL(d.url), id = kind === "hls" || kind === "dash" ? d.url : u.origin + u.pathname;
  const old = list.find((x) => x.key === id);
  if (old) Object.assign(old, { url: d.url, size: Math.max(old.size, size) });
  else {
    list.unshift({ id: crypto.randomUUID(), key: id, url: d.url, kind, size, ct, title: tab.title || "", page: tab.url || "", referer: sent.referer || "", origin: sent.origin || "", early: d.documentLifecycle === "prerender", frame: d.parentFrameId === -1 ? 0 : d.frameId, from: d.initiator || "" });
    list.length = Math.min(list.length, MAX_ITEMS);
  }
  tabs.set(d.tabId, list);
  store(d.tabId);
  badge(d.tabId);
}

// ---- YouTube: the stream address the player on the page is using ----
// Only noted in session memory, and only used after a press on download (stream.js). YouTube often asks for the next video
// before the page's address changes, so the address says nothing about which video it is: stream.js checks the video's ID.
let noting = Promise.resolve(), outside = false; // outside: seen, but not from a tab
chrome.webRequest.onBeforeRequest.addListener((d) => {
  const u = new URL(d.url), raw = d.requestBody?.raw?.filter((x) => x.bytes) || [];
  if (d.method !== "POST" || !raw.length || !u.searchParams.has("sabr") || +u.searchParams.get("rn") >= 1000) return; // 1000 on: our own
  if (!/^https:\/\/(www|m|music)\.youtube\.com$/.test(d.initiator || "")) return;
  if (d.tabId < 0) { outside = true; return; }
  noting = noting.then(async () => {
    const k = "s" + d.tabId;
    const b = join(...raw.map((x) => x.bytes)), cpn = u.searchParams.get("cpn") || "";
    if (b.length > 100000) return;
    let body = "";
    for (let i = 0; i < b.length; i += 8192) body += String.fromCharCode(...b.subarray(i, i + 8192));
    const l = ((await chrome.storage.session.get(k))[k] || []).filter((x) => x.cpn !== cpn);
    await chrome.storage.session.set({ [k]: [{ cpn, url: d.url, body: btoa(body) }, ...l].slice(0, 5) }); // adverts and the video before have their own
  }).catch(() => {});
}, { urls: ["https://*.googlevideo.com/videoplayback*"] }, ["requestBody"]);
const streamsOf = async (tabId) => (await chrome.storage.session.get("s" + tabId))["s" + tabId] || [];

// what the player on the page offers: plain numbers and names only
async function playerOf(tabId, id) {
  const [r] = await chrome.scripting.executeScript({ target: { tabId }, world: "MAIN", func: () => {
    const p = document.querySelector("#movie_player")?.getPlayerResponse?.() || globalThis.ytInitialPlayerResponse, d = p?.videoDetails || {};
    return JSON.stringify({ id: d.videoId, title: d.title, live: !!d.isLive, secs: +d.lengthSeconds, f: (p?.streamingData?.adaptiveFormats || []).map((f) => ({ itag: f.itag, lmt: f.lastModified, xtags: f.xtags, mime: f.mimeType, w: f.width, h: f.height, fps: f.fps, name: f.qualityLabel, size: f.contentLength, ch: f.audioChannels, main: f.audioTrack ? f.audioTrack.audioIsDefault : true, drc: f.isDrc, drm: !!f.drmFamilies })) });
  } }).catch(() => []);
  const j = JSON.parse(r?.result || "null");
  if (!j || j.id !== id || j.live || !Array.isArray(j.f)) return null;
  const f = j.f.filter((x) => !x.drm && Number.isInteger(x.itag) && /^\d{1,20}$/.test(x.lmt || "0")).map((x) => ({ ...x, lmt: x.lmt || "0", xtags: String(x.xtags || ""), mime: String(x.mime), size: +x.size || 0 }));
  const sound = f.filter((x) => x.mime.startsWith("audio/") && x.main && !x.drc);
  const best = (l) => l.sort((a, b) => b.size - a.size)[0];
  const m4a = best(sound.filter((x) => /mp4a/.test(x.mime) && !(x.ch > 2))), audio = m4a || best(sound);
  if (!audio) return null;
  const rank = (x) => (/avc1/.test(x.mime) ? 2 : /vp0?9/.test(x.mime) ? 1 : 0), by = new Map();
  for (const x of f) {
    const h = +(/^(\d{3,4})p/.exec(x.name || "") || [])[1];
    if (!x.mime.startsWith("video/") || !h || /HDR|Premium/i.test(x.name)) continue;
    const o = by.get(h);
    if (!o || x.fps > o.fps || (x.fps === o.fps && rank(x) > rank(o))) by.set(h, x); // smoother first, then the format that plays everywhere
  }
  const vs = [...by].sort((a, b) => b[0] - a[0]).slice(0, 8).map(([h, x]) => ({ id: "yt:" + h, label: h + "p", group: "video", size: x.size + audio.size, height: h, pick: [{ track: "v", itag: x.itag, lmt: x.lmt, xtags: x.xtags }, { track: "a", itag: audio.itag, lmt: audio.lmt, xtags: audio.xtags }] }));
  if (!vs.length) return null;
  const only = [{ track: "a", itag: audio.itag, lmt: audio.lmt, xtags: audio.xtags }];
  vs.push({ id: "yt:audio", label: m4a ? "M4A" : "Opus", group: "audio", size: audio.size, height: 0, pick: only }, { id: "yt:mp3", label: "MP3", group: "audio", size: 0, height: 0, pick: only });
  return { title: String(j.title || ""), duration: j.secs || 0, variants: vs };
}
const videoOf = (it) => (it.kind === "yt" ? new URL(it.url).searchParams.get("v") : "");
// sniffed gives the qualities when the video has started to play in this tab, otherwise null (then yt-dlp is asked)
async function sniffed(it, tabId) {
  const id = videoOf(it);
  return id && (await streamsOf(tabId)).length ? playerOf(tabId, id) : null;
}
async function grab(tabId, it, v, task) {
  let stop = "error";
  try {
    const target = { tabId };
    await chrome.storage.session.set({ ["g" + task]: tabId });
    await chrome.scripting.executeScript({ target, files: ["stream.js"] });
    for (const s of await streamsOf(tabId)) {
      const [r] = await chrome.scripting.executeScript({ target, func: (o) => __orogetGrab(o), args: [{ url: s.url, body: s.body, video: videoOf(it), pick: v.pick, height: v.height, task }] });
      stop = r?.result ?? "page";
      if (stop !== "other video") break; // that one belonged to an advert: try the one before it
    }
  } catch { stop = "page"; } // the page was closed or left
  if (stop && stop !== "app") await api("piece", { task, end: true, stop }).catch(() => {});
  else if (!stop) await api("piece", { task, end: true }).catch(() => {});
  chrome.storage.session.remove("g" + task);
}

// ---- list with qualities ----
// who is logged in, so that an answer for one account is never shown for another. Memory only.
async function whoOf(url, tab) {
  if (sitePage(url)?.site !== "Bilibili") return seatOf(tab);
  const storeId = await storeOf(tab), c = storeId && (await settings()).biliLogin ? await chrome.cookies.get({ url: "https://www.bilibili.com/", name: "DedeUserID", storeId }).catch(() => null) : null;
  return (tab?.incognito ? "p " : "") + (c?.value || "");
}
const looked = new Map(); // manifest url -> {variants} | {error}
async function request(it, tabId) {
  const tab = await chrome.tabs.get(tabId).catch(() => null), store = await storeOf(tab);
  return { private: !!tab?.incognito, seat: it.kind === "yt" ? await whoOf(it.url, tab) : "", url: it.url, page: it.page, referer: it.referer, origin: it.origin, ua: navigator.userAgent, cookies: await cookiesOf(it.url, store, it.from || it.page, "part") };
}
async function listFor(tabId, frame) {
  const list = await itemsOf(tabId, frame);
  const yt = list[0]?.kind === "yt" ? sitePage(list[0].url) : null;
  const tab = await chrome.tabs.get(tabId).catch(() => null), own = tab?.incognito ? "private " : "";
  const lookKey = own + (yt && (await settings())[yt.login] ? "login " + (await whoOf(list[0].url, tab)) + " " : "");
  const keyOf = (x) => lookKey + x.url;
  let appError = "";
  try { await follow(await api("list", {}, 3000)); } catch (e) { appError = e.message; }
  if (!appError)
    await Promise.all(list.filter((x) => x.kind !== "video" && x.kind !== "audio" && !looked.has(keyOf(x))).map(async (x) => {
      const own = yt && (await sniffed(x, tabId));
      if (own) { looked.set(keyOf(x), { ...own, cover: `https://i.ytimg.com/vi/${videoOf(x)}/mqdefault.jpg` }); setTimeout(() => looked.delete(keyOf(x)), 1000); return; } // always read fresh, it costs nothing
      try { const j = await api("inspect", await request(x, tabId), yt ? 65000 : 16000); looked.set(keyOf(x), { variants: j.variants, cover: j.cover, duration: j.duration, title: j.title }); }
      catch (e) { looked.set(keyOf(x), { error: e.message }); setTimeout(() => looked.delete(keyOf(x)), 15000); }
    }));
  if (looked.size > 300) looked.clear();
  const children = new Set();
  for (const x of list) for (const v of looked.get(keyOf(x))?.variants || []) if (v.url && v.url !== x.url) children.add(v.url);
  return {
    appError, stranger: !!appError && stranger, yt: yt && { site: yt.site, login: yt.login },
    items: list.filter((x) => !children.has(x.url)).map((x) => {
      const l = looked.get(keyOf(x)) || {};
      return { id: x.id, kind: x.kind, size: x.kind === "hls" || x.kind === "dash" ? -1 : x.size, title: l.title || (frame ? "" : x.title), cover: tab?.incognito ? "" : l.cover || "", duration: l.duration || 0, file: yt ? yt.site : decodeURIComponentSafe(new URL(x.url).pathname.split("/").pop()), host: new URL(x.url).hostname,
        error: l.error || "", variants: (l.variants || []).map((v) => ({ id: v.id, label: v.label, group: v.group, size: v.size })) };
    }),
  };
}
function decodeURIComponentSafe(s) { try { return decodeURIComponent(s); } catch { return s; } }

async function downloadItem(tabId, id, variant, frame) {
  const it = (await itemsOf(tabId, frame)).find((x) => x.id === id);
  if (!it) throw Error(T("呢個項目已經過期，重新載入網頁再試。"));
  const stream = it.kind !== "video" && it.kind !== "audio";
  const ext = stream ? "" : (MEDIA_EXT.exec(new URL(it.url).pathname) || [""])[0];
  const page = await sniffed(it, tabId), own = page?.variants.find((v) => v.id === variant), more = own ? { grab: true, size: own.size || -1 } : {};
  const title = ((own && page.title) || it.title).replace(/^\(\d+\)\s*/, "").trim();
  if (videoOf(it)) note({ why: "way: " + (own ? "page link" : "yt-dlp, " + ((await streamsOf(tabId)).length ? "page not readable" : outside ? "stream not from a tab" : "no stream seen")) }).catch(() => {});
  const o = await api("add", { ...(await request(it, tabId)), ...more, kind: stream ? it.kind : "", media: stream ? "" : it.kind, variant: variant || "", name: title ? title + ext + (stream ? ".mp4" : "") : "" });
  if (own && (await chrome.storage.session.get("g" + o.id))["g" + o.id] === undefined) grab(tabId, it, own, o.id); // pressed twice = the same task
  return o;
}

chrome.runtime.onMessage.addListener((m, sender, done) => {
  // content scripts may only act on their own tab; the popup names the tab
  const own = (sender.url || "").startsWith(chrome.runtime.getURL(""));
  const tabId = own ? m.tabId : sender.tab?.id, frame = own ? undefined : sender.frameId;
  const run = {
    count: async () => { const l = await itemsOf(tabId, frame); return { n: l.length, site: l[0]?.kind === "yt", on: (await settings()).button, lang: LANG }; },
    note: () => note({ why: String(m.why), hidden: !!m.hidden, w: +m.w, h: +m.h }),
    list: () => listFor(tabId, frame),
    site: async () => { const y = own && sitePage((await chrome.tabs.get(tabId)).url); return y ? { site: y.site, login: y.login } : null; },
    accounts: async () => (own ? (await accountsOf(tabId))?.map(({ url, ...a }) => a) ?? null : null),
    account: () => (own ? useAccount(tabId, String(m.key)) : null),
    addAccount: () => (own ? addAccount(tabId) : null),
    piece: async () => {
      if (own || !tabId || (await chrome.storage.session.get("g" + m.task))["g" + m.task] !== tabId) return { stop: true }; // only the page this task was started on
      return api("piece", { task: m.task, track: m.track, data: m.data });
    },
    download: () => downloadItem(tabId, m.id, m.variant, frame),
    tasks: async () => {
      if (!own) return null;
      const j = await api("list", {}, 3000), old = Date.now() - 15 * 60000;
      return j.tasks.filter((t) => t.status !== "done" || t.added > old).slice(0, 4)
        .map((t) => ({ id: t.id, name: t.name, status: t.status, err: t.err, speed: t.speed, part: t.status === "done" ? 1 : t.segTotal > 0 ? t.segDone / t.segTotal : t.size > 0 ? Math.min(1, t.done / t.size) : 0 }));
    },
    act: () => (own && /^(pause|resume)$/.test(m.act) ? api("act", { id: m.id, do: m.act }) : null),
    window: () => (own ? api("window") : null),
    repair: async () => { if (!own) return null; await chrome.storage.local.remove("appKey"); await pair(); return true; },
  }[m.do];
  if (!run) return;
  Promise.resolve(run()).then((v) => done({ ok: v }), (e) => done({ error: e.message }));
  return true;
});

// ---- take over normal browser downloads ----
chrome.downloads.onDeterminingFilename.addListener((item, suggest) => {
  const url = item.finalUrl || item.url;
  if (item.byExtensionId || item.incognito || !/^https?:/.test(url) || item.url.startsWith(APP) || posts.has(url) || posts.has(item.url)) return;
  (async () => {
    const s = await settings();
    const size = item.fileSize > 0 ? item.fileSize : item.totalBytes;
    if (!s.capture || (size > 0 && size < s.minMB * 1048576)) return;
    // the app checks it can get the same file first, and refuses programs; then the browser simply carries on
    await api("add", { url, name: item.filename.split(/[\\/]/).pop(), referer: item.referrer || "", ua: navigator.userAgent, cookies: await cookiesOf(url, "0", item.referrer, "link"), capture: true, size: size > 0 ? size : 0, mime: item.mime || "" }, 20000);
    await chrome.downloads.cancel(item.id);
    await chrome.downloads.erase({ id: item.id });
    api("window").catch(() => {});
  })().catch(() => {}).finally(() => { try { suggest(); } catch {} });
  return true;
});

// ---- right-click menu ----
const menus = () => chrome.contextMenus.removeAll(() => chrome.contextMenus.create({ id: "get", title: T("用 OroGet 下載"), contexts: ["link", "video", "audio", "image"] }));
chrome.runtime.onInstalled.addListener(async () => {
  await langReady;
  menus();
  // pages that were already open get the button without a reload
  for (const t of await chrome.tabs.query({ url: ["http://*/*", "https://*/*"] }))
    chrome.scripting.executeScript({ target: { tabId: t.id, allFrames: true }, files: ["i18n.js", "content.js"] }).catch(() => {});
});
api("list", {}, 3000).then(follow).catch(() => {}); // learn language and version as soon as the browser starts
// like the browser itself: the full page address only goes to the same site, others see the site name
function refererFor(page, url) {
  try {
    const p = new URL(page), u = new URL(url);
    if (!/^https?:$/.test(p.protocol) || (p.protocol === "https:" && u.protocol === "http:")) return "";
    return p.origin === u.origin ? p.origin + p.pathname + p.search : p.origin + "/";
  } catch { return ""; }
}
chrome.contextMenus.onClicked.addListener(async (i, tab) => {
  const url = i.linkUrl || i.srcUrl;
  try {
    if (!/^https?:/.test(url || "")) throw Error(T("呢個連結唔可以直接下載，試下撳擴展圖示揀。"));
    await api("add", { url, private: !!tab?.incognito, seat: sitePage(url) ? await whoOf(url, tab) : "", referer: refererFor(i.frameUrl || i.pageUrl, url), ua: navigator.userAgent, cookies: await cookiesOf(url, await storeOf(tab), i.frameUrl || i.pageUrl, i.linkUrl ? "link" : "part") });
    api("window").catch(() => {});
  } catch (e) {
    chrome.action.setBadgeText({ tabId: tab?.id, text: "!" });
    chrome.action.setTitle({ tabId: tab?.id, title: "OroGet：" + e.message });
  }
});
