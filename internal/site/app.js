// The page works without this file. With it you can say where you are, go from proxy to proxy, sort, and see the whole list.
// Nothing leaves the page: the country is guessed from the clock of the device, not from an address.
const $ = (id) => document.getElementById(id), root = document.documentElement, T = JSON.parse($('texts').textContent), calm = matchMedia('(prefers-reduced-motion: reduce)').matches;
const num = new Intl.NumberFormat(T.lang, { useGrouping: false }), n = (x) => num.format(x), fill = (s, o) => s.replace(/\{(\w+)\}/g, (_, k) => n(o[k])), names = (list) => list.map((c) => T.names[c] ?? c).join(T.comma);

/* ---- The wall: every tested proxy is a window in the dark. Lit: Telegram answered. It moves like water, and rests when nobody touches it. ---- */
const wall = (() => {
  const c = $('wall'), g = c.getContext('2d'), LIT = T.life.length, ALL = LIT + T.failed, lo = Math.min(...T.life), hi = Math.max(...T.life), mirror = root.dir === 'rtl';
  const STOPS = [[0, 40, 27, 8], [.3, 122, 80, 14], [.6, 214, 150, 30], [.8, 255, 197, 61], [1, 255, 240, 206]], ramp = (t) => { let i = 1; while (i < STOPS.length - 1 && t > STOPS[i][0]) i++; const [a, ...p] = STOPS[i - 1], [b, ...q] = STOPS[i], k = Math.min(1, Math.max(0, (t - a) / (b - a))); return p.map((x, j) => x + (q[j] - x) * k); };
  const css = (p, k) => `rgb(${p.map((x) => Math.round(x * k)).join(' ')})`, TOP = [], SIDE = []; for (let i = 0; i < 64; i++) { const p = ramp(i / 63); TOP.push(css(p, 1)); SIDE.push(css(p, .46)); }
  let W = 0, s = 0, cols = 0, rows = 0, owner, cellOf, h, v, on, off = null, chosen = 0, front = calm ? 9 : -.04, last = 0, busy = false, near = false;
  const hash = (i, j) => { const x = Math.sin(i * 127.1 + j * 311.7) * 43758.5453; return x - Math.floor(x); };

  function build() {
    const w = c.clientWidth, high = c.clientHeight; if (!w || w === W) return; W = w; const dpr = Math.min(devicePixelRatio || 1, 2), room = ALL * 1.34;
    s = Math.sqrt(w * high / room); cols = Math.round(w / s); s = w / cols; rows = Math.floor(high / s); c.width = w * dpr; c.height = high * dpr; g.setTransform(dpr, 0, 0, dpr, 0, 0);
    // The best ones get the places along a flowing line, the others lie further out, and the failed ones crumble away at the edge.
    const places = []; for (let j = 0; j < rows; j++) for (let i = 0; i < cols; i++) { const x = (mirror ? cols - 1 - i : i) / cols, mid = .56 + .15 * Math.sin(x * 5.2 + 2.6) + .05 * Math.sin(x * 13 + 1); places.push([Math.abs((j + .5) / rows - mid) + .15 * (hash(i, j) - .5), j * cols + i]); }
    places.sort((a, b) => a[0] - b[0]); owner = new Int16Array(rows * cols).fill(-1); cellOf = new Int32Array(ALL).fill(-1); places.slice(0, ALL).forEach(([, k], i) => { owner[k] = i; cellOf[i] = k; });
    h = new Float32Array(rows * cols); v = new Float32Array(rows * cols); on = new Float32Array(rows * cols).fill(calm || front > 2 ? 1 : 0); draw();
  }
  function draw() {
    g.clearRect(0, 0, W, rows * s + s); const gap = Math.max(1.5, s * .12), size = s - gap, r = s * .13, soft = s > 15, box = (x, y, w, z) => { if (soft) { g.beginPath(); g.roundRect(x, y, w, z, r); g.fill(); } else g.fillRect(x, y, w, z); }; // round corners cannot be seen on small blocks
    for (let k = 0; k < owner.length; k++) {
      const o = owner[k]; if (o < 0) continue; const i = k % cols, j = (k - i) / cols, lit = o < LIT && on[k] > 0 && !off?.[o], t = lit ? (T.life[o] - lo) / (hi - lo || 1) * .55 + (1 - o / LIT) * .45 : 0, up = Math.max(0, h[k]), lift = up * s * .8 + (lit ? on[k] * s * .16 : 0), x = i * s + gap / 2, y = j * s + gap / 2 + s * .2;
      let top, side; if (o === chosen && on[k] > .5) { top = '#fff'; side = '#8d8d92'; } else if (lit) { const q = Math.min(63, Math.round((.12 + t * .7) * 63 * on[k] + up * 20)); top = TOP[q]; side = SIDE[q]; } else { const q = Math.round(19 + up * 46 + (on[k] ? 0 : 8)); top = `rgb(${q} ${q} ${q + 2})`; side = '#0b0b0c'; }
      if (lift > .4) { g.fillStyle = side; box(x, y - lift, size, size + lift); } g.fillStyle = top; box(x, y - lift, size, size);
    }
  }
  function step() {
    let e = 0; for (let k = 0; k < h.length; k++) { const i = k % cols, a = i ? h[k - 1] : h[k], b = i < cols - 1 ? h[k + 1] : h[k], u = k >= cols ? h[k - cols] : h[k], d = k < h.length - cols ? h[k + cols] : h[k]; v[k] = (v[k] + ((a + b + u + d) / 4 - h[k]) * .5 - h[k] * .035) * .93; }
    for (let k = 0; k < h.length; k++) { h[k] += v[k]; e = Math.max(e, Math.abs(h[k]), Math.abs(v[k])); } return e;
  }
  function tick(now) {
    if (!near) { busy = false; return; } const real = Math.min(120, now - last), dt = Math.min(50, real); last = now; let e = 0; for (let i = Math.max(1, Math.round(dt / 16.7)); i--;) e = step();
    if (front < 2) { front += real / 1300; for (let k = 0; k < on.length; k++) { const i = k % cols, x = (mirror ? cols - 1 - i : i) / cols; if (!on[k] && x < front - .12 * hash(k, 3)) { on[k] = .02; v[k] += .34; } } e = 1; }
    for (let k = 0; k < on.length; k++) if (on[k] > 0 && on[k] < 1) { on[k] = Math.min(1, on[k] + dt / 240); e = 1; }
    draw(); if (e > .008) requestAnimationFrame(tick); else busy = false;
  }
  const wake = () => { if (calm) { draw(); return; } if (!busy && near) { busy = true; last = performance.now(); requestAnimationFrame(tick); } };
  const push = (x, y, power, wide) => { const a = x / s, b = (y - s * .2) / s; for (let j = Math.max(0, Math.floor(b - wide)); j <= Math.min(rows - 1, b + wide); j++) for (let i = Math.max(0, Math.floor(a - wide)); i <= Math.min(cols - 1, a + wide); i++) { const d = Math.hypot(i + .5 - a, j + .5 - b) / wide; if (d < 1) v[j * cols + i] += power * (1 - d) ** 2; } wake(); };
  const at = (e) => { const b = c.getBoundingClientRect(); return [e.clientX - b.left, e.clientY - b.top]; };
  const find = (x, y) => { let best = -1, far = 3; const a = x / s - .5, b = (y - s * .2) / s - .5; for (let o = 0; o < LIT; o++) { if (off?.[o]) continue; const k = cellOf[o]; if (k < 0) continue; const d = Math.hypot(k % cols - a, Math.floor(k / cols) - b); if (d < far) { far = d; best = o; } } return best; };
  c.addEventListener('pointermove', (e) => { if (!calm && e.pointerType === 'mouse') push(...at(e), .055, 2.6); });
  c.addEventListener('click', async (e) => { const [x, y] = at(e), o = find(x, y); if (o >= 0) { await ready; choose(view.findIndex((p) => p.i === o), true); if (innerWidth < 900) $('card').scrollIntoView({ block: 'center', behavior: calm ? 'auto' : 'smooth' }); } });
  new ResizeObserver(build).observe(c); new IntersectionObserver(([e]) => { near = e.isIntersecting; if (near) wake(); }, { rootMargin: '-12% 0px' }).observe(c); build();
  return { choose(o, splash) { chosen = o; const k = cellOf?.[o] ?? -1; if (k >= 0 && splash && !calm) push((k % cols + .5) * s, (Math.floor(k / cols) + .7) * s, .5, 2.4); else wake(); if (calm || !busy) draw(); }, hide(set) { off = set; if (calm || !near) draw(); else push(W / 2, rows * s / 2, .02, 2); } };
})();

