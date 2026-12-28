"use strict";
// YouTube accounts. yt-dlp always works as the account the browser is using on YouTube, so choosing one here
// switches YouTube itself, the same way as YouTube's own account menu. Names and addresses stay in the popup:
// they are never stored and never sent to the app.
const YT = "https://www.youtube.com";
const YT_LOGIN = "https://accounts.google.com/AddSession?service=youtube&continue=" + encodeURIComponent(YT + "/signin?action_handle_signin=true&app=desktop&next=%2F");

// seat = which account was in use last, so that an answer for one is not shown for another
const seatName = (tab) => (tab?.incognito ? "seatPrivate" : "seat");
const seatOf = async (tab) => (tab?.incognito ? "p " : "") + ((await chrome.storage.session.get(seatName(tab)))[seatName(tab)] || "");

const plain = (x) => String(x?.simpleText ?? (Array.isArray(x?.runs) ? x.runs.map((r) => r?.text ?? "").join("") : "")).slice(0, 120);
function photo(l) {
  try {
    const u = new URL(l.at(-1).url, YT);
    return u.protocol === "https:" && /\.(ggpht|googleusercontent)\.com$/.test(u.hostname) ? u.href : "";
  } catch { return ""; }
}
// readAccounts finds the accounts anywhere in YouTube's answer, because it moves things around now and then.
function readAccounts(text) {
  const out = [], at = text.indexOf("{");
  if (at < 0) return null;
  let root;
  try { root = JSON.parse(text.slice(at)); } catch { return null; }
  const walk = (n, mail, deep) => {
    if (!n || typeof n !== "object" || deep > 40 || out.length >= 30) return;
    mail = plain(n.header?.googleAccountHeaderRenderer?.email) || mail;
    const it = n.accountItem;
    if (!it) { for (const k of Object.keys(n)) walk(n[k], mail, deep + 1); return; }
    const l = it.serviceEndpoint?.selectActiveIdentityEndpoint?.supportedTokens, name = plain(it.accountName);
    if (!Array.isArray(l) || !name) return; // "add account" and other rows
    const page = String(l.find((x) => x?.pageIdToken)?.pageIdToken.pageId || "");
    let u;
    try { u = new URL(l.find((x) => x?.accountSigninToken)?.accountSigninToken.signinUrl, YT); } catch { return; }
    if (u.origin !== YT || u.pathname !== "/signin") return; // only YouTube's own switch
    const sub = [plain(it.channelHandle) || plain(it.accountByline), mail].filter(Boolean);
    out.push({ key: ((u.searchParams.get("authuser") || "0") + "|" + page).slice(0, 80), name, sub: [...new Set(sub)].join(" · "), photo: photo(it.accountPhoto?.thumbnails), on: it.isSelected === true, url: u.href });
  };
  walk(root, "", 0);
  return out;
}
// The question is asked by the YouTube tab itself, so a private window only ever sees its own accounts.
async function accountsOf(tabId) {
  const tab = await chrome.tabs.get(tabId);
  if (sitePage(tab.url)?.site !== "YouTube") return null;
  const [r] = await chrome.scripting.executeScript({ target: { tabId }, func: async () => {
    try {
      const r = await fetch("/getAccountSwitcherEndpoint", { credentials: "include", redirect: "manual", signal: AbortSignal.timeout(8000) });
      if (r.type === "opaqueredirect") return "{}"; // sent to the sign-in page: nobody is signed in
      return r.ok ? (await r.text()).slice(0, 2e6) : null;
    } catch { return null; }
  } });
  const l = typeof r?.result === "string" ? readAccounts(r.result) : null;
  if (tab.incognito) for (const a of l || []) a.photo = ""; // the popup's pictures go through the ordinary window's cache
  if (l) await chrome.storage.session.set({ [seatName(tab)]: l.find((a) => a.on)?.key || "" });
  return l;
}
async function useAccount(tabId, key) {
  const a = (await accountsOf(tabId))?.find((x) => x.key === key);
  if (!a) throw Error(T("搵唔到呢個帳號，重新打開再試。"));
  if (a.on) return true;
  const { windowId } = await chrome.tabs.get(tabId);
  const t = await chrome.tabs.create({ windowId, url: a.url, active: false }); // YouTube switches by opening a page
  chrome.tabs.update(t.id, { muted: true }).catch(() => {});
  let where = "";
  for (let i = 0, still = 0; i < 60 && still < 3; i++) {
    await new Promise((r) => setTimeout(r, 250));
    const n = await chrome.tabs.get(t.id).catch(() => null);
    if (!n) break;
    const u = new URL(n.url || "about:blank");
    where = u.hostname;
    still = n.status === "complete" && !(u.origin === YT && u.pathname === "/signin") && u.protocol === "https:" ? still + 1 : 0;
  }
  if (where === "accounts.google.com") {
    await chrome.tabs.update(t.id, { active: true, muted: false }).catch(() => {});
    throw Error(T("Google 要你再登入一次。喺啱啱開嗰頁登入，再返嚟揀。"));
  }
  await chrome.tabs.remove(t.id).catch(() => {});
  if (!(await accountsOf(tabId))?.some((x) => x.key === key && x.on)) throw Error(T("轉唔到帳號。喺 YouTube 右上角轉咗，再返嚟就得。"));
  return true;
}
async function addAccount(tabId) {
  const { windowId } = await chrome.tabs.get(tabId);
  await chrome.tabs.create({ windowId, url: YT_LOGIN });
  return true;
}
