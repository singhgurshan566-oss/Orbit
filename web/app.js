const CATS = { food: 'Food', travel: 'Travel', shop: 'Shopping', bills: 'Bills', other: 'Other' };
const $ = id => document.getElementById(id);
const rs = n => '₹' + Math.round(n).toLocaleString('en-IN');
const VIEWS = { orbit: 'orbit', list: 'payments', facts: 'insights', link: 'link phone' };
// Pixel icons, one string per row: # ink, o orange, t teal.
const ICON_ROWS = {
  orbit: ['..........oo.', '..........oo.', '...#######...', '..#.......#..', '.#.........#.', '.#...ooo...#.', '.#...ooo...#.', '.#...ooo...#.', '.#.........#.', '..#.......#..', '...#######...', '.............', '.............'],
  list: ['.............', '..#########..', '..#.......#..', '..#.#####.#..', '..#.......#..', '..#.#####.#..', '..#.......#..', '..#.#####.#..', '..#.......#..', '..#.#####.#..', '..#.......#..', '..#.#.#.#.#..', '.............'],
  facts: ['.............', '.............', '.............', '....#####....', '..##.....##..', '.#...ttt...#.', '#....t#t....#', '.#...ttt...#.', '..##.....##..', '....#####....', '.............', '.............', '.............'],
  link: ['.............', '....#####....', '....#...#....', '....#...#....', '....#...#....', '....#...#....', '....#...#....', '....#...#....', '....#...#....', '....#...#....', '....#.#.#....', '....#####....', '.............']
};
const ICO = Object.fromEntries(Object.entries(ICON_ROWS).map(([k, rows]) => [k,
  `<svg class="ico" viewBox="0 0 13 13" aria-hidden="true">${rows.map((r, y) => [...r].map((c, x) => c === '.' ? '' : `<rect class="${c === '#' ? 'k' : c}" x="${x}" y="${y}" width="1" height="1"/>`).join('')).join('')}</svg>`]));