/* ---- The list ---- */
const query = (p) => `server=${encodeURIComponent(p.server)}&port=${p.port}&secret=${p.secret}`, blocks = (life) => Math.min(8, Math.max(1, Math.ceil(life * 8 / 100))), age = (p) => (p.weeks ? n(p.weeks) : T.new), time = (p) => fill(T.ms, { n: p.answer });
const mask = (p) => { const s = p.secret.length > 34 && p.secret.startsWith('ee') ? p.secret.slice(34).replace(/../g, (x) => String.fromCharCode(parseInt(x, 16))).replace(/\0+$/, '') : ''; return /^[a-z0-9-]+(\.[a-z0-9-]+)+$/i.test(s) ? s : ''; }; // only a real name may be shown: the text comes from strangers
const hard = (p) => p.port === 443 && mask(p) !== ''; // looks like a visit to a normal website
const first = $('rows').children[0]; const FEW = innerWidth < 900 ? 12 : T.first; let all = [], view = [], at = 0, shown = FEW;

function choose(i, loud) {
  at = (i + view.length) % view.length; const p = view[at], b = blocks(p.life);
  $('c-name').textContent = p.name; $('c-server').textContent = `${p.server}:${p.port}`; $('c-life').className = `life l${b}`; $('c-life').setAttribute('aria-label', fill(T.of, { ok: b, all: 8 })); $('c-weeks').textContent = age(p); $('c-tests').textContent = p.passed; $('c-answer').textContent = time(p); $('c-mask').textContent = mask(p) || T.bare; $('c-in').hidden = !p.inside.length; $('c-inside').textContent = names(p.inside);
  $('c-go').href = `tg://proxy?${query(p)}`; $('c-copy').dataset.link = `https://t.me/proxy?${query(p)}`; wall.choose(p.i, loud); if (loud) $('c-say').textContent = `${p.name}, ${T.answer} ${time(p)}`;
}
function row(p) {
  const r = first.cloneNode(true), q = (s) => r.querySelector(s), b = blocks(p.life);
  q('.r-name').textContent = p.name; q('.r-server').textContent = `${p.server}:${p.port}`; q('.life').className = `life l${b}`; q('.life').setAttribute('aria-label', fill(T.of, { ok: b, all: 8 })); q('.r-weeks').textContent = age(p); if (p.weeks) q('.r-weeks').dataset.l = T.weeks; else delete q('.r-weeks').dataset.l; q('.r-tests').textContent = p.passed; q('.r-answer').textContent = time(p); q('.r-in').textContent = names(p.inside);
  q('a').href = `tg://proxy?${query(p)}`; q('a').setAttribute('aria-label', `${T.connect}: ${p.server}:${p.port}`); return r;
}
function list() { $('rows').replaceChildren(...view.slice(0, shown).map(row)); $('more').hidden = shown >= view.length; }
function filter(loud) {
  const c = $('where').value, by = $('sort').value, near = (p) => (!c || p.inside.includes(c) ? 0 : p.country === c ? 1 : 2); // was open from there, stands there, is hard to recognise
  view = c ? all.filter((p) => near(p) < 2 || hard(p)) : [...all]; if (!view.length) view = [...all];
  view.sort((a, b) => near(a) - near(b) || (by === 'answer' ? a.answer - b.answer : by === 'country' ? a.name.localeCompare(b.name, T.lang) : 0) || a.i - b.i);
  const off = new Uint8Array(all.length).fill(1); for (const p of view) off[p.i] = 0; wall.hide(view.length < all.length ? off : null); shown = FEW; choose(0, loud); list(); $('h-list').textContent = fill(view.length < all.length ? T.some : T.list, { n: view.length });
}
const ready = (async () => {
  const r = await fetch(new URL('page.json', import.meta.url)); if (!r.ok) throw new Error(r.status);
  all = (await r.json()).map(([server, port, secret, country, answer, weeks, ok, tests, inside, life], i) => ({ i, server, port, secret, country, name: T.names[country] ?? T.unknown, answer, weeks, passed: fill(T.of, { ok, all: tests }), inside: inside ? inside.split(',') : [], life }));
  $('where').value = T.zones[Intl.DateTimeFormat().resolvedOptions().timeZone] ?? ''; filter(); root.classList.add('js');
})();
ready.catch(() => {}); // without the list the first proxies in the page stay as they are

