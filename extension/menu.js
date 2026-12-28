"use strict";
// Draws the found media and the running downloads in the popup. Page text is only ever set as text, never as HTML.
const KIND = { hls: "影片", dash: "影片", yt: "影片", video: "影片", audio: "音訊" };
const size = (n) => (n < 0 ? "" : n < 1048576 ? (n / 1024).toFixed(0) + " KB" : n < 1073741824 ? (n / 1048576).toFixed(1) + " MB" : (n / 1073741824).toFixed(2) + " GB");
const el = (t, c, x) => { const e = document.createElement(t); if (c) e.className = c; if (x != null) e.textContent = x; return e; };
const clock = (s) => { s = Math.round(s); const p = (n) => String(n).padStart(2, "0"); return s >= 3600 ? `${Math.floor(s / 3600)}:${p(Math.floor(s / 60) % 60)}:${p(s % 60)}` : `${Math.floor(s / 60)}:${p(s % 60)}`; };
function icon(audio) {
  const N = "http://www.w3.org/2000/svg", s = document.createElementNS(N, "svg"), p = document.createElementNS(N, "path"), d = el("div", audio ? "ic a" : "ic");
  s.setAttribute("viewBox", "0 0 24 24");
  p.setAttribute("d", audio ? "M9 18V6l10-2v12M9 18a2.5 2.5 0 1 1-5 0 2.5 2.5 0 0 1 5 0Zm10-2a2.5 2.5 0 1 1-5 0 2.5 2.5 0 0 1 5 0Z" : "M4 6h11a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1Zm12 5 5-3v8l-5-3");
  s.append(p); d.append(s);
  return d;
}
function drawItems(box, items, send) {
  const list = [...items].sort((a, b) => !!a.error - !!b.error); // what can be downloaded comes first
  const press = (b, it, v, card) => async () => {
    b.disabled = true;
    const o = await send({ do: "download", id: it.id, variant: v.id });
    b.replaceChildren(T(o.error ? "再試" : "已加入")); b.disabled = !o.error; b.classList.toggle("ok", !o.error);
    card.querySelector(".er")?.remove();
    if (o.error) card.append(el("div", "er", o.error));
  };
  box.replaceChildren(...list.map((it) => {
    const vs = it.variants.slice(0, 12), hero = it.kind === "yt", d = el("div", hero ? "it card big" : "it card"), into = hero ? el("div", "in") : d;
    if (hero) {
      const ti = el("div", "ti", it.title);
      if (it.cover) {
        const h = el("div", "hero"), i = el("img");
        i.referrerPolicy = "no-referrer"; i.alt = ""; i.onerror = () => { into.prepend(ti); h.remove(); }; i.src = it.cover;
        h.append(i); if (it.duration) h.append(el("span", 0, clock(it.duration)));
        h.append(ti); d.append(h);
      } else into.append(ti);
      d.append(into);
    } else {
      const top = el("div", "top"), n = el("div", "nm"), f = el("div", 0, it.file || it.host);
      f.title = it.file + "（" + it.host + "）";
      n.append(f, el("small", 0, [T(KIND[it.kind]), size(it.size), it.host].filter(Boolean).join(" · ")));
      top.append(icon(it.kind === "audio"), n);
      if (!it.error && vs.length < 2) { const v = vs[0] || { id: "" }, b = el("button", "go", T("下載")); b.onclick = press(b, it, v, d); top.append(b); }
      d.append(top);
    }
    if (it.error) { into.append(el("div", "er", it.error)); return d; }
    if (!hero && vs.length < 2) return d;
    for (const g of hero ? ["video", "audio"] : [""]) {
      const l = vs.filter((v) => !g || v.group === g);
      if (!l.length) continue;
      if (g) into.append(el("div", "g", T(g === "video" ? "影片" : "音訊")));
      const r = el("div", "bt");
      for (const v of l) {
        const p = /^\d+p/.exec(v.label)?.[0], same = vs.filter((x) => p && x.label.startsWith(p + " ")).length > 1;
        const b = el("button", 0, !v.label ? T("下載") : p && !same ? p : v.label);
        b.title = v.label;
        if (v.size > 0) b.append(el("small", 0, T("約 ") + size(v.size)));
        b.onclick = press(b, it, v, into);
        r.append(b);
      }
      into.append(r);
    }
    return d;
  }));
}
function drawTasks(box, tasks, send) {
  const word = { paused: "已暫停", error: "失敗", merging: "合併緊…", queued: "等緊…", done: "已完成" };
  box.replaceChildren(...tasks.map((t) => {
    const d = el("div", t.status === "error" ? "t bad" : "t"), n = el("div", 0, t.name), bar = el("div", "br"), i = el("i");
    n.title = t.name;
    i.style.transform = `scaleX(${t.part})`; bar.append(i);
    d.append(n, el("small", 0, word[t.status] ? T(word[t.status]) + (t.err ? "：" + t.err : "") : Math.floor(t.part * 100) + "% · " + size(t.speed) + "/s"));
    if (t.status !== "done") {
      const go = t.status === "paused" || t.status === "error", b = el("button", 0, T(go ? "繼續" : "暫停"));
      b.onclick = () => send({ do: "act", id: t.id, act: go ? "resume" : "pause" });
      d.append(b, bar);
    }
    return d;
  }));
}
// The YouTube accounts of this browser; one of them is in use.
function drawAccounts(box, list, choose, add) {
  if (!list) { box.replaceChildren(el("p", 0, T("讀唔到帳號清單。會用你喺 YouTube 揀緊嗰個帳號。"))); return; }
  const more = el("button", "add", T(list.length ? "加另一個帳號" : "登入 YouTube"));
  more.onclick = add;
  if (!list.length) { box.replaceChildren(el("p", 0, T("呢個瀏覽器未登入 YouTube。")), more); return; }
  const group = el("div");
  group.setAttribute("role", "radiogroup"); group.setAttribute("aria-label", T("用邊個帳號"));
  const all = list.map((a) => {
    const b = el("button", "u"), n = el("div", "nm"), dot = el("i", 0, [...a.name][0]);
    b.setAttribute("role", "radio"); b.setAttribute("aria-checked", String(a.on)); b.tabIndex = a.on ? 0 : -1;
    dot.setAttribute("aria-hidden", "true");
    if (a.photo) { const i = el("img"); i.alt = ""; i.referrerPolicy = "no-referrer"; i.onerror = () => i.replaceWith(dot); i.src = a.photo; b.append(i); } else b.append(dot);
    n.append(el("div", 0, a.name)); if (a.sub) n.append(el("small", 0, a.sub));
    b.append(n); if (a.on) { const c = el("span", "ck", "✓"); c.setAttribute("aria-hidden", "true"); b.append(c); }
    b.onclick = () => { if (!a.on) choose(a); };
    return b;
  });
  if (!list.some((a) => a.on)) all[0].tabIndex = 0;
  group.onkeydown = (e) => { // arrows move, Space or Enter chooses
    const d = { ArrowDown: 1, ArrowUp: -1 }[e.key], i = all.indexOf(document.activeElement);
    if (!d || i < 0) return;
    e.preventDefault(); all[(i + d + all.length) % all.length].focus();
  };
  group.append(...all);
  box.replaceChildren(group, more);
}