let me = null, view = 'orbit', off = new Set(), shown = null, limit = 31, timer = null, month = [], list = [], seen = '', grown = new Map(), growing = false, shownTotal = 0, tt = 0, nt = 0;
const mkey = t => { const d = new Date(t); return d.getFullYear() * 12 + d.getMonth() };
const mstr = k => `${Math.floor(k / 12)}-${String(k % 12 + 1).padStart(2, '0')}`;
const mname = (k, o) => new Date(Math.floor(k / 12), k % 12).toLocaleDateString('en-IN', o);
const esc = s => String(s).replace(/[&<>"]/g, c => '&#' + c.charCodeAt(0) + ';');
const hr = h => ((h % 12) || 12) + (h < 12 ? ' am' : ' pm');
const when = p => { const o = { day: 'numeric', month: 'short' }; if (!p.noTime) { o.hour = 'numeric'; o.minute = '2-digit' } return new Date(p.t).toLocaleString('en-IN', o) };
const note = t => { $('msg').textContent = t; clearTimeout(nt); nt = setTimeout(() => { $('msg').textContent = '' }, 3800) };
const calm = matchMedia('(prefers-reduced-motion: reduce)').matches;
function countTo(n) {
  cancelAnimationFrame(tt); if (calm) { shownTotal = n; $('total').textContent = rs(n); return }
  const from = shownTotal, t0 = performance.now(), step = t => { const k = Math.min(1, (t - t0) / 600); shownTotal = from + (n - from) * (1 - Math.pow(1 - k, 3)); $('total').textContent = rs(shownTotal); if (k < 1) tt = requestAnimationFrame(step) };
  tt = requestAnimationFrame(step)
}
async function api(path, method = 'GET', body) {
  let r; try { r = await fetch(path, { method, body: body instanceof Blob ? body : body && JSON.stringify(body) }) } catch (e) { throw Error('No connection. Try again.') }
  const j = await r.json().catch(() => ({}));
  if (r.status === 401 && me) { me = null; gate() }
  if (!r.ok) throw Error(j.error || 'Something went wrong.'); return j
}
let pts = [], sel = -1, rot = 0, tilt = .62, drag = null, last = 0;
let cv = $('sky'), g = cv.getContext('2d');
let spin = !matchMedia('(prefers-reduced-motion: reduce)').matches;
const css = getComputedStyle(document.documentElement), col = n => css.getPropertyValue('--' + n).trim();
function proj(an, r, y) {
  const a = an + rot, x = r * Math.cos(a), z = r * Math.sin(a), depth = z * Math.cos(tilt) + y * Math.sin(tilt), s = 620 / (620 - depth);
  return { x: 200 + x * s * .91, y: 218 + (z * Math.sin(tilt) - y * Math.cos(tilt)) * s * .91, s, depth }
}
// Ground texture: a light halftone, drawn once and reused.
let tex = null;
function groundTex() {
  if (tex) return tex;
  const c = document.createElement('canvas'); c.width = c.height = 24; const x = c.getContext('2d');
  x.fillStyle = col('paper'); x.fillRect(0, 0, 24, 24); x.fillStyle = col('ink'); x.globalAlpha = .3;
  for (const [u, v] of [[6, 6], [18, 18]]) { x.beginPath(); x.arc(u, v, 2.6, 0, 7); x.fill() }
  tex = g.createPattern(c, 'repeat'); tex.setTransform(new DOMMatrix().scale(.25)); return tex
}
// The ₹ badge in the middle: a flat green disc that always faces you.
const RUPEE = new Path2D('M-17 -50H-1C17 -50 17 -26 -1 -26H-17L12 0M-17 -36H19M-17 -50H19');
function drawRupee() {
  const q = proj(0, 0, 16), k = q.s * .91, ink = col('ink');
  g.beginPath(); g.arc(q.x, q.y, 25 * k, 0, 2 * Math.PI); g.fillStyle = col('desk'); g.fill(); g.lineWidth = 2.5; g.strokeStyle = ink; g.stroke();
  g.save(); g.translate(q.x, q.y); g.scale(k * .46, k * .46); g.translate(-1, 25); g.lineJoin = 'round'; g.lineWidth = 10; g.strokeStyle = ink; g.stroke(RUPEE); g.restore()
}
function paint() {
  const w = cv.clientWidth, dpr = devicePixelRatio || 1; if (!w) return;
  if (cv.width !== Math.round(w * dpr)) cv.width = cv.height = Math.round(w * dpr);
  g.setTransform(cv.width / 400, 0, 0, cv.width / 400, 0, 0); g.clearRect(0, 0, 400, 400); g.lineJoin = 'round';
  const path = (r, dy = 0) => { g.beginPath(); for (let i = 0; i <= 72; i++) { const q = proj(i / 72 * 2 * Math.PI, r, 0); i ? g.lineTo(q.x, q.y + dy) : g.moveTo(q.x, q.y + dy) } g.closePath() };
  const ink = col('ink'), thick = 7 * Math.cos(tilt) + 1;
  // ground: a thick halftone disc with a dark edge
  g.fillStyle = ink; g.strokeStyle = ink; g.lineWidth = 2.5;
  for (let k = thick; k >= 0; k -= 1) { path(176, k); g.fill() }
  path(176, thick); g.stroke();
  path(176); g.fillStyle = groundTex(); g.fill(); g.lineWidth = 2.5; g.strokeStyle = ink; g.stroke();
  g.lineWidth = 1; for (const r of [58, 114]) { path(r); g.stroke() }
  g.font = '900 12.5px Nunito, sans-serif'; g.textAlign = 'center'; g.textBaseline = 'middle'; g.fillStyle = ink;
  ['12 am', '6 am', '12 pm', '6 pm'].forEach((t, i) => {
    const an = i * Math.PI / 2 - Math.PI / 2, a = proj(an, 28, 0), b = proj(an, 176, 0), l = proj(an, 199, 0);
    g.lineWidth = 1.1; g.beginPath(); g.moveTo(a.x, a.y); g.lineTo(b.x, b.y); g.stroke(); g.fillText(t, l.x, l.y + thick * Math.max(0, Math.sin(an + rot)))
  });
  // each payment: a thin straight stem from the ground up to a solid dot; the ₹ badge is sorted in with them
  const nowp = performance.now(); growing = false;
  const items = pts.map((d, i) => {
    const gr = d.t0 === undefined ? 1 : Math.max(0, Math.min(1, (nowp - d.t0) / 700)); if (gr < 1) growing = true;
    const e = gr < 1 ? 1 + 2.70158 * Math.pow(gr - 1, 3) + 1.70158 * Math.pow(gr - 1, 2) : 1; // springs up from the ground
    return { d, i, gr, e, q: proj(d.an, d.r, d.y * e), b: proj(d.an, d.r, 0) }
  }).filter(o => o.gr > 0);
  items.push({ rup: true, q: proj(0, 0, 16) });
  items.sort((a, b) => a.q.depth - b.q.depth).forEach(({ d, i, q, b, e, rup }) => {
    if (rup) { drawRupee(); return }
    const r = (d.size * .9 + 1.5) * q.s * (.35 + .65 * Math.min(1, e)); d.at = q; g.globalAlpha = d.p.noTime ? .55 : 1;
    g.lineWidth = 1.1; g.strokeStyle = ink; g.beginPath(); g.moveTo(b.x, b.y); g.lineTo(q.x, q.y); g.stroke();
    g.fillStyle = col(d.p.c); g.lineWidth = 1.9; g.beginPath(); g.arc(q.x, q.y, r, 0, 2 * Math.PI); g.fill(); g.stroke();
    g.globalAlpha = 1;
    if (i === sel) { g.lineWidth = 2.2; g.strokeStyle = ink; g.setLineDash([4, 3]); g.beginPath(); g.arc(q.x, q.y, r + 5, 0, 2 * Math.PI); g.stroke(); g.setLineDash([]) }
  });
}
// Sign-in scene: the same orbit with sample dots, drawn on the sign-in canvas.
const hero = { cv: $('heroSky') }; hero.g = hero.cv.getContext('2d');
hero.pts = Array.from({ length: 18 }, (_, i) => ({ p: { c: ['food', 'travel', 'shop', 'bills', 'other'][i % 5], noTime: false }, an: i * 2.399, r: 64 + (i * 47) % 106, y: 18 + (i * 29) % 78, size: 3 + (i * 7) % 5, t0: 0 }));
function paintOn(c, ctx, P) { const o = [cv, g, pts, sel]; cv = c; g = ctx; pts = P; sel = -1; try { paint() } finally { [cv, g, pts, sel] = o } }
function choose(i) { sel = i; const p = pts[i].p, d = $('detail'); d.className = 'hit'; d.innerHTML = `<i class="sw" style="background:var(--${p.c})"></i><span>${esc(p.w)}<small>${when(p)}</small></span><b class="amt">${rs(p.a)}</b>`; paint() }
function setSpin(v) { spin = v; $('spin').textContent = v ? 'Pause rotation' : 'Rotate' }
cv.onpointerdown = e => { drag = { x: e.clientX, y: e.clientY, moved: 0 }; cv.setPointerCapture(e.pointerId) };
cv.onpointermove = e => {
  if (!drag) return; const dx = e.clientX - drag.x, dy = e.clientY - drag.y; drag.x = e.clientX; drag.y = e.clientY; drag.moved += Math.abs(dx) + Math.abs(dy);
  rot += dx * .01; tilt = Math.max(.25, Math.min(1.4, tilt + dy * .006)); paint()
};
cv.onpointerup = e => {
  if (drag && drag.moved < 8) {
    const b = cv.getBoundingClientRect(), x = (e.clientX - b.left) * 400 / b.width, y = (e.clientY - b.top) * 400 / b.height;
    let best = -1, near = 24; pts.forEach((d, i) => { if (!d.at) return; const k = Math.hypot(d.at.x - x, d.at.y - y); if (k < near) { near = k; best = i } });
    if (best >= 0) { setSpin(false); choose(best); navigator.vibrate && navigator.vibrate(8) }
  } drag = null
};
cv.onpointercancel = () => drag = null;
cv.onkeydown = e => {
  const k = e.key; if (!k.startsWith('Arrow')) return; e.preventDefault(); setSpin(false);
  if (k === 'ArrowLeft') { rot -= .15; paint() } else if (k === 'ArrowRight') { rot += .15; paint() } else if (pts.length) choose((sel + (k === 'ArrowDown' ? 1 : pts.length - 1) + (sel < 0 && k === 'ArrowUp' ? 1 : 0)) % pts.length)
};
$('spin').onclick = () => setSpin(!spin);
function frame(t) {
  if (spin && !drag) rot += Math.min(50, t - last) * .00022;
  if (!$('gate').hidden) paintOn(hero.cv, hero.g, hero.pts);
  else if ((spin && !drag) || growing) paint(); else if (!drag && t - last > 400) paint();
  last = t; requestAnimationFrame(frame)
}
function show(v) { view = v; scrollTo({ top: 0 }); for (const k in VIEWS) $('v-' + k).hidden = k !== v; render() }
function months() { const first = Math.min(mkey(me.created), me.first ? mkey(me.first) : 1e9), now = mkey(Date.now()), out = []; for (let k = first; k <= Math.max(now, first); k++)out.push(k); return out }
async function load() {
  const want = shown;
  try {
    const [m, p] = await Promise.all([api('api/me'), api('api/payments?month=' + mstr(want))]);
    if (want !== shown) return; me = m;
    const sig = JSON.stringify([p, m.lastIngest, m.first, want]); if (sig === seen) return; seen = sig; month = p; render()
  }
  catch (e) { note(e.message) }
}
function go(k) { shown = k; grown.clear(); month = []; seen = ''; stop(); render(); load() }
function render() {
  if (!me) return;
  const all = months();
  $('month').innerHTML = [...all].reverse().map(k => `<option value="${k}"${k === shown ? ' selected' : ''}>${mname(k, { month: 'long', year: 'numeric' })}</option>`).join('');
  $('folders').innerHTML = all.slice(-4).map(k => `<button class="icon" data-k="${k}" aria-pressed="${k === shown}"><svg viewBox="0 0 54 46" aria-hidden="true"><path d="M3 8q0-5 5-5h12l5 7h21q5 0 5 5v23q0 5-5 5H8q-5 0-5-5z"/></svg>${mname(k, { month: 'short', year: '2-digit' })}</button>`).join('');
  $('folders').querySelectorAll('button').forEach(b => b.onclick = () => go(+b.dataset.k));
  $('mode').textContent = mname(shown, { month: 'long', year: 'numeric' });
  list = month.filter(p => !off.has(p.c) && new Date(p.t).getDate() <= limit).sort((a, b) => b.a - a.a);
  const total = list.reduce((s, p) => s + p.a, 0); countTo(total); $('sub').textContent = list.length ? `${list.length} payment${list.length === 1 ? '' : 's'} · biggest ${list[0].w}` : 'No payments yet';
  const top = Math.max(1, ...month.map(p => p.a)), keep = sel >= 0 && pts[sel] ? pts[sel].p.id : null;
  const nowt = performance.now(), first = grown.size === 0;
  pts = list.map((p, i) => { const d = new Date(p.t); let t0 = grown.get(p.id); if (t0 === undefined) { t0 = nowt + (first ? i * 28 : 0); grown.set(p.id, t0) } return { p, t0, an: (d.getHours() + d.getMinutes() / 60) / 24 * 2 * Math.PI - Math.PI / 2, r: 58 + (d.getDate() - 1) / 30 * 112, y: 10 + Math.sqrt(p.a / top) * 92, size: Math.min(9, 3 + Math.sqrt(p.a) / 7) } });
  sel = -1; paint();
  $('detail').className = ''; $('detail').textContent = list.length ? 'Tap a dot to see the payment. Drag to turn. Taller means costlier.' : 'No payments in this month yet. Link your phone or paste a bank SMS.';
  if (keep !== null) { const i = pts.findIndex(d => d.p.id === keep); if (i >= 0) choose(i) }
  $('views').innerHTML = Object.entries(VIEWS).map(([k, v]) => `<button data-v="${k}" aria-current="${k === view}">${ICO[k]}${v}${k === 'list' ? `<span class="badge">${list.length}</span>` : ''}</button>`).join('');
  $('views').querySelectorAll('button').forEach(b => b.onclick = () => show(b.dataset.v));
  $('chips').innerHTML = Object.entries(CATS).map(([k, v]) => `<button data-c="${k}" aria-pressed="${!off.has(k)}"><i style="background:var(--${k})"></i>${v}<span class="badge">${month.filter(p => p.c === k).length}</span></button>`).join('');
  $('chips').querySelectorAll('button').forEach(b => b.onclick = () => { const c = b.dataset.c; off.has(c) ? off.delete(c) : off.add(c); render() });
  const byDate = [...list].sort((a, b) => b.t - a.t);
  $('rows').innerHTML = byDate.map((p, i) => `<li><button class="pick" data-i="${i}"><i style="width:14px;height:14px;border:2px solid var(--ink);border-radius:4px;background:var(--${p.c});flex:none"></i><span>${esc(p.w)}<small>${when(p)}</small></span><b>${rs(p.a)}</b></button><button data-del="${p.id}" aria-label="Delete ${esc(p.w)}">×</button></li>`).join('') || '<li>No payments yet.</li>';
  $('rows').querySelectorAll('.pick').forEach(b => b.onclick = () => { const p = byDate[b.dataset.i]; setSpin(false); show('orbit'); choose(pts.findIndex(d => d.p === p)) });
  $('rows').querySelectorAll('[data-del]').forEach(b => b.onclick = async () => { if (!b.dataset.armed) { b.dataset.armed = 1; b.textContent = 'Delete?'; return } try { await api('api/payments/' + b.dataset.del, 'DELETE'); seen = ''; await load() } catch (e) { note(e.message) } });
  const facts = [];
  if (list.length) {
    const hours = Array(24).fill(0), who = {}; let late = 0, small = 0, sc = 0;
    list.forEach(p => { const H = p.noTime ? -1 : new Date(p.t).getHours(); if (H >= 0) hours[H]++; const w = who[p.w] || (who[p.w] = [0, 0]); w[0]++; w[1] += p.a; if (H >= 22 || (H >= 0 && H < 4)) late += p.a; if (p.a < 100) { small += p.a; sc++ } });
    const bh = hours.indexOf(Math.max(...hours)), fav = Object.entries(who).sort((a, b) => b[1][0] - a[1][0])[0];
    facts.push(['Busiest hour', hours[bh] ? `${hr(bh)} to ${hr((bh + 1) % 24)}` : 'No times available'], ['Your regular', `${fav[0]}, ${fav[1][0]} ${fav[1][0] === 1 ? 'time' : 'times'}, ${rs(fav[1][1])}`], ['After 10 pm', `${rs(late)} (${Math.round(late / total * 100)}%)`], ['Under ₹100', `${sc} payments, ${rs(small)}`], ['Biggest', `${list[0].w}, ${rs(list[0].a)}`]);
  }
  $('facts').innerHTML = facts.map(f => `<li><span>${f[0]}</span><b>${esc(f[1])}</b></li>`).join('') || '<li>No payments yet.</li>';
  $('status').textContent = me.lastIngest ? `Linked. Last message received ${new Date(me.lastIngest).toLocaleString('en-IN')}.` : me.linked ? 'Link created. Waiting for the first message from your phone.' : 'Your phone is not linked yet.';
  $('mkkey').textContent = me.linked ? 'Replace my private link' : 'Create my private link';
  { const n = me.avatar | 0; $('me').style.setProperty('--c', n % 8); $('me').style.setProperty('--r', n >> 3) }
  $('who-am-i').textContent = `${me.phone}, with Orbit since ${new Date(me.created).toLocaleDateString('en-IN', { day: 'numeric', month: 'long', year: 'numeric' })}.`;
}
function stop() { clearInterval(timer); timer = null; limit = 31; $('play').textContent = 'Replay month' }
$('play').onclick = () => { if (timer) { stop(); render(); return } show('orbit'); limit = 0; $('play').textContent = 'Stop'; timer = setInterval(() => { limit++; render(); if (limit >= 31) { stop(); render() } }, 220) };
$('spin').onclick = () => setSpin(!spin);
$('me').onclick = () => {
  const cur = me.avatar | 0;
  $('avgrid').innerHTML = Array.from({ length: 64 }, (_, i) => `<button class="av" data-n="${i}" aria-pressed="${i === cur}" aria-label="Avatar ${i + 1}" style="--c:${i % 8};--r:${i >> 3}"></button>`).join('');
  $('adlg').showModal()
};
$('avgrid').onclick = async e => {
  const b = e.target.closest('[data-n]'); if (!b) return;
  try { await api('api/avatar', 'PUT', { id: +b.dataset.n }); me.avatar = +b.dataset.n; $('adlg').close(); render(); note('Avatar changed.') } catch (x) { note(x.message) }
};
$('aclose').onclick = () => $('adlg').close();
$('month').onchange = e => go(+e.target.value);
$('cat').innerHTML = Object.entries(CATS).map(([k, v]) => `<option value="${k}">${v}</option>`).join('');
const local = d => new Date(d - d.getTimezoneOffset() * 6e4).toISOString().slice(0, 16);
const openNew = () => { $('f').reset(); $('sms2').value = ''; $('when').value = local(new Date()); $('hint').textContent = ''; $('dlg').showModal() };
$('new').onclick = openNew; $('fab').onclick = openNew;
for (const id of ['dlg', 'adlg']) $(id).onclick = e => { if (e.target === $(id)) $(id).close() };
$('cancel').onclick = () => $('dlg').close();
$('f').onsubmit = async e => {
  e.preventDefault(); const p = { t: new Date($('when').value).getTime(), a: +$('amt').value, w: $('who').value.trim(), c: $('cat').value };
  try { await api('api/payments', 'POST', p) } catch (x) { $('hint').textContent = x.message; return }
  $('dlg').close(); off.delete(p.c); note('Added.'); await api('api/me').then(m => me = m); go(mkey(p.t))
};
async function paste(inp = $('sms')) {
  const text = inp.value.trim(); if (!text) return;
  try {
    const r = await api('api/sms', 'POST', { text });
    if (!r.payment) { note('That does not look like a payment, so nothing was added.'); return }
    inp.value = ''; note(r.added ? `Added ${rs(r.payment.a)} to ${r.payment.w}.` : 'That payment is already saved.'); me = await api('api/me'); go(mkey(r.payment.t))
  }
  catch (e) { note(e.message) }
}
$('read').onclick = () => paste(); $('sms').onkeydown = e => { if (e.key === 'Enter') paste() };
$('read2').onclick = async () => { await paste($('sms2')); if (!$('sms2').value) $('dlg').close() }; $('sms2').onkeydown = e => { if (e.key === 'Enter') $('read2').click() };
$('imp').onclick = () => $('file').click();
$('file').onchange = async e => { const f = e.target.files[0]; if (!f) return; try { const r = await api('api/import', 'POST', f); seen = ''; await load(); note(`Added ${r.added} payments. Check other months in the list.`) } catch (x) { note(x.message) } e.target.value = '' };
$('mkkey').onclick = async () => {
  if (me.linked && !$('mkkey').dataset.armed) { $('mkkey').dataset.armed = 1; $('mkkey').textContent = 'Tap again. Your old link will stop working.'; return }
  try { const r = await api('api/key', 'POST'); delete $('mkkey').dataset.armed; $('url').value = new URL('ingest/' + r.key, location.href.split('#')[0]).href; $('keybox').hidden = false; me.linked = true; render() } catch (e) { note(e.message) }
};
$('copy').onclick = () => navigator.clipboard.writeText($('url').value).then(() => note('Copied.'), () => { $('url').select(); note('Press copy on the selected link.') });

const smsPlugin = window.Capacitor?.Plugins?.OrbitSms;

async function refreshSmsStatus() {
  if (!smsPlugin) {
    $('android-status').textContent = 'Open Orbit on your Android phone to enable forwarding.';
    return;
  }

  try {
    const result = await smsPlugin.isForwardingEnabled();
    $('android-status').textContent = result.enabled
      ? 'Automatic SMS forwarding is enabled.'
      : 'Automatic SMS forwarding is off.';

    $('android-enable').hidden = result.enabled;
    $('android-disable').hidden = !result.enabled;
  } catch (e) {
    $('android-status').textContent = 'Could not check forwarding status.';
  }
}

$('android-enable').onclick = async () => {
  try {
    if (!smsPlugin) throw Error('Open Orbit in the Android app.');

    const linkText = $('android-link').value.trim();
    if (!linkText) throw Error('Paste your existing private link first.');

    const link = new URL(linkText);

    if (link.origin !== location.origin) {
      throw Error('This link must belong to your current Orbit server.');
    }

    const parts = link.pathname.split('/').filter(Boolean);

    if (parts.length !== 2 || parts[0] !== 'ingest') {
      throw Error('That does not look like a valid Orbit private link.');
    }

    let permission = await smsPlugin.checkSmsPermission();

    if (!permission.granted) {
      permission = await smsPlugin.requestSmsPermission();
    }

    if (!permission.granted) {
      throw Error('SMS permission is required to enable forwarding.');
    }

    await smsPlugin.configureForwarding({
      serverUrl: link.origin,
      key: parts[1]
    });

    $('android-status').textContent = 'Automatic SMS forwarding is enabled.';
    $('android-enable').hidden = true;
    $('android-disable').hidden = false;
    note('Automatic forwarding enabled.');
  } catch (e) {
    note(e.message || 'Could not enable forwarding.');
  }
};

$('android-disable').onclick = async () => {
  try {
    if (!smsPlugin) throw Error('Open Orbit in the Android app.');

    await smsPlugin.disableForwarding();
    $('android-status').textContent = 'Automatic SMS forwarding is off.';
    $('android-enable').hidden = false;
    $('android-disable').hidden = true;
    note('Automatic forwarding disabled.');
  } catch (e) {
    note(e.message || 'Could not disable forwarding.');
  }
};

refreshSmsStatus();

$('out').onclick = async () => { try { await api('api/logout', 'POST'); location.reload() } catch (e) { note(e.message) } };
$('wipe').onclick = async () => { if (!$('wipe').dataset.armed) { $('wipe').dataset.armed = 1; $('wipe').textContent = 'Tap again to delete everything'; return } try { await api('api/account', 'DELETE'); location.reload() } catch (e) { note(e.message) } };

function gate() { $('app').hidden = true; $('gate').hidden = false; hero.pts.forEach((d, i) => d.t0 = performance.now() + i * 80) }
let asked = false;
$('login').onsubmit = async e => {
  e.preventDefault(); $('gmsg').textContent = ''; $('go').disabled = true;
  try {
    if (!asked) { await api('api/auth/code', 'POST', { phone: $('phone').value }); asked = true; $('code').hidden = $('back').hidden = false; $('phone').readOnly = true; $('go').textContent = 'Sign in'; $('code').focus() }
    else { await api('api/auth/verify', 'POST', { phone: $('phone').value, code: $('code').value.trim() }); await start() }
  }
  catch (x) { $('gmsg').textContent = x.message } $('go').disabled = false
};
$('back').onclick = () => { asked = false; $('code').hidden = $('back').hidden = true; $('code').value = ''; $('phone').readOnly = false; $('go').textContent = 'Send code'; $('gmsg').textContent = '' };
async function start() {
  try { me = await api('api/me') } catch (e) { me = null; gate(); return }
  $('gate').hidden = true; $('app').hidden = false; go(mkey(Date.now()))
}
setInterval(() => { if (me && !timer && !document.hidden && !$('dlg').open) load() }, 8000);
setSpin(spin); requestAnimationFrame(frame); start();
