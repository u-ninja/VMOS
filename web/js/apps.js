'use strict';
const Apps = {};

// ---------- Terminal ----------
Apps.terminal = { name: 'Terminal', icon: '⌨️', open() {
  WM.open('Terminal', '⌨️', w => {
    const box = h('div', { class: 'term' }); w.body.style.overflow = 'hidden'; w.body.append(box);
    const t = new Terminal({ fontFamily: 'ui-monospace,Menlo,Consolas,monospace', fontSize: 14, cursorBlink: true, scrollback: 5000, theme: { background: '#0b0d17' } });
    const fit = new FitAddon.FitAddon(); t.loadAddon(fit); t.open(box);
    const ws = new WebSocket((location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/ws/term');
    ws.binaryType = 'arraybuffer';
    const enc = new TextEncoder();
    const sendSize = () => { try { fit.fit(); } catch (e) {} if (ws.readyState === 1) ws.send(JSON.stringify({ type: 'resize', cols: t.cols, rows: t.rows })); };
    ws.onopen = () => { sendSize(); t.focus(); };
    ws.onmessage = e => t.write(new Uint8Array(e.data));
    ws.onclose = () => t.write('\r\n\x1b[31m[session closed]\x1b[0m\r\n');
    t.onData(d => ws.readyState === 1 && ws.send(enc.encode(d)));
    w.onresize = sendSize; new ResizeObserver(sendSize).observe(box);
    w.el.addEventListener('pointerdown', () => t.focus());
    w.onclose.push(() => { ws.close(); t.dispose(); });
  }, { w: 780, h: 480 });
} };

// ---------- Editor ----------
Apps.editor = { name: 'Editor', icon: '📝', open(path) {
  WM.open(path ? path.split('/').pop() : 'Editor', '📝', w => {
    let cur = path || '';
    const ta = h('textarea', { class: 'editor', spellcheck: 'false' });
    const pin = h('input', { value: cur, placeholder: '/path/to/file' });
    const save = async () => {
      if (!pin.value) return toast('Enter a path', true);
      try { await api('/api/fs/write?path=' + encodeURIComponent(pin.value), { method: 'PUT', body: ta.value }); cur = pin.value; w.setTitle(cur.split('/').pop()); toast('Saved ' + cur); } catch (e) { toast(e.message, true); }
    };
    ta.addEventListener('keydown', e => {
      if ((e.ctrlKey || e.metaKey) && e.key === 's') { e.preventDefault(); save(); }
      if (e.key === 'Tab') { e.preventDefault(); document.execCommand('insertText', false, '\t'); }
    });
    w.body.style.overflow = 'hidden'; w.body.style.display = 'flex'; w.body.style.flexDirection = 'column';
    w.body.append(h('div', { class: 'toolbar' }, pin, h('button', { class: 'primary', onclick: save }, 'Save')), ta); ta.style.flex = '1';
    if (path) api('/api/fs/read?path=' + encodeURIComponent(path)).then(d => ta.value = d.content).catch(e => toast(e.message, true));
  }, { w: 720, h: 520 });
} };

// ---------- Files ----------
Apps.files = { name: 'Files', icon: '📁', open(start) {
  WM.open('Files', '📁', w => {
    let dir = start || '', sel = null, entries = [];
    const pathIn = h('input', { value: '' }), tb = h('tbody'), file = h('input', { type: 'file', multiple: true, hidden: true });
    const join = (d, n) => (d === '/' ? '' : d) + '/' + n;
    const go = async p => {
      try { const d = await api('/api/fs/list?path=' + encodeURIComponent(p ?? dir)); dir = d.path; entries = d.entries; pathIn.value = dir; sel = null; render(); } catch (e) { toast(e.message, true); }
    };
    const act = async (url, body, msg) => { try { await api(url, { json: body }); msg && toast(msg); go(); } catch (e) { toast(e.message, true); } };
    const openEntry = en => en.dir ? go(join(dir, en.name)) : Apps.editor.open(join(dir, en.name));
    const render = () => {
      tb.replaceChildren(...(dir !== '/' ? [h('tr', { ondblclick: () => go(dir.replace(/\/[^/]*$/, '') || '/') }, h('td', {}, '⬆️ ..'), h('td'), h('td'))] : []),
        ...entries.map(en => { const tr = h('tr', { onclick: () => { sel = en; [...tb.children].forEach(c => c.classList.remove('sel')); tr.classList.add('sel'); }, ondblclick: () => openEntry(en) },
          h('td', {}, (en.dir ? '📁 ' : '📄 ') + en.name), h('td', { class: 'dim' }, en.dir ? '' : fmtBytes(en.size)), h('td', { class: 'dim' }, new Date(en.mtime * 1000).toLocaleString())); return tr; }));
    };
    const need = f => () => sel ? f(sel) : toast('Select an item first', true);
    file.onchange = async () => {
      const fd = new FormData(); for (const f of file.files) fd.append('f', f, f.name);
      try { await api('/api/fs/upload?path=' + encodeURIComponent(dir), { method: 'POST', body: fd }); toast('Uploaded'); go(); } catch (e) { toast(e.message, true); }
      file.value = '';
    };
    pathIn.addEventListener('keydown', e => e.key === 'Enter' && go(pathIn.value));
    w.body.append(h('div', { class: 'toolbar' },
      h('button', { onclick: () => go(dir.replace(/\/[^/]*$/, '') || '/') }, '⬆️'), h('button', { onclick: () => go('') }, '🏠'), pathIn,
      h('button', { onclick: () => { const n = prompt('Folder name'); n && act('/api/fs/mkdir', { path: join(dir, n) }); } }, '＋📁'),
      h('button', { onclick: () => { const n = prompt('File name'); n && act('/api/fs/touch', { path: join(dir, n) }).then(() => Apps.editor.open(join(dir, n))); } }, '＋📄'),
      h('button', { onclick: () => file.click() }, '⬆ Upload'),
      h('button', { onclick: need(en => en.dir ? toast('Pick a file', true) : location.assign('/api/fs/download?path=' + encodeURIComponent(join(dir, en.name)))) }, '⬇'),
      h('button', { onclick: need(en => { const n = prompt('Rename to', en.name); n && n !== en.name && act('/api/fs/rename', { from: join(dir, en.name), to: join(dir, n) }); }) }, '✏️'),
      h('button', { class: 'danger', onclick: need(en => confirm('Delete ' + en.name + '?') && act('/api/fs/delete', { path: join(dir, en.name) }, 'Deleted')) }, '🗑'), file),
      h('table', {}, h('thead', {}, h('tr', {}, h('th', {}, 'Name'), h('th', {}, 'Size'), h('th', {}, 'Modified'))), tb));
    go();
  }, { w: 780, h: 500 });
} };

// ---------- Monitor ----------
Apps.monitor = { name: 'Monitor', icon: '📊', open() {
  WM.open('System Monitor', '📊', w => {
    const info = h('div', { class: 'grid pad' }), tb = h('tbody'); let sortBy = 'cpu';
    const card = (title, big, sub, p) => h('div', { class: 'card' }, h('div', { class: 'dim' }, title), h('div', { class: 'big' }, big), h('div', { class: 'dim' }, sub), p != null && h('div', { class: 'bar' }, h('i', { style: `width:${Math.min(100, p)}%` })));
    const kill = async (p, sig) => { try { await api('/api/sys/kill', { json: { pid: p.pid, signal: sig } }); toast(`Sent ${sig} to ${p.name}`); } catch (e) { toast(e.message, true); } };
    w.body.append(info, h('table', {}, h('thead', {}, h('tr', {}, ['PID', 'Name', 'User', 'CPU %', 'Memory', ''].map(x => h('th', {}, x)))), tb));
    poll(w, async () => {
      const s = await api('/api/sys/stats');
      info.replaceChildren(card('CPU', s.cpu.toFixed(0) + '%', s.cores + ' cores · load ' + s.load.join(' '), s.cpu),
        card('Memory', pct(s.memUsed, s.memTotal) + '%', fmtBytes(s.memUsed) + ' / ' + fmtBytes(s.memTotal), pct(s.memUsed, s.memTotal)),
        ...s.disks.map(d => card('Disk ' + d.mount, pct(d.used, d.total) + '%', fmtBytes(d.used) + ' / ' + fmtBytes(d.total), pct(d.used, d.total))),
        card('System', s.hostname, s.os + ' · ' + s.kernel + ' · up ' + fmtDur(s.uptime)));
      const ps = await api('/api/sys/procs');
      tb.replaceChildren(...ps.slice(0, 80).map(p => h('tr', {}, h('td', { class: 'dim' }, p.pid), h('td', {}, p.name), h('td', { class: 'dim' }, p.user), h('td', {}, p.cpu.toFixed(1)), h('td', {}, fmtBytes(p.rss)),
        h('td', {}, h('button', { onclick: () => confirm(`Terminate ${p.name} (${p.pid})?`) && kill(p, 'TERM') }, '✕')))));
    }, 2000);
  }, { w: 760, h: 560 });
} };

// ---------- Docker ----------
Apps.docker = { name: 'Docker', icon: '🐳', open() {
  WM.open('Docker', '🐳', w => {
    let tab = 'containers';
    const body = h('div'), tabs = h('div', { class: 'toolbar' });
    const logs = async (id) => { try { const d = await api('/api/docker/logs?tail=300&id=' + encodeURIComponent(id)); WM.open('Logs: ' + id.slice(0, 20), '📜', lw => { lw.body.append(h('pre', { class: 'log' }, d.logs || '(empty)')); lw.body.scrollTop = 1e9; }, { w: 700, h: 420 }); } catch (e) { toast(e.message, true); } };
    const act = async (id, action) => { try { await api('/api/docker/action', { json: { id, action } }); toast(action + ' ok'); draw(); } catch (e) { toast(e.message, true); } };
    const btn = (t, f, c = '') => h('button', { class: c, onclick: f }, t);
    const draw = async () => {
      tabs.replaceChildren(...['containers', 'images'].map(t => h('button', { class: t === tab ? 'primary' : '', onclick: () => { tab = t; draw(); } }, t)), btn('⟳', () => draw()));
      try {
        if (tab === 'containers') {
          const cs = await api('/api/docker/containers');
          body.replaceChildren(h('table', {}, h('thead', {}, h('tr', {}, ['Name', 'Image', 'Status', 'Ports', ''].map(x => h('th', {}, x)))), h('tbody', {}, ...cs.map(c => {
            const up = /^Up/.test(c.Status), id = c.ID;
            return h('tr', {}, h('td', {}, h('span', { class: 'dot ' + (up ? 'ok' : 'bad') }), c.Names), h('td', { class: 'dim' }, c.Image), h('td', {}, c.Status), h('td', { class: 'dim' }, c.Ports),
              h('td', {}, ...(up ? [btn('■', () => act(id, 'stop')), btn('↻', () => act(id, 'restart'))] : [btn('▶', () => act(id, 'start'))]), btn('📜', () => logs(id)), btn('🗑', () => confirm('Remove ' + c.Names + '?') && act(id, 'remove'), 'danger')));
          }))));
        } else {
          const is = await api('/api/docker/images');
          body.replaceChildren(h('table', {}, h('thead', {}, h('tr', {}, ['Repository', 'Tag', 'Size', 'Created'].map(x => h('th', {}, x)))), h('tbody', {}, ...is.map(i => h('tr', {}, h('td', {}, i.Repository), h('td', {}, i.Tag), h('td', {}, i.Size), h('td', { class: 'dim' }, i.CreatedSince))))));
        }
      } catch (e) { body.replaceChildren(h('div', { class: 'pad bad' }, e.message)); }
    };
    w.body.append(tabs, body); draw(); poll(w, () => tab === 'containers' && draw(), 5000);
  }, { w: 860, h: 480 });
} };

// ---------- PM2 ----------
Apps.pm2 = { name: 'PM2', icon: '⚙️', open() {
  WM.open('PM2', '⚙️', w => {
    const body = h('div');
    const act = async (name, action) => { try { await api('/api/pm2/action', { json: { name, action } }); toast(action + ' ' + name); draw(); } catch (e) { toast(e.message, true); } };
    const logs = async n => { try { const d = await api('/api/pm2/logs?tail=300&name=' + encodeURIComponent(n)); WM.open('Logs: ' + n, '📜', lw => { lw.body.append(h('pre', { class: 'log' }, d.logs || '(empty)')); lw.body.scrollTop = 1e9; }, { w: 700, h: 420 }); } catch (e) { toast(e.message, true); } };
    const btn = (t, f, c = '') => h('button', { class: c, onclick: f }, t);
    const draw = async () => {
      try {
        const ps = await api('/api/pm2/list');
        body.replaceChildren(ps.length ? h('table', {}, h('thead', {}, h('tr', {}, ['Name', 'Status', 'CPU', 'Memory', 'Restarts', 'Uptime', ''].map(x => h('th', {}, x)))), h('tbody', {}, ...ps.map(p => {
          const on = p.status === 'online';
          return h('tr', {}, h('td', {}, p.name), h('td', {}, h('span', { class: 'dot ' + (on ? 'ok' : 'bad') }), p.status), h('td', {}, p.cpu + '%'), h('td', {}, fmtBytes(p.mem)), h('td', {}, p.restarts), h('td', { class: 'dim' }, on && p.uptime ? fmtDur((Date.now() - p.uptime) / 1000) : '-'),
            h('td', {}, ...(on ? [btn('■', () => act(p.name, 'stop'))] : [btn('▶', () => act(p.name, 'start'))]), btn('↻', () => act(p.name, 'restart')), btn('📜', () => logs(p.name)), btn('🗑', () => confirm('Delete ' + p.name + ' from PM2?') && act(p.name, 'delete'), 'danger')));
        }))) : h('div', { class: 'pad dim' }, 'No PM2 processes.'));
      } catch (e) { body.replaceChildren(h('div', { class: 'pad bad' }, e.message)); }
    };
    w.body.append(h('div', { class: 'toolbar' }, btn('⟳', draw)), body); draw(); poll(w, draw, 5000);
  }, { w: 800, h: 440 });
} };

// ---------- Settings ----------
Apps.settings = { name: 'Settings', icon: '🎛️', open() {
  WM.open('Settings', '🎛️', w => {
    const set = (k, v) => { try { localStorage.setItem(k, v); } catch (e) {} applyPrefs(); };
    const get = (k, d) => { try { return localStorage.getItem(k) || d; } catch (e) { return d; } };
    const sw = ['#6366f1', '#06b6d4', '#10b981', '#f59e0b', '#ef4444', '#ec4899'];
    w.body.append(h('div', { class: 'pad', style: 'display:grid;gap:14px' },
      h('div', {}, h('div', { class: 'dim' }, 'Theme'), h('select', { onchange: e => set('theme', e.target.value) }, ...['dark', 'light'].map(t => h('option', { value: t, selected: get('theme', 'dark') === t }, t)))),
      h('div', {}, h('div', { class: 'dim' }, 'Accent color'), h('div', { style: 'display:flex;gap:8px;margin-top:6px' }, ...sw.map(c => h('button', { style: `background:${c};width:28px;height:28px;border-radius:50%`, onclick: () => set('accent', c) })))),
      h('div', {}, h('button', { onclick: async () => { await api('/api/logout', { json: {} }); location.reload(); } }, 'Sign out'))));
  }, { w: 360, h: 280 });
} };
