"use strict";
const $ = (i) => document.getElementById(i);
(async () => {
  await langReady;
  document.documentElement.lang = LANG === "yue" ? "zh-HK" : LANG;
  for (const e of document.querySelectorAll("[data-t]")) e.textContent = T(e.textContent);
  const q = new URLSearchParams(location.search).get("tab"); // only used by the automatic test
  const tabId = q ? +q : (await chrome.tabs.query({ active: true, currentWindow: true }))[0]?.id;
  const send = (m) => chrome.runtime.sendMessage({ ...m, tabId });
  const s = await chrome.storage.local.get({ capture: true, button: true, ytLogin: false, biliLogin: false });
  for (const k of ["capture", "button"]) { $(k).checked = s[k]; $(k).onchange = () => chrome.storage.local.set({ [k]: $(k).checked }); }
  $("w").onclick = async () => { const r = await send({ do: "window" }); $("err").textContent = r.error || ""; };
  // say why something does not work, with one press to put it right
  const ask = (text, press, go) => { const f = $("fix"), b = f.querySelector("button"); f.hidden = false; f.querySelector("p").textContent = T(text); b.textContent = T(press); b.onclick = go; };
  const fix = async () => {
    const all = { origins: ["<all_urls>"] };
    $("fix").hidden = true;
    if (!(await chrome.permissions.contains(all))) {
      ask("Chrome 限制咗 OroGet 喺網頁度運作，所以影片上面冇下載掣。", "允許", async () => {
        if (await chrome.permissions.request(all).catch(() => false)) chrome.runtime.reload();
        else ask("喺擴展嘅詳細資料度，將「網站存取權」改做「所有網站」。", "打開詳細資料", () => chrome.tabs.create({ url: "chrome://extensions/?id=" + chrome.runtime.id }));
      });
    } else if (!$("button").checked)
      ask("影片上面嘅下載掣熄咗。", "開返", async () => { await chrome.storage.local.set({ button: true }); $("button").checked = true; fix(); });
  };
  fix();
  $("button").addEventListener("change", () => setTimeout(fix, 100));
  let turn = 0;
  const load = async () => {
    const my = ++turn, r = await send({ do: "list" });
    if (my !== turn) return; // another account was chosen meanwhile
    if (r.error) { $("err").textContent = r.error; return; }
    $("err").textContent = r.ok.appError;
    if (r.ok.stranger)
      ask("如果你啱啱重裝過 OroGet 或者刪過佢嘅設定，先至撳「重新配對」。唔係嘅話，可能有另一個程式扮佢。", "重新配對", async () => {
        const o = await send({ do: "repair" });
        if (o.error) $("err").textContent = o.error; else { await fix(); load(); }
      });
    $("st").textContent = T(r.ok.appError ? "未連接" : "已連接");
    $("st").className = r.ok.appError ? "off" : "on";
    if (r.ok.items.length) drawItems($("l"), r.ok.items, send);
    else $("l").replaceChildren(el("div", "em", T("未搵到影片或者音樂。撳播放先，再開返呢度。")));
  };
  // the list can take seconds on a video site, the running downloads show at once
  let was = "";
  const tasks = async () => {
    const r = await send({ do: "tasks" }).catch(() => null), l = r?.ok || [], now = JSON.stringify(l);
    if (now !== was) { was = now; $("run").hidden = !l.length; drawTasks($("tk"), l, async (m) => { await send(m); tasks(); }); }
  };
  tasks();
  setInterval(tasks, 1000);
  // login for YouTube or Bilibili, and which YouTube account
  const wait = (box, text) => { const d = el("div", "em"); d.append(el("i", "spin"), el("span", 0, T(text))); box.replaceChildren(d); };
  const accounts = async (site) => {
    const on = $("login").checked && site.site === "YouTube";
    $("ac").hidden = !on;
    if (!on) return;
    if (!$("ac").children.length) wait($("ac"), "睇緊有邊啲帳號…");
    const r = await send({ do: "accounts" });
    drawAccounts($("ac"), r.ok, async (a) => {
      turn++; // the list on show belongs to the old account
      wait($("ac"), "轉緊帳號…"); wait($("l"), "再睇一次…");
      const o = await send({ do: "account", key: a.key });
      await accounts(site);
      $("ac").querySelector("[aria-checked=true]")?.focus();
      if (o.error) { const e = el("div", "er", o.error); e.setAttribute("role", "alert"); $("ac").append(e); }
      load();
    }, () => send({ do: "addAccount" }));
  };
  const site = (await send({ do: "site" }).catch(() => null))?.ok;
  if (site) {
    $("ln").textContent = T("用我嘅登入：") + site.site;
    $("login").checked = (await chrome.storage.local.get(site.login))[site.login] === true;
    $("login").onchange = async () => {
      await chrome.storage.local.set({ [site.login]: $("login").checked });
      turn++; wait($("l"), "再睇一次…");
      await accounts(site); load();
    };
    $("yb").hidden = false;
    await accounts(site); // first, so that the qualities belong to the account in use
  }
  load();
})();
