'use strict';
// Tiny DOM helper: h('div',{class:'x',onclick:fn},child,...)
function h(tag, attrs, ...kids) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
    else if (k === 'class') e.className = v;
    else if (v !== false && v != null) e.setAttribute(k, v === true ? '' : v);
  }
  for (const c of kids.flat()) if (c != null && c !== false) e.append(c.nodeType ? c : document.createTextNode(c));
  return e;
}
async function api(path, opts = {}) {
  const o = { credentials: 'same-origin', ...opts };
  if (o.json !== undefined) { o.method = o.method || 'POST'; o.headers = { 'Content-Type': 'application/json' }; o.body = JSON.stringify(o.json); }
  const r = await fetch(path, o);
  if (r.status === 401) { location.reload(); throw new Error('signed out'); }
  const ct = r.headers.get('content-type') || '';
  const data = ct.includes('json') ? await r.json() : await r.text();
  if (!r.ok) throw new Error((data && data.error) || r.statusText);
  return data;
}
function toast(msg, err) {
  let t = document.getElementById('toast');
  if (!t) { t = h('div', { id: 'toast' }); document.body.append(t); }
  const n = h('div', { class: 'toast' + (err ? ' err' : '') }, msg);
  t.append(n); setTimeout(() => n.remove(), 4000);
}
const fmtBytes = n => { if (!n) return '0 B'; const u = ['B','KB','MB','GB','TB']; const i = Math.min(4, Math.floor(Math.log(n) / Math.log(1024))); return (n / 1024 ** i).toFixed(i ? 1 : 0) + ' ' + u[i]; };
const fmtDur = s => { s = Math.floor(s); const d = Math.floor(s / 86400), hr = Math.floor(s % 86400 / 3600), m = Math.floor(s % 3600 / 60); return (d ? d + 'd ' : '') + (hr ? hr + 'h ' : '') + m + 'm'; };
const pct = (a, b) => b ? Math.round(a / b * 100) : 0;
// Polling that pauses while its window is hidden and stops when closed.
function poll(win, fn, ms) {
  let stop = false;
  const tick = async () => { if (stop || !win.el.isConnected) return; if (!win.el.classList.contains('min') && !document.hidden) { try { await fn(); } catch (e) {} } setTimeout(tick, ms); };
  tick(); win.onclose.push(() => { stop = true; });
}
