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
    let tab = 'containers', stats = {};
    const body = h('div'), tabs = h('div', { class: 'toolbar' });
    const btn = (t, f, c = '', title = '') => h('button', { class: c, title, onclick: f }, t);
    const viewText = (title, text) => WM.open(title, '📜', lw => { lw.body.append(h('pre', { class: 'log' }, text || '(empty)')); lw.body.scrollTop = 1e9; }, { w: 700, h: 420 });
    const logs = async id => { try { viewText('Logs: ' + id.slice(0, 14), (await api('/api/docker/logs?tail=400&id=' + encodeURIComponent(id))).logs); } catch (e) { toast(e.message, true); } };
    const inspect = async id => { try { viewText('Inspect: ' + id.slice(0, 14), (await api('/api/docker/inspect?id=' + encodeURIComponent(id))).inspect); } catch (e) { toast(e.message, true); } };
    const act = async (id, action) => { try { await api('/api/docker/action', { json: { id, action } }); toast(action + ' ok'); draw(); } catch (e) { toast(e.message, true); } };
    const lines = v => v.split('\n').map(x => x.trim()).filter(Boolean);

    const pull = () => WM.open('Pull image', '⬇️', pw => {
      const img = h('input', { placeholder: 'nginx:latest', style: 'width:100%' }), out = h('pre', { class: 'log' }), go = h('button', { class: 'primary' }, 'Pull');
      go.onclick = async () => { go.disabled = true; out.textContent = 'Pulling… (can take a minute)'; try { out.textContent = (await api('/api/docker/pull', { json: { image: img.value.trim() } })).output; draw(); } catch (e) { out.textContent = e.message; } go.disabled = false; };
      pw.body.append(h('div', { class: 'pad', style: 'display:grid;gap:8px' }, img, go), out);
    }, { w: 520, h: 360 });

    const runWizard = (preset = '') => WM.open('Run container', '🚀', rw => {
      const f = (label, el, hint) => h('label', { style: 'display:grid;gap:4px' }, h('span', { class: 'dim' }, label), el, hint && h('span', { class: 'dim', style: 'font-size:11px' }, hint));
      const image = h('input', { value: preset, placeholder: 'nginx:latest' }), name = h('input', { placeholder: 'optional, e.g. web' });
      const ports = h('textarea', { rows: 2, placeholder: '8080:80' }), env = h('textarea', { rows: 2, placeholder: 'KEY=value' }), vols = h('textarea', { rows: 2, placeholder: '/srv/data:/data' });
      const restart = h('select', {}, ...['no', 'unless-stopped', 'always', 'on-failure'].map(x => h('option', { value: x }, x)));
      const go = h('button', { class: 'primary' }, 'Run');
      go.onclick = async () => {
        go.disabled = true;
        try { const d = await api('/api/docker/run', { json: { image: image.value.trim(), name: name.value.trim(), restart: restart.value, ports: lines(ports.value), env: lines(env.value), volumes: lines(vols.value) } }); toast('Started ' + d.id.slice(0, 12)); WM.close(rw); tab = 'containers'; draw(); }
        catch (e) { toast(e.message, true); }
        go.disabled = false;
      };
      rw.body.append(h('div', { class: 'pad', style: 'display:grid;gap:10px' }, f('Image', image), f('Name', name), f('Ports (one per line)', ports, 'host:container, e.g. 8080:80 or 127.0.0.1:5432:5432'), f('Environment (one per line)', env), f('Volumes (one per line)', vols, 'host-path-or-volume:/container/path[:ro]'), f('Restart policy', restart), go));
    }, { w: 460, h: 560 });

    const table = (heads, rows) => h('table', {}, h('thead', {}, h('tr', {}, heads.map(x => h('th', {}, x)))), h('tbody', {}, ...rows));
    const draw = async () => {
      tabs.replaceChildren(...['containers', 'images', 'volumes', 'networks'].map(t => h('button', { class: t === tab ? 'primary' : '', onclick: () => { tab = t; draw(); } }, t)),
        h('span', { style: 'flex:1' }), btn('🚀 Run', () => runWizard()), btn('⬇ Pull', pull), btn('⟳', () => draw()));
      try {
        if (tab === 'containers') {
          const cs = await api('/api/docker/containers');
          body.replaceChildren(table(['Name', 'Image', 'Status', 'CPU', 'Mem', 'Ports', ''], cs.map(c => {
            const up = /^Up/.test(c.Status), id = c.ID, st = stats[c.Names] || {};
            return h('tr', {}, h('td', {}, h('span', { class: 'dot ' + (up ? (/unhealthy/.test(c.Status) ? 'warn' : 'ok') : 'bad') }), c.Names), h('td', { class: 'dim' }, c.Image), h('td', {}, c.Status),
              h('td', { class: 'dim' }, st.CPUPerc || ''), h('td', { class: 'dim' }, (st.MemUsage || '').split('/')[0]), h('td', { class: 'dim' }, c.Ports),
              h('td', {}, ...(up ? [btn('■', () => act(id, 'stop'), '', 'Stop'), btn('↻', () => act(id, 'restart'), '', 'Restart')] : [btn('▶', () => act(id, 'start'), '', 'Start')]),
                btn('📜', () => logs(id), '', 'Logs'), btn('🔍', () => inspect(id), '', 'Inspect'), btn('🗑', () => confirm('Remove container ' + c.Names + '? (force)') && act(id, 'remove'), 'danger', 'Remove')));
          })));
        } else if (tab === 'images') {
          const is = await api('/api/docker/images');
          body.replaceChildren(table(['Repository', 'Tag', 'Size', 'Created', ''], is.map(i => h('tr', {}, h('td', {}, i.Repository), h('td', {}, i.Tag), h('td', {}, i.Size), h('td', { class: 'dim' }, i.CreatedSince),
            h('td', {}, btn('🚀', () => runWizard(i.Tag && i.Tag !== '<none>' ? i.Repository + ':' + i.Tag : i.ID), '', 'Run'),
              btn('🗑', async () => { if (!confirm('Delete image ' + i.Repository + ':' + i.Tag + '?')) return; try { await api('/api/docker/rmi', { json: { id: i.ID } }); draw(); } catch (e) { toast(e.message, true); } }, 'danger', 'Delete'))))));
        } else if (tab === 'volumes') {
          const vs = await api('/api/docker/volumes');
          body.replaceChildren(table(['Name', 'Driver'], vs.map(v => h('tr', {}, h('td', {}, v.Name), h('td', { class: 'dim' }, v.Driver)))));
        } else {
          const ns = await api('/api/docker/networks');
          body.replaceChildren(table(['Name', 'Driver', 'Scope'], ns.map(n => h('tr', {}, h('td', {}, n.Name), h('td', { class: 'dim' }, n.Driver), h('td', { class: 'dim' }, n.Scope)))));
        }
      } catch (e) { body.replaceChildren(h('div', { class: 'pad bad' }, e.message)); }
    };
    // Stats are slow to collect (docker samples ~2s), so fetch separately and fold into the next redraw.
    const refreshStats = async () => { try { const s = await api('/api/docker/stats'); stats = Object.fromEntries(s.map(x => [x.Name, x])); } catch (e) {} };
    w.body.append(tabs, body); draw(); refreshStats().then(draw);
    poll(w, async () => { if (tab === 'containers') { await refreshStats(); await draw(); } }, 8000);
  }, { w: 920, h: 500 });
} };

