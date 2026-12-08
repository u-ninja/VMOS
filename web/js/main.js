'use strict';
function applyPrefs() {
  let t = 'dark', a = '#6366f1';
  try { t = localStorage.getItem('theme') || t; a = localStorage.getItem('accent') || a; } catch (e) {}
  document.documentElement.dataset.theme = t; document.documentElement.style.setProperty('--accent', /^#[0-9a-f]{6}$/i.test(a) ? a : '#6366f1');
}
applyPrefs();

async function boot() {
  const s = await fetch('/api/session').then(r => r.json()).catch(() => ({}));
  if (!s.authenticated) {
    const L = document.getElementById('login'); L.hidden = false;
    const pw = document.getElementById('pw'), err = document.getElementById('loginErr');
    document.getElementById('loginForm').onsubmit = async e => {
      e.preventDefault(); err.textContent = '';
      try { await api('/api/login', { json: { password: pw.value } }); location.reload(); } catch (ex) { err.textContent = ex.message; pw.select(); }
    };
    return;
  }
  document.getElementById('desktop').hidden = false;
  let avail = { docker: false, pm2: false };
  try { avail = await api('/api/apps'); } catch (e) {}
  const list = ['terminal', 'files', 'editor', 'monitor', ...(avail.docker ? ['docker'] : []), ...(avail.pm2 ? ['pm2'] : []), 'settings'];
  const icons = document.getElementById('icons'), menu = document.getElementById('startMenu');
  for (const k of list) {
    const a = Apps[k];
    icons.append(h('button', { class: 'icon', ondblclick: () => a.open(), onclick: e => innerWidth < 700 && a.open() }, h('span', { class: 'g' }, a.icon), h('span', { class: 'n' }, a.name)));
    menu.append(h('button', { onclick: () => { menu.hidden = true; a.open(); } }, h('span', {}, a.icon), a.name));
  }
  document.getElementById('startBtn').onclick = e => { e.stopPropagation(); menu.hidden = !menu.hidden; };
  document.addEventListener('pointerdown', e => { if (!menu.contains(e.target)) menu.hidden = true; });

  const clock = document.getElementById('clock'), tray = document.getElementById('trayStats');
  setInterval(() => clock.textContent = new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }), 1000);
  const upd = async () => { if (document.hidden) return; try { const s = await api('/api/sys/stats'); tray.textContent = `CPU ${s.cpu.toFixed(0)}% · RAM ${pct(s.memUsed, s.memTotal)}% · ${s.hostname}`; } catch (e) {} };
  upd(); setInterval(upd, 3000);
  Apps.terminal.open();
}
boot();
