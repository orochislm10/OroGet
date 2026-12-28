"use strict";
(() => {
  // A small download button over videos. It lives in a closed shadow root, and only real clicks count.
  // On YouTube and Bilibili it is there at once; elsewhere as soon as the page has loaded something that can be downloaded.
  globalThis.__orogetStop?.(); // an older copy from before an update
  const SITE = window === top && /(^|\.)(youtube|bilibili)\.com$/.test(location.hostname);
  let host, btn, label, close, menu, video, timer, page = "", stay = false, asked = 0, shut = "";
  // A page can hide the button or push it under the mouse. So a download only starts when the list has really been in sight, in one place, for a moment.
  let seen = 0, still = 0, place = "";
  const sight = new IntersectionObserver((l) => { seen = l.at(-1).isVisible ? seen || Date.now() : 0; }, { trackVisibility: true, delay: 100 });
  const steady = setInterval(() => {
    if (!menu || menu.hidden) { place = ""; return; }
    const b = menu.getBoundingClientRect(), now = [b.x, b.y, b.width, b.height].map(Math.round).join();
    if (now !== place) { place = now; still = Date.now(); }
  }, 100);
  const since = (t) => !!t && !!place && Date.now() - t > 400;
  const stop = () => { clearInterval(timer); clearInterval(steady); sight.disconnect(); host?.remove(); };
  globalThis.__orogetStop = stop;
  const send = async (m) => {
    try { return await chrome.runtime.sendMessage(m); }
    catch { if (!chrome.runtime?.id) stop(); return { error: T("出錯") }; }
  };
  const el = (t, c, x) => { const e = document.createElement(t); if (c) e.className = c; if (x != null) e.textContent = x; return e; };
  const short = (l) => (!l ? T("下載") : /^\d+p/.exec(l)?.[0] || l);
  const mb = (n) => (n < 1073741824 ? (n / 1048576).toFixed(n < 104857600 ? 1 : 0) + " MB" : (n / 1073741824).toFixed(2) + " GB");
  const CSS = `*{box-sizing:border-box;font:13px/1.5 "Segoe UI","Microsoft JhengHei UI","Microsoft YaHei UI",sans-serif}button{border:0;border-radius:8px;background:#1d5fd6;color:#fff;font-weight:600;padding:5px 11px;cursor:pointer}button:focus-visible{outline:2px solid #fff;outline-offset:1px}.b{display:flex;margin-left:auto;width:max-content;border-radius:18px;background:linear-gradient(#2a6fe6,#1a50c4);box-shadow:0 0 0 1px #ffffff33,0 4px 16px #0007}.t,.x{background:none}.t{display:flex;align-items:center;gap:7px;padding:8px 12px 8px 14px;border-radius:18px 0 0 18px}.x{border-radius:0 18px 18px 0;padding:8px 13px 8px 11px;border-left:1px solid #ffffff40;font-weight:400}.t:hover,.x:hover{background:#0b2f7a80}.t svg{width:16px;height:16px;fill:none;stroke:#fff;stroke-width:2.2;stroke-linecap:round;stroke-linejoin:round}
.m{margin-top:8px;width:320px;max-height:320px;overflow:auto;background:#0f141df5;color:#e8edf6;border:1px solid #ffffff24;border-radius:16px;padding:6px 14px 10px;box-shadow:0 10px 32px #0009;scrollbar-width:thin}.r{padding:10px 0;overflow-wrap:anywhere}.r+.r{border-top:1px solid #2b384e}.r b{display:block;font-weight:600;margin-bottom:2px}.g{color:#9ba8bd;font-size:12px;font-weight:600;margin-top:8px}.q{display:grid;grid-template-columns:repeat(3,1fr);gap:6px;margin-top:6px}.q button{background:#212b3c;display:grid;line-height:1.35;min-height:42px;align-content:center;border-radius:9px;padding:5px;overflow-wrap:anywhere}.q button:hover:not(:disabled){background:linear-gradient(#2a6fe6,#1a50c4)}.q small{font-size:11px;font-weight:400;color:#9ba8bd}.q button:hover:not(:disabled) small{color:#fff}.q button.k{background:#18305a;color:#7db1ff}.e{color:#ff8a7d}.er{margin-top:6px}[hidden]{display:none!important}`;
  function build() {
    host?.remove();
    document.querySelectorAll("[data-oroget]").forEach((x) => x.remove()); // of versions before 2.2.3
    host = document.createElement("div");
    host.style.cssText = "all:initial;position:fixed;z-index:2147483647;display:none;width:320px;pointer-events:none";
    const root = host.attachShadow({ mode: "closed" }), sheet = new CSSStyleSheet();
    sheet.replaceSync(CSS + ".t,.x,.m{pointer-events:auto}");
    root.adoptedStyleSheets = [sheet]; // works on sites that forbid inline styles
    btn = el("button", "t"); label = el("span"); close = el("button", "x", "✕");
    const N = "http://www.w3.org/2000/svg", g = document.createElementNS(N, "svg"), pa = document.createElementNS(N, "path");
    g.setAttribute("viewBox", "0 0 24 24"); pa.setAttribute("d", "M12 4v11m-4.5-4.5L12 15l4.5-4.5M5 20h14"); g.append(pa);
    btn.append(g, label); menu = el("div", "m"); menu.hidden = true;
    const bar = el("div", "b"); bar.append(btn, close);
    root.append(bar, menu);
    close.onclick = (e) => { if (e.isTrusted) { e.stopPropagation(); shut = location.href; hide(); } };
    btn.onclick = async (e) => {
      if (!e.isTrusted) return;
      e.stopPropagation();
      if (!menu.hidden) { menu.hidden = true; return; }
      menu.hidden = false; menu.replaceChildren(el("div", "r", T("睇緊…")));
      const r = await send({ do: "list" });
      const err = r?.error || r?.ok?.appError;
      if (err || !r?.ok) { menu.replaceChildren(el("div", "r e", err || T("出錯"))); return; }
      if (!r.ok.items.length) { menu.replaceChildren(el("div", "r", T("未搵到影片或者音樂。撳播放先，再開返呢度。"))); return; }
      menu.replaceChildren(...r.ok.items.sort((x, y) => !!x.error - !!y.error).slice(0, 12).map((it) => {
        const d = el("div", "r"), all = it.variants.length ? it.variants.slice(0, 12) : [{ id: "", label: "", group: "video" }];
        d.append(el("b", 0, it.kind === "yt" ? it.title : it.file || it.title || it.host));
        if (it.error) { d.append(el("div", "e", it.error)); return d; }
        for (const g of ["video", "audio"]) {
          const l = all.filter((v) => (v.group === "audio") === (g === "audio"));
          if (!l.length) continue;
          if (it.kind === "yt") d.append(el("div", "g", T(g === "video" ? "影片" : "音訊")));
          const q = el("div", "q");
          for (const v of l) {
            const b = el("button", 0, short(v.label));
            if (v.size > 0) b.append(el("small", 0, T("約 ") + mb(v.size)));
            b.onclick = async (ev) => { if (!ev.isTrusted) return; ev.stopPropagation(); d.querySelector(".er")?.remove();
              const bad = (t) => { const x = el("div", "e er", t); x.setAttribute("role", "alert"); d.append(x); };
              if (!since(still)) return; // moved just now
              if (!since(seen)) return bad(T("網頁遮住咗呢個掣。撳瀏覽器右上角嘅 OroGet 圖示下載。"));
              b.disabled = true;
              const o = await send({ do: "download", id: it.id, variant: v.id });
              if (o.error) { b.disabled = false; bad(o.error); } // the button stays, to try again
              else { b.textContent = T("已加入"); b.className = "k"; }
            };
            q.append(b);
          }
          d.append(q);
        }
        return d;
      }));
    };
    document.documentElement.append(host);
    sight.disconnect(); seen = 0; sight.observe(menu);
  }
  // tells the app's log why the button is or is not there: a word only, never an address
  let told = "", tells = 0;
  const say = (why) => {
    if (!SITE || why === told || tells > 12) return;
    told = why; tells++;
    send({ do: "note", why, hidden: document.hidden, w: innerWidth, h: innerHeight });
  };
  const hide = () => { if (host) { host.style.display = "none"; menu.hidden = true; } };
  function show(v, b) {
    if (!host?.isConnected) build();
    if (video !== v) { video = v; menu.hidden = true; }
    label.textContent = T("下載影片"); close.title = T("收埋"); close.setAttribute("aria-label", T("收埋"));
    host.style.left = Math.max(6, Math.min(b.right, innerWidth) - 332) + "px";
    host.style.top = Math.max(SITE ? 64 : 6, b.top + 12) + "px";
    host.style.display = "block";
  }
  const big = (b) => b.width >= 200 && b.height >= 110 && b.bottom > 120 && b.top < innerHeight - 60 && b.right > 0 && b.left < innerWidth;
  // Looks at sizes, not at the mouse, because layers often cover the video.
  function find() {
    let best, area = 0;
    const take = (e) => { const b = e.getBoundingClientRect(); if (big(b) && b.width * b.height > area) { best = [e, b]; area = b.width * b.height; } };
    document.querySelectorAll("video").forEach(take);
    // YouTube keeps the video outside the page until it plays, and an advert blocker can stop that: use the player's box
    if (!best && SITE) document.querySelectorAll("#movie_player, #shorts-player, #bilibili-player, .bpx-player-container").forEach(take);
    return best;
  }
  async function tick() {
    if (!chrome.runtime?.id) return stop(); // this copy belongs to an older version
    if (page !== location.href) { page = location.href; stay = false; asked = 0; tells = 0; hide(); }
    if (shut === page) return say("closed");
    const best = document.fullscreenElement ? null : find();
    if (!best) { hide(); return say(document.fullscreenElement ? "fullscreen" : "no video"); }
    if (!stay) {
      if (Date.now() - asked < 2000) return;
      asked = Date.now();
      const p = page, c = await send({ do: "count" });
      if (p !== location.href) return;
      if (c?.ok?.lang) LANG = c.ok.lang;
      if (!c?.ok || !c.ok.on || !c.ok.n) return say(!c?.ok ? "no answer" : !c.ok.on ? "switched off" : "not a video page");
      stay = true;
    }
    show(...best);
    say("shown");
  }
  timer = setInterval(tick, 700);
  tick();
  chrome.runtime.onMessage.addListener((m) => { if (m?.do === "button") { page = ""; if (!m.on) hide(); } });
})();