// ---------- PM2 ----------
Apps.pm2 = { name: 'PM2', icon: '⚙️', open() {
  WM.open('PM2', '⚙️', w => {
    const body = h('div');
    const btn = (t, f, c = '', title = '') => h('button', { class: c, title, onclick: f }, t);
    const viewText = (title, text) => WM.open(title, '📜', lw => { lw.body.append(h('pre', { class: 'log' }, text || '(empty)')); lw.body.scrollTop = 1e9; }, { w: 700, h: 420 });
    const act = async (name, action) => { try { await api('/api/pm2/action', { json: { name, action } }); toast(action + ' ' + name); draw(); } catch (e) { toast(e.message, true); } };
    const logs = async n => { try { viewText('Logs: ' + n, (await api('/api/pm2/logs?tail=400&name=' + encodeURIComponent(n))).logs); } catch (e) { toast(e.message, true); } };
    const describe = async n => { try { viewText('Describe: ' + n, (await api('/api/pm2/describe?name=' + encodeURIComponent(n))).describe); } catch (e) { toast(e.message, true); } };
    const simple = async (url, msg) => { try { await api(url, { json: {} }); toast(msg); draw(); } catch (e) { toast(e.message, true); } };

    const wizard = () => WM.open('New PM2 process', '🚀', nw => {
      const f = (label, el, hint) => h('label', { style: 'display:grid;gap:4px' }, h('span', { class: 'dim' }, label), el, hint && h('span', { class: 'dim', style: 'font-size:11px' }, hint));
      const script = h('input', { placeholder: 'npm   or   /srv/app/server.js   or   python3' }), args = h('input', { placeholder: 'start   or   -m http.server 9000' });
      const name = h('input', { placeholder: 'optional, e.g. my-api' }), cwd = h('input', { placeholder: 'optional, e.g. /srv/app' });
      const go = h('button', { class: 'primary' }, 'Start');
      go.onclick = async () => {
        go.disabled = true;
        try { await api('/api/pm2/start', { json: { script: script.value.trim(), args: args.value.trim(), name: name.value.trim(), cwd: cwd.value.trim() } }); toast('Started'); WM.close(nw); draw(); }
        catch (e) { toast(e.message, true); }
        go.disabled = false;
      };
      nw.body.append(h('div', { class: 'pad', style: 'display:grid;gap:10px' }, f('Command or script', script, 'A program or file, no shell syntax (no pipes or &&).'), f('Arguments', args, 'Split on spaces.'), f('Name', name), f('Working directory', cwd), go));
    }, { w: 460, h: 420 });

    const draw = async () => {
      try {
        const ps = await api('/api/pm2/list');
        body.replaceChildren(ps.length ? h('table', {}, h('thead', {}, h('tr', {}, ['Name', 'Status', 'CPU', 'Memory', 'Restarts', 'Uptime', ''].map(x => h('th', {}, x)))), h('tbody', {}, ...ps.map(p => {
          const on = p.status === 'online';
          return h('tr', {}, h('td', {}, p.name), h('td', {}, h('span', { class: 'dot ' + (on ? 'ok' : p.status === 'errored' ? 'bad' : 'warn') }), p.status), h('td', {}, p.cpu + '%'), h('td', {}, fmtBytes(p.mem)), h('td', {}, p.restarts), h('td', { class: 'dim' }, on && p.uptime ? fmtDur((Date.now() - p.uptime) / 1000) : '-'),
            h('td', {}, ...(on ? [btn('■', () => act(p.name, 'stop'), '', 'Stop')] : [btn('▶', () => act(p.name, 'start'), '', 'Start')]), btn('↻', () => act(p.name, 'restart'), '', 'Restart'),
              btn('📜', () => logs(p.name), '', 'Logs'), btn('🔍', () => describe(p.name), '', 'Describe'), btn('🗑', () => confirm('Delete ' + p.name + ' from PM2?') && act(p.name, 'delete'), 'danger', 'Delete')));
        }))) : h('div', { class: 'pad dim' }, 'No PM2 processes yet. Use “New” to start one.'));
      } catch (e) { body.replaceChildren(h('div', { class: 'pad bad' }, e.message)); }
    };
    w.body.append(h('div', { class: 'toolbar' }, btn('➕ New', wizard), btn('💾 Save', () => simple('/api/pm2/save', 'Saved: processes will restore on reboot'), '', 'Persist the process list across reboots'), btn('🧹 Flush logs', () => simple('/api/pm2/flush', 'Logs flushed')), h('span', { style: 'flex:1' }), btn('⟳', draw)), body);
    draw(); poll(w, draw, 5000);
  }, { w: 860, h: 460 });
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