$('c-next').onclick = () => choose(at + 1, true); $('where').onchange = () => filter(true); $('sort').onchange = () => filter(true);
$('more').onclick = () => { const from = shown; shown += 48; list(); $('rows').children[from]?.querySelector('a').focus({ preventScroll: true }); };
$('c-copy').onclick = async (e) => { const b = e.currentTarget, old = b.dataset.old ??= b.textContent; try { await navigator.clipboard.writeText(b.dataset.link); } catch { const a = Object.assign(document.createElement('textarea'), { value: b.dataset.link }); document.body.append(a); a.select(); document.execCommand('copy'); a.remove(); b.focus(); } b.textContent = T.copied; $('c-say').textContent = T.copied; clearTimeout(b.wait); b.wait = setTimeout(() => { b.textContent = old; }, 1800); };
const day = $('day'); try { day.textContent = day.dataset.text.replace('{date}', new Intl.DateTimeFormat(T.lang, { dateStyle: 'long', timeZone: 'UTC' }).format(new Date(day.dataset.day))); } catch { /* the date in numbers stays */ }

// The picture of the test plays once when it comes into view, and again when it is pressed.
const path = $('path'), play = () => { path.classList.remove('run'); void path.offsetWidth; path.classList.add('run'); }; new IntersectionObserver(([e], o) => { if (e.isIntersecting) { o.disconnect(); play(); } }, { threshold: .7 }).observe(path); path.onclick = play;

// The last list stays on the device, so that this page still opens when the network blocks it.
if ('serviceWorker' in navigator && window.caches) addEventListener('load', async () => {
  try {
    await ready; const js = import.meta.url, here = location.origin + location.pathname, file = (name) => new URL(name, js).href; await navigator.serviceWorker.register(file('sw.js')); const c = await caches.open('tgproxy');
    const others = (await c.keys()).map((k) => k.url).filter((u) => u.endsWith('/') && u !== here).map((u) => new Request(u, { cache: 'no-cache' })); // other languages that were opened before need the new script too
    await c.addAll([here, js, file('page.json'), file('favicon.svg'), ...others]); for (const k of await c.keys()) if (k.url.endsWith('.js') && k.url !== js) await c.delete(k);
  } catch { /* a private window or a full device: the page works anyway */ }
});
