'use strict';
// Minimal window manager: drag, resize, maximize, minimize, z-order, taskbar.
const WM = (() => {
  const layer = () => document.getElementById('windows');
  const tasks = () => document.getElementById('tasks');
  let z = 10, wins = [], n = 0;

  function focus(w) {
    wins.forEach(x => { x.el.classList.toggle('focus', x === w); x.task.classList.toggle('active', x === w); });
    w.el.style.zIndex = ++z;
  }
  function open(title, icon, build, opts = {}) {
    const mobile = innerWidth < 700;
    const W = Math.min(opts.w || 760, innerWidth - 20), H = Math.min(opts.h || 500, innerHeight - 80);
    const off = (n++ % 8) * 28;
    const body = h('div', { class: 'wb' });
    const titleEl = h('span', { class: 't' }, title);
    const btnMin = h('button', { title: 'Minimize' }, '–'), btnMax = h('button', { title: 'Maximize' }, '□'), btnX = h('button', { title: 'Close', class: 'danger' }, '×');
    const bar = h('div', { class: 'wt' }, h('span', {}, icon), titleEl, btnMin, btnMax, btnX);
    const rz = h('div', { class: 'rz' });
    const el = h('div', { class: 'win', style: `left:${Math.max(0, 60 + off)}px;top:${20 + off}px;width:${W}px;height:${H}px` }, bar, body, rz);
    const task = h('button', { class: 'task' }, icon + ' ' + title);
    const w = { el, body, task, onclose: [], setTitle(t) { titleEl.textContent = t; task.textContent = icon + ' ' + t; } };
    layer().append(el); tasks().append(task); wins.push(w); focus(w);

    const toggleMin = () => { el.classList.toggle('min'); if (!el.classList.contains('min')) focus(w); };
    btnMin.onclick = toggleMin;
    btnMax.onclick = () => { el.classList.toggle('max'); w.onresize && w.onresize(); };
    btnX.onclick = () => close(w);
    task.onclick = () => (el.classList.contains('min') || !el.classList.contains('focus')) ? (el.classList.remove('min'), focus(w)) : toggleMin();
    el.addEventListener('pointerdown', () => focus(w), true);
    bar.addEventListener('dblclick', e => { if (e.target === bar || e.target === titleEl) btnMax.onclick(); });

    const drag = (handle, move) => handle.addEventListener('pointerdown', e => {
      if (e.target.tagName === 'BUTTON' || mobile || el.classList.contains('max')) return;
      e.preventDefault(); handle.setPointerCapture(e.pointerId);
      const sx = e.clientX, sy = e.clientY, r = { l: el.offsetLeft, t: el.offsetTop, w: el.offsetWidth, h: el.offsetHeight };
      const mv = ev => move(r, ev.clientX - sx, ev.clientY - sy);
      const up = () => { handle.removeEventListener('pointermove', mv); handle.removeEventListener('pointerup', up); w.onresize && w.onresize(); };
      handle.addEventListener('pointermove', mv); handle.addEventListener('pointerup', up);
    });
    drag(bar, (r, dx, dy) => { el.style.left = r.l + dx + 'px'; el.style.top = Math.max(0, r.t + dy) + 'px'; });
    drag(rz, (r, dx, dy) => { el.style.width = Math.max(280, r.w + dx) + 'px'; el.style.height = Math.max(160, r.h + dy) + 'px'; w.onresize && w.onresize(); });

    build(w);
    return w;
  }
  function close(w) {
    w.onclose.forEach(f => { try { f(); } catch (e) {} });
    w.el.remove(); w.task.remove(); wins = wins.filter(x => x !== w);
    if (wins.length) focus(wins[wins.length - 1]);
  }
  return { open, close, focus };
})();
