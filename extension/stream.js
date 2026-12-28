"use strict";
// Fetches a whole YouTube video through the stream address its own player on this page is using, piece by piece.
// Runs only after a press on download. No second player: each piece goes straight to OroGet and is forgotten here.
globalThis.__orogetGrab = async ({ url, body, video, pick, height, task }) => {
  // ---- protobuf and YouTube's packing (UMP), only what is needed ----
  const cat = (l) => { const o = new Uint8Array(l.reduce((a, x) => a + x.length, 0)); let i = 0; for (const x of l) { o.set(x, i); i += x.length; } return o; };
  const varint = (n) => { n = BigInt(n); const o = []; do { let b = Number(n & 127n); n >>= 7n; if (n) b |= 128; o.push(b); } while (n); return Uint8Array.from(o); };
  function read(u) {
    const f = []; let i = 0;
    const v = () => { let n = 0n, s = 0n; for (;;) { if (i >= u.length) throw Error("format"); const b = u[i++]; n |= BigInt(b & 127) << s; if (b < 128) return n; s += 7n; } };
    while (i < u.length) {
      const t = Number(v()), w = t & 7; let x;
      if (w === 0) x = v();
      else { const n = w === 2 ? Number(v()) : w === 5 ? 4 : w === 1 ? 8 : -1; if (n < 0 || i + n > u.length) throw Error("format"); x = u.slice(i, i += n); }
      f.push([t >>> 3, w, x]);
    }
    return f;
  }
  const write = (f) => cat(f.flatMap(([n, w, x]) => [varint(n * 8 + w), ...(w === 0 ? [varint(x)] : w === 2 ? [varint(x.length), x] : [x])]));
  const get = (f, n) => f.find((x) => x[0] === n)?.[2];
  const num = (f, n) => Number(get(f, n) ?? 0n);
  const set = (f, n, ...v) => [...f.filter((x) => x[0] !== n), ...v.map((x) => (x instanceof Uint8Array ? [n, 2, x] : [n, 0, BigInt(x)]))];
  const none = new Uint8Array(), text = (u) => new TextDecoder().decode(u || none), utf = (s) => new TextEncoder().encode(s);
  const make = (o) => write(Object.entries(o).reduce((f, [n, v]) => set(f, +n, v), []));
  const formatId = (p) => make({ 1: p.itag, 2: BigInt(p.lmt || 0), ...(p.xtags ? { 3: utf(p.xtags) } : {}) });
  const b64 = (u) => { if (u.toBase64) return u.toBase64(); let s = ""; for (let i = 0; i < u.length; i += 32768) s += String.fromCharCode(...u.subarray(i, i + 32768)); return btoa(s); };
  const sleep = (ms) => new Promise((f) => setTimeout(f, ms));

  // ---- handing pieces to the app ----
  async function send(m) {
    for (;;) {
      const r = await chrome.runtime.sendMessage({ do: "piece", task, ...m });
      if (r?.error) throw Error("app");
      if (r?.ok?.stop) throw Error("app"); // paused or removed there
      if (!r?.ok?.wait) { if (r?.ok?.ms > 0) await sleep(Math.min(r.ok.ms, 60000)); return; }
      await sleep(1000); // still waiting for its turn in the list
    }
  }
  async function hand(track, parts) {
    const u = cat(parts), MAX = 2 << 20;
    for (let i = 0; i < u.length; i += MAX) await send({ track, data: b64(u.subarray(i, i + MAX)) });
  }

  const base = read(Uint8Array.from(atob(body), (c) => c.charCodeAt(0)));
  const tracks = pick.map((p) => ({ ...p, id: formatId(p), key: `${p.itag}/${p.xtags || ""}`, first: 0, next: 0, last: 0, end: 0, init: false, known: false }));
  const trackOf = (id) => { const f = read(id), k = `${num(f, 1)}/${text(get(f, 3))}`; return tracks.find((t) => t.key === k); };
  let extra = read(get(base, 19) || none), link = new URL(url), turn = 1000, stop = "";

  // take reads one answer and gives the finished pieces in order, and how long YouTube wants us to wait
  function take(u) {
    let i = 0, wait = 0;
    const open = new Map(), done = [];
    const v = () => {
      const b = u[i], n = b < 128 ? 1 : b < 192 ? 2 : b < 224 ? 3 : b < 240 ? 4 : 5;
      if (i + n > u.length) throw Error("format");
      let x = 0; for (let k = n - 1; k > 0; k--) x = x * 256 + u[i + k];
      i += n;
      return n === 1 ? b : n === 5 ? x : (b & ((1 << (8 - n)) - 1)) + (1 << (8 - n)) * x;
    };
    while (i < u.length) {
      const type = v(), len = v();
      if (i + len > u.length) throw Error("format");
      const p = u.subarray(i, i += len);
      if (type === 20) { const f = read(p); if (get(f, 2) && text(get(f, 2)) !== video) throw Error("other video"); open.set(num(f, 1), { f, parts: [], n: 0 }); }
      else if (type === 21) { const h = open.get(p[0]); if (h) { h.parts.push(p.subarray(1)); h.n += p.length - 1; } }
      else if (type === 22) {
        const h = open.get(p[0]); open.delete(p[0]);
        const id = h && get(h.f, 13), t = id && trackOf(id);
        if (!t || (num(h.f, 14) && num(h.f, 14) !== h.n)) continue; // not asked for, or cut short: it is asked for again
        if (num(h.f, 8)) { if (!t.init) { t.init = true; done.push([t, h.parts]); } continue; }
        const r = get(h.f, 15) ? read(get(h.f, 15)) : [], scale = num(r, 3) || 1000, seq = num(h.f, 9);
        const from = get(h.f, 11) != null ? num(h.f, 11) : num(r, 1) * 1000 / scale, dur = num(h.f, 12) || num(r, 2) * 1000 / scale;
        if (!t.init) continue;
        if (!t.next) { if (from > 100) continue; t.first = t.next = seq; }
        if (seq !== t.next) continue;
        t.next++; t.end = from + dur; done.push([t, h.parts]);
      } else if (type === 42) { const f = read(p); if (get(f, 1) && text(get(f, 1)) !== video) throw Error("other video"); const t = get(f, 2) && trackOf(get(f, 2)); if (t) { t.id = get(f, 2); t.last = num(f, 4); t.known = true; } }
      else if (type === 35) { const f = read(p), c = get(f, 7); wait = num(f, 4); if (c) extra = set(extra, 3, c); }
      else if (type === 43) { const n = new URL(text(get(read(p), 1))); if (n.protocol !== "https:" || !n.hostname.endsWith(".googlevideo.com")) throw Error("format"); link = n; }
      else if (type === 44) stop = "refused";
      else if (type === 46) stop = "reload";
      else if (type === 57) { const f = read(p), kind = num(f, 1), val = get(f, 3); if (val && num(f, 4)) extra = [...extra.filter((x) => x[0] !== 5 || num(read(x[2]), 1) !== kind), [5, 2, make({ 1: kind, 2: val })]]; }
      else if (type === 58 && num(read(p), 1) === 3) stop = "proof";
    }
    return [done, wait];
  }

  const audioOnly = !pick.some((p) => p.track === "v"), full = (t) => t.last > 0 && t.next > t.last;
  let still = 0, fails = 0, handed = false;
  try {
    while (!tracks.every(full)) {
      const at = Math.round(Math.min(...tracks.map((t) => (full(t) ? Infinity : t.end)))), before = tracks.reduce((a, t) => a + t.next + t.init, 0);
      let state = set(read(get(base, 1) || none), 28, at);
      state = set(state, 40, audioOnly ? 1 : 0);
      if (height) state = set(set(state, 16, height), 21, height);
      let q = set(set(base, 1, write(state)), 4, at);
      q = set(q, 2, ...tracks.filter((t) => t.known).map((t) => t.id));
      q = set(q, 3, ...tracks.filter((t) => t.next).map((t) => { const e = Math.round(t.end); return make({ 1: t.id, 2: 0, 3: e, 4: t.first, 5: t.next - 1, 6: make({ 1: 0, 2: e, 3: 1000 }) }); }));
      q = set(q, 16, ...tracks.filter((t) => t.track === "a").map((t) => t.id));
      q = set(q, 17, ...tracks.filter((t) => t.track === "v").map((t) => t.id));
      q = set(q, 19, write(extra));
      link.searchParams.set("rn", turn++); // from 1000 on, so the extension does not take these for the player's own
      let answer;
      try {
        const r = await fetch(link, { method: "POST", body: write(q.sort((a, b) => a[0] - b[0])), credentials: "include", signal: AbortSignal.timeout(30000) });
        if (r.status === 403 || r.status === 429) { stop = "http " + r.status; break; } // a clear no: do not press on
        if (!r.ok) throw Error("http " + r.status);
        answer = new Uint8Array(await r.arrayBuffer());
      } catch (e) {
        if (++fails > 3) { stop = /^http/.test(e.message) ? e.message : "network"; break; }
        await sleep(fails * 1500);
        continue;
      }
      fails = 0;
      const [done, wait] = take(answer);
      answer = null;
      for (const [t, parts] of done) { handed = true; await hand(t.track, parts); }
      if (stop) break;
      still = tracks.reduce((a, t) => a + t.next + t.init, 0) > before ? 0 : still + 1;
      if (still > 4) { stop = tracks.every((t) => t.known) ? "no more data" : "quality"; break; }
      await sleep(Math.min(Math.max(wait, still * 500), 15000)); // the pace YouTube asks for
    }
  } catch (e) { stop = ["app", "other video", "format"].includes(e.message) ? e.message : "error"; }
  return stop === "other video" && handed ? "format" : stop;
};
