(() => {
  'use strict';
  const body = document.body;
  const apiClient = window.RMAPI || null;
  const base = apiClient ? apiClient.apiBase : (body.dataset.base || '');
  const appBase = apiClient ? apiClient.appBase : base;
  const $ = (id) => document.getElementById(id);
  const state = {
    sources: [], targets: [], items: [], dirs: [], source: localStorage.getItem('rm.source') || '',
    dir: '', q: '', filter: '', sort: 'name', order: 'asc', page: 1, pageSize: 200, total: 0,
    current: null, checked: new Set(), lastProgressSent: 0, scanning: false, orgMetaTimer: null, selectMode: false, lastCheckedId: null, focusIdx: -1,
  };
  const prefs = JSON.parse(localStorage.getItem('rm.prefs') || '{}');
  if (prefs.sort) { state.sort = prefs.sort; state.order = prefs.order || 'asc'; }

  function el(tag, attrs = {}, children = []) {
    const n = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs || {})) {
      if (k === 'text') n.textContent = v;
      else if (k === 'class') n.className = v;
      else if (k === 'checked' || k === 'disabled' || k === 'selected' || k === 'hidden') n[k] = !!v;
      else if (k.startsWith('on') && typeof v === 'function') n.addEventListener(k.slice(2), v);
      else if (v !== undefined && v !== null) n.setAttribute(k, String(v));
    }
    for (const c of (Array.isArray(children) ? children : [children])) {
      if (c === null || c === undefined) continue;
      n.appendChild(typeof c === 'string' ? document.createTextNode(c) : c);
    }
    return n;
  }
  function clear(n) { while (n && n.firstChild) n.removeChild(n.firstChild); return n; }
  let toastTimer = null;
  function toast(msg, bad = false) {
    const t = $('toast'); if (!t) return;
    t.textContent = msg; t.hidden = false; t.style.borderColor = bad ? 'var(--danger)' : '';
    clearTimeout(toastTimer); toastTimer = setTimeout(() => { t.hidden = true; }, 3500);
  }
  async function api(path, opts = {}) {
    if (apiClient) return apiClient.request(path, opts);
    const o = Object.assign({ credentials: 'same-origin' }, opts);
    o.headers = Object.assign({ Accept: 'application/json' }, opts && opts.headers ? opts.headers : {});
    if (o.body && typeof o.body !== 'string') { o.headers['Content-Type'] = 'application/json'; o.body = JSON.stringify(o.body); }
    const r = await fetch(base + path, o);
    const text = await r.text().catch(() => '');
    let data = null, parsed = false;
    try { data = JSON.parse(text); parsed = data !== null && typeof data === 'object'; } catch { parsed = false; }
    if (r.status === 401 && parsed && data.error === 'unauthorized') {
      if (!location.pathname.endsWith('/login')) location.pathname = appBase + '/login';
      throw new Error('请先登录');
    }
    if (!r.ok) {
      const msg = parsed && data.error ? data.error : (r.status === 401 || r.redirected ? '网关登录已过期，请刷新页面重新登录' : 'HTTP ' + r.status);
      const err = new Error(msg); err.data = parsed ? data : {}; err.status = r.status; throw err;
    }
    if (r.redirected || !parsed) throw new Error('接口返回了非 JSON 内容（可能网关会话已过期），请刷新页面重试');
    return data;
  }
  function fmtSize(n) { if (!n) return '0 B'; const u = ['B', 'KB', 'MB', 'GB', 'TB']; let i = 0; while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; } return n.toFixed(i ? 1 : 0) + ' ' + u[i]; }
  function fmtTime(sec) { sec = Math.floor(sec || 0); return String(Math.floor(sec / 60)).padStart(2, '0') + ':' + String(sec % 60).padStart(2, '0'); }
  function deriveTitle(name) {
    const stem = name.replace(/\.[^.]+$/, '').trim();
    let s = stem.replace(/^-?\d+_\d+_(?:\d+_?)?/, '').trim();
    const short = s.replace(/\s*\(\d+\)$/, '').trim();
    return short || s || stem || '未命名';
  }
  function defaultTag(rel) { const p = rel.split('/'); return p.length > 1 ? p[p.length - 2] : '未分类'; }
  function savePrefs() {
    localStorage.setItem('rm.prefs', JSON.stringify({ sort: state.sort, order: state.order }));
    localStorage.setItem('rm.source', state.source);
  }

  let serverTheme = body.dataset.theme || 'auto';
  function applyTheme() {
    const pref = localStorage.getItem('rm.theme') || serverTheme || 'auto';
    const dark = pref === 'dark' || (pref === 'auto' && matchMedia('(prefers-color-scheme: dark)').matches);
    body.classList.toggle('dark', dark);
    if ($('theme-btn')) $('theme-btn').textContent = dark ? '☀️' : '🌙';
  }
  if ($('theme-btn')) $('theme-btn').onclick = () => {
    body.classList.toggle('dark');
    localStorage.setItem('rm.theme', body.classList.contains('dark') ? 'dark' : 'light');
    applyTheme();
  };
  applyTheme();
  if (!localStorage.getItem('rm.theme') && !location.pathname.endsWith('/login')) {
    api('/api/auth/me').then(me => {
      if (me && me.ui_theme) { serverTheme = me.ui_theme; applyTheme(); }
    }).catch(() => {});
  }

  if ($('logout-btn')) $('logout-btn').onclick = async () => {
    if (apiClient) await apiClient.logout();
    else await api('/api/auth/logout', { method: 'POST' });
    location.pathname = `${appBase}/login`;
  };

  function targetSubdirMap() {
    try { return JSON.parse(localStorage.getItem('rm.targetSubdirs') || '{}') || {}; } catch { return {}; }
  }
  function saveWorkspaceTarget(subdir) {
    const tid = $('org-target') ? $('org-target').value : '';
    const sub = subdir !== undefined ? subdir : ($('org-subdir') ? $('org-subdir').value : '');
    localStorage.setItem('rm.target', tid);
    localStorage.setItem('rm.subdir', sub);
    const map = targetSubdirMap(); map[tid] = sub;
    localStorage.setItem('rm.targetSubdirs', JSON.stringify(map));
  }
  function restoreWorkspaceTargetSubdir() {
    if (!$('org-target') || !$('org-subdir')) return;
    const tid = $('org-target').value, map = targetSubdirMap();
    $('org-subdir').value = Object.prototype.hasOwnProperty.call(map, tid) ? map[tid] : (localStorage.getItem('rm.subdir') || '');
  }

  async function loadSources() {
    const sources = await api('/api/sources');
    state.sources = sources;
    const sel = $('source-select'); clear(sel);
    const enabled = sources.filter(s => s.enabled);
    for (const s of enabled) sel.appendChild(el('option', { value: s.id, text: s.name + ' (' + s.total + ')', selected: s.id === state.source }));
    if (!state.source || !enabled.some(s => s.id === state.source)) state.source = enabled.length ? enabled[0].id : '';
    sel.value = state.source;
    try { state.targets = await api('/api/targets'); } catch { state.targets = []; }
    const tsel = $('org-target');
    if (tsel) {
      clear(tsel);
      for (const t of state.targets) tsel.appendChild(el('option', { value: t.id, text: t.name, selected: t.id === prefs.target }));
      const savedTarget = localStorage.getItem('rm.target');
      if (savedTarget && state.targets.some(t => t.id === savedTarget)) tsel.value = savedTarget;
      restoreWorkspaceTargetSubdir();
    }
  }

  async function loadBrowse(resetPage = false) {
    if (resetPage) state.page = 1;
    const params = new URLSearchParams({ source: state.source, path: state.dir, q: state.q, filter: state.filter, sort: state.sort, dir: state.order, page: String(state.page), page_size: String(state.pageSize) });
    const data = await api('/api/browse?' + params.toString());
    state.items = data.items || [];
    state.dirs = data.dirs || [];
    state.total = data.total || 0;
    renderBreadcrumb(data.breadcrumb || []); renderList(); updateBatchBar();
  }

  function renderBreadcrumb(crumbs) {
    const nav = clear($('breadcrumb'));
    nav.appendChild(el('button', { text: '根目录', onclick: () => goDir('') }));
    let acc = '';
    for (let i = 0; i < crumbs.length; i++) {
      acc = acc ? acc + '/' + crumbs[i].split('/').pop() : crumbs[i];
      const label = crumbs[i].split('/').pop();
      nav.appendChild(el('span', { text: ' / ' }));
      if (i === crumbs.length - 1) nav.appendChild(el('span', { text: label }));
      else nav.appendChild(el('button', { text: label, onclick: () => goDir(crumbs[i]) }));
    }
  }
  function goDir(d) { state.dir = d; state.page = 1; state.checked.clear(); $('search-input').value = ''; state.q = ''; loadBrowse().catch(e => toast(e.message, true)); }

  function starsNode(rating, onRate, big = false) {
    const wrap = el('span', { class: 'stars' + (big ? ' big' : '') });
    for (let i = 1; i <= 5; i++) {
      wrap.appendChild(el('button', {
        type: 'button', class: 'star-btn' + (i <= rating ? ' on' : ''), text: i <= rating ? '★' : '☆', title: i + ' 星',
        onclick: (e) => { e.stopPropagation(); onRate(i === rating ? 0 : i); },
      }));
    }
    return wrap;
  }

  function renderList() {
    const box = clear($('file-list'));
    $('list-summary').textContent = state.items.length + '/' + state.total + ' 个';
    for (const d of state.dirs) {
      const label = d.split('/').pop();
      box.appendChild(el('div', { class: 'file-row dir-row', role: 'listitem', onclick: () => goDir(d) }, [
        el('span', { text: '📁' }), el('div', { class: 'file-main' }, [el('div', { class: 'file-title', text: label })]), el('span', { text: '›', class: 'muted' }),
      ]));
    }
    if (!state.items.length && !state.dirs.length) box.appendChild(el('div', { class: 'empty-stage', text: state.source ? '目录为空' : '尚未配置源路径，请到「设置」添加' }));
    if (state.focusIdx >= state.items.length) state.focusIdx = state.items.length ? state.items.length - 1 : -1;
    let rowIdx = -1;
    for (const item of state.items) {
      rowIdx++;
      const cb = el('input', { type: 'checkbox', 'aria-label': '选择 ' + item.name, checked: state.checked.has(item.id) });
      cb.addEventListener('click', (e) => { e.stopPropagation(); toggleChecked(item, e.shiftKey, cb.checked); });
      const sub = el('div', { class: 'file-sub' }, [
        el('span', { text: fmtSize(item.size) }),
      ]);
      if (item.org_tag) sub.appendChild(el('span', { class: 'tag cat-tag', text: '分类：' + item.org_tag, title: '已保存分类' }));
      if (item.title && item.title !== '未命名' && item.title !== deriveTitle(item.name)) {
        sub.appendChild(el('span', { class: 'tag saved-name-tag', text: '名称：' + item.title, title: '已保存名称' }));
      }
      if (item.duration) sub.appendChild(el('span', { text: fmtTime(item.duration) }));
      const tag = watchedTag(item);
      sub.appendChild(tag);
      if (item.organized) sub.appendChild(el('span', { class: 'tag', text: '已整理' }));
      if (item.status === 'missing') sub.appendChild(el('span', { class: 'tag warn', text: '缺失' }));
      tag.onclick = (e) => { e.stopPropagation(); toggleWatched(item); };
      // Explicit play/pause control: never required, but removes any guesswork about what a click does.
      const playBtn = el('button', { type: 'button', class: 'play-ind', text: '▶', title: '播放此文件', 'aria-label': '播放 ' + item.name });
      playBtn.addEventListener('click', (e) => {
        e.stopPropagation();
        if (isDragGesture(e)) return;
        if (state.current && state.current.id === item.id) togglePlay(); else selectMedia(item, true);
      });
      const kids = [
        cb,
        el('div', { class: 'file-main' }, [el('div', { class: 'file-title', text: item.name, title: item.rel_path }), sub]),
        el('div', { class: 'row-actions' }, [playBtn, starsNode(item.rating, (s) => rateItem(item, s))]),
      ];
      const cls = 'file-row file-item'
        + (state.current && state.current.id === item.id ? ' active' : '')
        + (state.checked.has(item.id) ? ' picked' : '')
        + (state.selectMode && state.focusIdx === rowIdx ? ' kbd-focus' : '');
      const row = el('div', {
        class: cls, role: 'listitem', 'data-id': item.id,
        onclick: (e) => onRowClick(item, e),
        ondblclick: (e) => { e.stopPropagation(); onRowDblClick(item); },
      }, kids);
      box.appendChild(row);
    }
    updateRowPlayState();
    $('prev-page').disabled = state.page <= 1;
    $('next-page').disabled = state.page * state.pageSize >= state.total;
    $('page-info').textContent = state.page + ' 页';
    updateCheckAll();
  }
  function watchedTag(item) {
    if (item.watched) return el('button', { type: 'button', class: 'tag ok', text: '已看' });
    if (item.position > 0) return el('button', { type: 'button', class: 'tag warn', text: '在看' });
    return el('button', { type: 'button', class: 'tag', text: '未看' });
  }
  // Pointer-drag guard: ignore click when the pointer moved while pressing (avoids mis-taps while scrolling).
  let pointerDownAt = null, pointerDownRowId = null;
  document.addEventListener('pointerdown', (e) => {
    pointerDownAt = { x: e.clientX, y: e.clientY };
    const row = e.target && e.target.closest ? e.target.closest('.file-row[data-id]') : null;
    pointerDownRowId = row ? row.dataset.id : null;
  }, true);
  // Rows are re-rendered on state changes; when the pressed row is replaced before mouseup the click is
  // dispatched to an ancestor, so replay it against the row that was actually pressed.
  const listBox = $('file-list');
  if (listBox) listBox.addEventListener('click', (e) => {
    if (e.target.closest && e.target.closest('.file-row[data-id]')) return; // the row handler already ran
    if (e.target.closest && e.target.closest('button, input, select, a')) return;
    const id = pointerDownRowId;
    pointerDownRowId = null;
    if (id == null) return;
    const item = state.items.find(i => String(i.id) === id);
    if (item) onRowClick(item, e);
  });
  function isDragGesture(e) { return !!pointerDownAt && (Math.abs(e.clientX - pointerDownAt.x) > 8 || Math.abs(e.clientY - pointerDownAt.y) > 8); }

  function toggleChecked(item, shift, force) {
    if (!state.selectMode) setSelectMode(true);
    const ids = state.items.map(i => i.id);
    if (shift && state.lastCheckedId != null) {
      const a = ids.indexOf(state.lastCheckedId), b = ids.indexOf(item.id);
      if (a >= 0 && b >= 0) {
        const lo = Math.min(a, b), hi = Math.max(a, b);
        for (let k = lo; k <= hi; k++) state.checked.add(ids[k]);
      }
    } else if (force === undefined ? !state.checked.has(item.id) : force) {
      state.checked.add(item.id);
    } else {
      state.checked.delete(item.id);
    }
    state.lastCheckedId = item.id;
    const fi = state.items.findIndex(i => i.id === item.id);
    if (fi >= 0) state.focusIdx = fi;
    renderList(); updateBatchBar();
  }
  let lastSwitchAt = 0;
  function onRowClick(item, e) {
    if (isDragGesture(e)) return;
    if (state.selectMode) { toggleChecked(item, e.shiftKey); return; }
    // The 2nd click of the double-click that just switched must not pause what the 1st click started.
    if (e.detail > 1 && Date.now() - lastSwitchAt < 600) return;
    if (state.current && state.current.id === item.id) { togglePlay(); return; }
    lastSwitchAt = Date.now();
    selectMedia(item, true); // switching to another video always starts playback
  }
  function onRowDblClick(item) {
    if (state.selectMode) selectMedia(item, true); // in multi-select mode a double-click still plays the file
  }
  function startPlayback() {
    if (!activePlayer || !activePlayer.play) return;
    const p = activePlayer.play();
    if (p && typeof p.catch === 'function') p.catch(() => { updateBigPlay(); updateRowPlayState(); });
  }
  function togglePlay() {
    if (!state.current || !activePlayer) return;
    if (activePlayer.paused) startPlayback(); else activePlayer.pause();
  }
  function updateRowPlayState() {
    const curId = state.current ? String(state.current.id) : '';
    const playing = !!state.current && !!activePlayer && !activePlayer.paused && !activePlayer.ended;
    for (const row of document.querySelectorAll('#file-list .file-row.file-item')) {
      const isCur = !!curId && row.dataset.id === curId;
      row.classList.toggle('playing', isCur && playing);
      const btn = row.querySelector('.play-ind');
      if (btn) { btn.textContent = isCur && playing ? '⏸' : '▶'; btn.title = isCur ? (playing ? '暂停' : '继续播放') : '播放此文件'; }
    }
  }
  // Multi-select keyboard cursor: ↑↓/jk move, Space/Enter toggle, Shift extends the selection.
  function moveFocus(delta, extend) {
    if (!state.items.length) return;
    let idx = state.focusIdx;
    if (idx < 0 || idx >= state.items.length) {
      const cur = state.current ? state.items.findIndex(i => i.id === state.current.id) : -1;
      idx = cur >= 0 ? cur : 0;
    }
    idx = Math.min(state.items.length - 1, Math.max(0, idx + delta));
    state.focusIdx = idx;
    if (extend) {
      const a = state.lastCheckedId != null ? state.items.findIndex(i => i.id === state.lastCheckedId) : -1;
      if (a >= 0) { for (let k = Math.min(a, idx); k <= Math.max(a, idx); k++) state.checked.add(state.items[k].id); }
      else state.checked.add(state.items[idx].id);
      state.lastCheckedId = state.items[idx].id;
    }
    renderList(); updateBatchBar();
    const row = document.querySelector('#file-list .file-row.kbd-focus');
    if (row && row.scrollIntoView) row.scrollIntoView({ block: 'nearest' });
  }
  function toggleFocusRow(shift) { const it = state.items[state.focusIdx]; if (it) toggleChecked(it, shift); }
  function toggleAllPage() {
    const all = state.items.length > 0 && state.items.every(i => state.checked.has(i.id));
    for (const i of state.items) { if (all) state.checked.delete(i.id); else state.checked.add(i.id); }
    renderList(); updateBatchBar();
  }
  function invertSelection() {
    for (const i of state.items) { if (state.checked.has(i.id)) state.checked.delete(i.id); else state.checked.add(i.id); }
    renderList(); updateBatchBar();
  }

  function updateBigPlay() {
    const btn = $('big-play');
    if (!btn) return;
    const v = $('video-player');
    const ready = !!state.current && state.current.kind === 'video' && !v.hidden && v.readyState >= 1 && v.paused && !v.ended;
    btn.hidden = !ready;
  }

  function updateCheckAll() {
    const c = $('check-all'); if (!c) return;
    const n = state.items.filter(i => state.checked.has(i.id)).length;
    c.checked = state.items.length > 0 && n === state.items.length;
    c.indeterminate = n > 0 && n < state.items.length;
  }
  function updateBatchBar() {
    const b = $('batch-bar');
    if (!b) return;
    b.hidden = !state.selectMode;
    if ($('batch-count')) $('batch-count').textContent = '已选 ' + state.checked.size + ' 个';
    if ($('batch-hint')) $('batch-hint').textContent = state.checked.size ? 'Shift+点击 / Shift+↑↓ 可连选一段' : '单击行勾选 · Shift 连选 · ↑↓ 移动 · 空格勾选 · Esc 退出';
    for (const btn of b.querySelectorAll('[data-batch], #batch-organize, #batch-delete, #batch-stars, #batch-tag-apply, #batch-name-apply')) btn.disabled = state.checked.size === 0;
    updateCheckAll();
    updateBatchNamePreview();
  }
  function orderedCheckedIDs() {
    const onPage = state.items.filter(i => state.checked.has(i.id)).map(i => i.id);
    const seen = new Set(onPage);
    return onPage.concat([...state.checked].filter(id => !seen.has(id)));
  }
  function batchNameFor(template, useSeq, idx) {
    let out = template;
    if (out.includes('{nn}')) out = out.replaceAll('{nn}', String(idx).padStart(2, '0'));
    if (out.includes('{n}')) out = out.replaceAll('{n}', String(idx));
    else if (!out.includes('{nn}') && useSeq) out = `${out}-${idx}`;
    return out;
  }
  function computeBatchNames(template, ids) {
    const useSeq = !!($('batch-name-seq') && $('batch-name-seq').checked);
    return ids.map((_, k) => batchNameFor(template, useSeq, k + 1));
  }
  function updateBatchNamePreview() {
    const box = $('batch-name-preview'), inp = $('batch-name-input');
    if (!box || !inp) return;
    const t = inp.value.trim();
    if (!t) { box.textContent = ''; return; }
    const ids = orderedCheckedIDs();
    const names = ids.length ? computeBatchNames(t, ids) : [1, 2, 3].map(i => batchNameFor(t, !!($('batch-name-seq') && $('batch-name-seq').checked), i));
    const sample = names.slice(0, 3).join(' · ');
    box.textContent = (ids.length ? '预览：' : '示例（勾选后应用）：') + sample + (ids.length > 3 ? ` …（共 ${ids.length} 个）` : '');
  }
  async function applyBatchTag() {
    const ids = orderedCheckedIDs();
    const tag = ($('batch-tag-input') ? $('batch-tag-input').value : '').trim();
    if (!ids.length) { toast('请先勾选文件'); return; }
    if (!tag) { toast('请先输入要批量设置的分类'); return; }
    try {
      const r = await api('/api/media/batch', { method: 'POST', body: { ids, action: 'tag', tag } });
      const set = new Set(ids);
      for (const it of state.items) if (set.has(it.id)) it.org_tag = tag;
      if (state.current && set.has(state.current.id) && $('org-tag')) { $('org-tag').value = tag; updatePreview(); }
      renderList();
      toast(`已为 ${r.updated || ids.length} 个文件设置分类「${tag}」`);
    } catch (e) { toast(e.message, true); }
  }
  async function applyBatchName() {
    const ids = orderedCheckedIDs();
    const tpl = ($('batch-name-input') ? $('batch-name-input').value : '').trim();
    if (!ids.length) { toast('请先勾选文件'); return; }
    if (!tpl) { toast('请先输入要批量设置的名字'); return; }
    const names = computeBatchNames(tpl, ids);
    try {
      const r = await api('/api/media/batch', { method: 'POST', body: { ids, action: 'name', names } });
      const byId = new Map(ids.map((id, k) => [id, names[k]]));
      for (const it of state.items) if (byId.has(it.id)) it.title = byId.get(it.id);
      if (state.current && byId.has(state.current.id) && $('org-name')) { $('org-name').value = byId.get(state.current.id); updatePreview(); }
      renderList();
      updateBatchNamePreview();
      toast(`已为 ${r.updated || ids.length} 个文件批量修改名字`);
    } catch (e) { toast(e.message, true); }
  }
  function setSelectMode(on) {
    state.selectMode = !!on;
    if (!state.selectMode) { state.checked.clear(); state.lastCheckedId = null; state.focusIdx = -1; }
    else {
      const cur = state.current ? state.items.findIndex(i => i.id === state.current.id) : -1;
      state.focusIdx = cur >= 0 ? cur : (state.items.length ? 0 : -1);
    }
    const ws = $('workspace'); if (ws) ws.classList.toggle('select-mode', state.selectMode);
    const btn = $('select-mode-btn');
    if (btn) { btn.textContent = state.selectMode ? '退出多选' : '多选'; btn.classList.toggle('active', state.selectMode); btn.setAttribute('aria-pressed', String(state.selectMode)); }
    renderList(); updateBatchBar();
  }

  async function rateItem(item, stars) {
    const old = item.rating; item.rating = stars; renderList(); if (state.current && state.current.id === item.id) updatePlayerRating();
    try { await api('/api/media/' + item.id + '/rating', { method: 'POST', body: { stars } }); }
    catch (e) { item.rating = old; renderList(); if (state.current && state.current.id === item.id) updatePlayerRating(); toast(e.message, true); return; }
    // Starring a file stamps its category + name and marks it watched.
    if (stars >= 1) stampAfterRate(item);
  }
  // Persist category/name (current file: whatever is in the inputs; other rows: saved value or derived default) and mark watched.
  async function stampOne(item) {
    const isCur = !!state.current && state.current.id === item.id;
    if (isCur) {
      updatePreview();
      const r = await flushOrgMeta(item);
      if (!r) return false;
    } else {
      const r = await api('/api/media/' + item.id + '/org-meta', { method: 'POST', body: { tag: item.org_tag || defaultTag(item.rel_path), name: item.title && item.title !== '未命名' ? item.title : deriveTitle(item.name), suffix: false } });
      item.org_tag = r.org_tag; item.title = r.title;
    }
    if (!item.watched) {
      await api('/api/media/' + item.id + '/watched', { method: 'POST', body: { watched: true } });
      item.watched = true;
    }
    return true;
  }
  async function stampAfterRate(item) {
    try {
      await stampOne(item);
      renderList(); updatePlayerButtons();
      if (state.current && state.current.id === item.id) updatePreview();
      toast(`已评 ${item.rating} 星，并自动保存分类「${item.org_tag}」/名字「${item.title}」，标记为已看`);
    } catch (e) {
      renderList(); updatePlayerButtons();
      toast('已评分，但自动保存分类/名字/已看失败：' + e.message, true);
    }
  }
  async function stampBatchAfterRate(ids) {
    const set = new Set(ids);
    let ok = 0;
    for (const it of state.items.filter(i => set.has(i.id))) {
      try { if (await stampOne(it)) ok++; } catch { /* keep stamping the rest */ }
    }
    renderList(); updatePlayerButtons();
    toast(`已为 ${ok} 个文件评分，并自动保存分类/名字、标记为已看`);
  }
  async function toggleWatched(item, explicit) {
    const next = explicit !== undefined ? explicit : !item.watched;
    const old = item.watched; item.watched = next; if (!next) item.position = 0;
    // Flush pending tag/name edits immediately so marking watched persists them right away.
    if (state.current && state.current.id === item.id) flushOrgMeta(item);
    renderList(); updatePlayerButtons();
    try { await api('/api/media/' + item.id + '/watched', { method: 'POST', body: { watched: next } }); }
    catch (e) { item.watched = old; renderList(); toast(e.message, true); }
  }

  let activePlayer = $('video-player');
  function relDirOf(rel) { const s = rel || '', i = s.lastIndexOf('/'); return i >= 0 ? s.slice(0, i) : ''; }

  // Scale the video frame to the largest size preserving native aspect ratio within the player box.
  function updateVideoFit() {
    const box = $('player-box'), v = activePlayer;
    if (!box || !v || v.tagName !== 'VIDEO') return;
    if (v.hidden || !v.videoWidth || !v.videoHeight) return;
    const availW = box.clientWidth, availH = box.clientHeight;
    if (!availW || !availH) return;
    const scale = Math.min(availW / v.videoWidth, availH / v.videoHeight);
    v.style.width = `${Math.floor(v.videoWidth * scale)}px`;
    v.style.height = `${Math.floor(v.videoHeight * scale)}px`;
  }
  function updateResInfo() {
    const elBox = $('res-info');
    if (!elBox) return;
    const it = state.current, v = activePlayer;
    if (!it) { elBox.textContent = '原始：— · 当前：—'; return; }
    if (it.kind === 'audio') { elBox.textContent = '音频播放'; return; }
    const curW = v && v.videoWidth ? v.videoWidth : 0, curH = v && v.videoHeight ? v.videoHeight : 0;
    const origW = (it._nativeW || it.width || curW), origH = (it._nativeH || it.height || curH);
    elBox.textContent = origW && origH ? `原始：${origW}×${origH} · 当前：${curW || origW}×${curH || origH}` : '原始：— · 当前：—';
  }

  function selectMedia(item, autoplay = true) {
    if (!item || item.kind !== 'video' && item.kind !== 'audio') { toast('该文件类型不能内嵌播放'); return; }
    if (item.status === 'missing') { toast('源文件缺失，请重新扫描或检查挂载', true); return; }
    const wantPlay = autoplay !== false;
    // Capture previous values before switching; flush any pending debounced edit for the old file.
    const prevItem = state.current;
    const prevTagVal = $('org-tag') ? $('org-tag').value.trim() : '', prevNameVal = $('org-name') ? $('org-name').value.trim() : '';
    const pendingEdit = !!state.orgMetaTimer;
    clearTimeout(state.orgMetaTimer);
    if (prevItem && pendingEdit) flushOrgMeta(prevItem);
    // Same directory: inherit previous video's tag & name unless this file has saved server meta.
    const inheritMeta = !!(prevItem && prevItem.id !== item.id && prevItem.source_id === item.source_id
      && relDirOf(prevItem.rel_path) === relDirOf(item.rel_path) && !item.org_tag);
    const prev = activePlayer;
    destroyHls(true);
    activePlayer = item.kind === 'audio' ? $('audio-player') : $('video-player');
    if (prev !== activePlayer) { prev.pause(); prev.removeAttribute('src'); prev.load(); prev.hidden = true; prev.dataset.mediaId = ''; }
    $('video-player').dataset.mediaId = ''; $('audio-player').dataset.mediaId = '';
    state.current = item; state.lastProgressSent = 0;
    $('empty-stage').hidden = true; $('decode-error').hidden = true;
    activePlayer.hidden = false; activePlayer.dataset.mediaId = String(item.id);
    activePlayer.style.width = ''; activePlayer.style.height = '';
    activePlayer.src = base + '/api/media/' + item.id + '/stream';
    activePlayer.load();
    activePlayer.dataset.started = '0';
    updateResInfo(); updateBigPlay(); updateRowPlayState();
    activePlayer.onloadedmetadata = () => {
      if (activePlayer.tagName === 'VIDEO' && !activeHls && activePlayer.src.indexOf('variant=') === -1 && activePlayer.src.indexOf('/hls/') === -1 && activePlayer.videoWidth) {
        item._nativeW = activePlayer.videoWidth; item._nativeH = activePlayer.videoHeight;
      }
      api('/api/media/' + item.id + '/duration', { method: 'POST', body: { duration: activePlayer.duration || 0, width: activePlayer.videoWidth || 0, height: activePlayer.videoHeight || 0 } }).catch(() => {});
      if (item.position > 0 && activePlayer.duration && item.position < activePlayer.duration - 5) activePlayer.currentTime = item.position;
      else if (!wantPlay && activePlayer.tagName === 'VIDEO' && activePlayer.currentTime === 0) activePlayer.currentTime = 0.05; // paused preview: decode the first frame
      updateVideoFit(); updateResInfo(); updateBigPlay(); updateRowPlayState();
      if (wantPlay && activePlayer.paused) startPlayback(); // retry after the resume seek so play() is not aborted
    };
    activePlayer.onplaying = () => { activePlayer.dataset.started = '1'; sendProgress(item, activePlayer, true); updateBigPlay(); updateRowPlayState(); };
    activePlayer.ontimeupdate = () => { const now = Date.now(); if (now - state.lastProgressSent > 5000) { state.lastProgressSent = now; sendProgress(item, activePlayer, false); } };
    activePlayer.onpause = () => { if (activePlayer.dataset.mediaId) sendProgress(item, activePlayer, false, true); updateBigPlay(); updateRowPlayState(); };
    activePlayer.onended = () => { sendProgress(item, activePlayer, true, true); updateBigPlay(); updateRowPlayState(); };
    activePlayer.onerror = () => { if (activePlayer.dataset.mediaId && activePlayer.src) $('decode-error').hidden = false; };
    if (wantPlay) startPlayback();
    $('now-name').textContent = item.name;
    $('now-meta').textContent = item.rel_path + ' · ' + fmtSize(item.size);
    $('stage-download').href = base + '/api/media/' + item.id + '/stream?download=1';
    $('download-link').href = base + '/api/media/' + item.id + '/stream?download=1';
    $('watched-toggle').disabled = false;
    if (inheritMeta) {
      $('org-tag').value = prevTagVal || defaultTag(item.rel_path);
      $('org-name').value = prevNameVal || deriveTitle(item.name);
    } else {
      const serverTag = item.org_tag || '', serverName = item.title || '';
      $('org-tag').value = serverTag || defaultTag(item.rel_path);
      $('org-name').value = serverName && serverName !== '未命名' ? serverName : deriveTitle(item.name);
    }
    updatePlayerButtons(); updatePlayerRating(); renderList();
  }
  async function sendProgress(item, player, playing, force = false) {
    if (!player.dataset.mediaId) return;
    const dur = isFinite(player.duration) ? player.duration : item.duration || 0;
    try {
      const res = await api('/api/media/' + item.id + '/progress', { method: 'POST', body: { position: player.currentTime || 0, duration: dur, ended: force && player.ended, playing: !!playing } });
      if (item.watched !== res.watched) { item.watched = res.watched; renderList(); }
      item.position = res.position; updatePlayerButtons();
    } catch {}
  }
  function updatePlayerButtons() {
    if (!state.current) return;
    const b = $('watched-toggle'); b.textContent = state.current.watched ? '已看 ✓' : (state.current.position > 0 ? '在看 · 标已看' : '标为已看');
  }
  // Single star widget for the current file: updates server `rating` and the filename preview.
  function updatePlayerRating() {
    if (!state.current) return;
    const os = $('org-stars');
    if (os) { clear(os); os.replaceChildren(...starsNode(state.current.rating, (s) => rateItem(state.current, s)).childNodes); }
    updatePreview();
  }

  function updatePreview() {
    const n = state.current && state.current.rating >= 1 ? state.current.rating : 4;
    const tag = $('org-tag') ? ($('org-tag').value.trim() || '未分类') : '未分类';
    const name = $('org-name') ? ($('org-name').value.trim() || '未命名') : '未命名';
    const ext = state.current ? state.current.ext : '.mp4';
    const dice = $('org-dice') && $('org-dice').checked ? '-xxxxxx' : '';
    if ($('name-preview')) $('name-preview').textContent = n + '星-' + tag + '-' + name + dice + ext;
    updateDstPreview();
  }
  // Ask the server where the file would really land: target root + sub-directory template + extra sub-directory.
  let dstPreviewTimer = null;
  function updateDstPreview() {
    const box = $('dst-preview'); if (!box) return;
    const n = state.current && state.current.rating >= 1 ? state.current.rating : 4;
    const tag = $('org-tag') ? ($('org-tag').value.trim() || '未分类') : '未分类';
    const name = $('org-name') ? ($('org-name').value.trim() || '未命名') : '未命名';
    const ext = state.current ? String(state.current.ext || '.mp4') : '.mp4';
    const targetId = $('org-target') ? $('org-target').value : '';
    const subdir = $('org-subdir') ? $('org-subdir').value.trim() : '';
    clearTimeout(dstPreviewTimer);
    dstPreviewTimer = setTimeout(async () => {
      try {
        const r = await api('/api/settings/preview-name', { method: 'POST', body: { target_id: targetId, subdir, stars: n, tag, name, ext: ext.replace(/^\./, '') } });
        box.textContent = r.abs || r.path;
        const warn = $('dst-warn');
        if (warn) {
          const first = subdir.split('/').filter(Boolean)[0] || '';
          const tplSegs = String(r.subdir || '').split('/').filter(Boolean);
          const dup = !!first && (first === tag || tplSegs.includes(first));
          clear(warn);
          if (dup) {
            warn.append(`⚠ 额外子目录「${first}」与分类目录重复，会多套一层：`);
            warn.append(el('button', { type: 'button', class: 'link-btn', text: '清空', onclick: () => { $('org-subdir').value = ''; saveWorkspaceTarget(''); updatePreview(); } }));
          }
        }
      } catch (e) { box.textContent = `（预览失败：${e.message}）`; }
    }, 250);
  }

  function orgMetaBody(item) {
    return { tag: $('org-tag').value.trim() || defaultTag(item.rel_path), name: $('org-name').value.trim() || deriveTitle(item.name), suffix: !!($('org-dice') && $('org-dice').checked) };
  }
  function flushOrgMeta(item) {
    clearTimeout(state.orgMetaTimer);
    if (!item) return Promise.resolve(null);
    return api('/api/media/' + item.id + '/org-meta', { method: 'POST', body: orgMetaBody(item) })
      .then((res) => { item.org_tag = res.org_tag; item.title = res.title; renderList(); return res; })
      .catch((e) => { toast(e.message, true); return null; });
  }
  function saveOrgMetaNow(btn) {
    const item = state.current;
    if (!item) { toast('请先选择文件'); return; }
    updatePreview();
    const wasWatched = item.watched;
    flushOrgMeta(item).then(async (res) => {
      if (!res) return;
      if (!item.watched) {
        try {
          await api('/api/media/' + item.id + '/watched', { method: 'POST', body: { watched: true } });
          item.watched = true; updatePlayerButtons(); renderList();
        } catch (e) { toast('已保存分类和名字，但自动标已看失败：' + e.message, true); return; }
      }
      toast(wasWatched ? '已保存分类和名字（已看 ✓）' : '已保存分类和名字，并自动标记为已看');
      if (btn) { btn.textContent = '已保存 ✓'; setTimeout(() => { btn.textContent = '保存'; }, 1500); }
    });
  }
  function saveOrgMeta() {
    const item = state.current;
    if (!item || !$('org-tag') || !$('org-name')) return;
    clearTimeout(state.orgMetaTimer);
    state.orgMetaTimer = setTimeout(() => flushOrgMeta(item), 350);
  }

  // Batch & toolbar events
  if ($('source-select')) {
    $('source-select').onchange = () => { state.source = $('source-select').value; state.dir = ''; savePrefs(); loadBrowse(true).catch(e => toast(e.message, true)); };
    $('search-input').addEventListener('input', () => { clearTimeout(state.qTimer); state.qTimer = setTimeout(() => { state.q = $('search-input').value.trim(); loadBrowse(true).catch(() => {}); }, 220); });
    $('filter-select').onchange = () => { state.filter = $('filter-select').value; loadBrowse(true).catch(() => {}); };
    $('sort-select').value = state.sort + ':' + state.order;
    $('sort-select').onchange = () => { const p = $('sort-select').value.split(':'); state.sort = p[0]; state.order = p[1]; savePrefs(); loadBrowse(true).catch(() => {}); };
    if ($('select-mode-btn')) $('select-mode-btn').onclick = () => setSelectMode(!state.selectMode);
    if ($('batch-exit')) $('batch-exit').onclick = () => setSelectMode(false);
    if ($('batch-tag-apply')) $('batch-tag-apply').onclick = applyBatchTag;
    if ($('batch-name-apply')) $('batch-name-apply').onclick = applyBatchName;
    if ($('batch-tag-input')) $('batch-tag-input').onkeydown = (e) => { if (e.key === 'Enter') { e.preventDefault(); applyBatchTag(); } };
    if ($('batch-name-input')) {
      $('batch-name-input').onkeydown = (e) => { if (e.key === 'Enter') { e.preventDefault(); applyBatchName(); } };
      $('batch-name-input').oninput = updateBatchNamePreview;
    }
    if ($('batch-name-seq')) $('batch-name-seq').onchange = updateBatchNamePreview;
    if ($('check-all')) $('check-all').onchange = () => { for (const i of state.items) { if ($('check-all').checked) state.checked.add(i.id); else state.checked.delete(i.id); } renderList(); updateBatchBar(); };
    $('batch-clear').onclick = () => { state.checked.clear(); renderList(); updateBatchBar(); };
    if ($('batch-invert')) $('batch-invert').onclick = invertSelection;
    document.querySelectorAll('[data-batch]').forEach(b => b.onclick = async () => {
      try { await api('/api/media/batch', { method: 'POST', body: { ids: [...state.checked], action: 'watched', watched: b.dataset.batch === 'seen' } }); await loadSources(); await loadBrowse(); } catch (e) { toast(e.message, true); }
    });
    $('batch-stars').onchange = async () => {
      const val = $('batch-stars').value; if (val === '') return;
      const ids = [...state.checked];
      try { await api('/api/media/batch', { method: 'POST', body: { ids, action: 'rate', stars: Number(val) } }); $('batch-stars').value = ''; await loadBrowse(); } catch (e) { toast(e.message, true); return; }
      if (Number(val) >= 1) await stampBatchAfterRate(ids);
    };
    $('prev-page').onclick = () => { if (state.page > 1) { state.page--; loadBrowse().catch(() => {}); } };
    $('next-page').onclick = () => { if (state.page * state.pageSize < state.total) { state.page++; loadBrowse().catch(() => {}); } };
    $('scan-btn').onclick = async () => {
      try { await api('/api/scan', { method: 'POST', body: { source: state.source } }); toast('已开始扫描'); pollScan(); } catch (e) { toast(e.message, true); }
    };
    $('speed-select').onchange = () => { activePlayer.playbackRate = Number($('speed-select').value); };
    $('loop-check').onchange = () => { $('video-player').loop = $('loop-check').checked; $('audio-player').loop = $('loop-check').checked; };
    $('fullscreen-btn').onclick = () => { if ($('player-box').requestFullscreen) $('player-box').requestFullscreen(); };
    if ($('big-play')) $('big-play').onclick = () => { if (activePlayer && state.current) activePlayer.play().catch(() => {}); };
    if (typeof ResizeObserver !== 'undefined' && $('player-box')) new ResizeObserver(() => updateVideoFit()).observe($('player-box'));
    window.addEventListener('resize', updateVideoFit);
    document.addEventListener('fullscreenchange', updateVideoFit);
    $('watched-toggle').onclick = () => { if (state.current) toggleWatched(state.current); };
    $('prev-btn').onclick = () => moveRelative(-1);
    $('next-btn').onclick = () => moveRelative(1);
    $('org-tag').addEventListener('input', () => { updatePreview(); saveOrgMeta(); });
    $('org-name').addEventListener('input', () => { updatePreview(); saveOrgMeta(); });
    for (const id of ['org-tag', 'org-name']) {
      $(id).addEventListener('keydown', (e) => {
        if (e.key === 'Enter') { e.preventDefault(); saveOrgMetaNow($('org-meta-save')); e.target.blur(); }
      });
    }
    if ($('org-meta-save')) $('org-meta-save').onclick = () => saveOrgMetaNow($('org-meta-save'));
    $('org-dice').addEventListener('input', () => { updatePreview(); saveOrgMeta(); });
    if ($('org-target')) $('org-target').onchange = () => { localStorage.setItem('rm.target', $('org-target').value); restoreWorkspaceTargetSubdir(); updatePreview(); };
    if ($('org-subdir')) $('org-subdir').addEventListener('input', () => { saveWorkspaceTarget($('org-subdir').value); updatePreview(); });
    if ($('org-subdir-browse')) $('org-subdir-browse').onclick = () => {
      if (!window.RMPathPicker || !$('org-target').value) { toast('请先选择目标目录'); return; }
      window.RMPathPicker.open({ targetId: $('org-target').value, mode: 'subdir', initialRel: $('org-subdir').value, title: '选择或新建目标子目录', onChoose: (rel) => {
        $('org-subdir').value = rel; saveWorkspaceTarget(rel); updatePreview(); toast(rel ? '已选中子目录：' + rel : '已选中目标根目录');
      } });
    };
    $('org-dice').checked = localStorage.getItem('rm.dice') === '1';
    $('org-dice').addEventListener('change', () => saveOrgMeta());
    initTranscodeUI();
    if ($('organize-btn')) $('organize-btn').onclick = () => organizeFromWorkspace(state.current ? [state.current.id] : []);
    if ($('delete-btn')) $('delete-btn').onclick = () => deleteFromWorkspace();
    if ($('batch-organize')) $('batch-organize').onclick = () => organizeFromWorkspace([...state.checked]);
    if ($('batch-organize-watched')) $('batch-organize-watched').onclick = organizeWatchedFromWorkspace;
    if ($('batch-delete')) $('batch-delete').onclick = () => deleteBatchFromWorkspace();

    // Splitter
    const splitter = $('splitter'), workspace = $('workspace');
    if (localStorage.getItem('rm.listWidth')) workspace.style.setProperty('--list-width', localStorage.getItem('rm.listWidth'));
    let dragging = false;
    splitter.addEventListener('pointerdown', e => { dragging = true; splitter.setPointerCapture(e.pointerId); });
    splitter.addEventListener('pointermove', e => { if (!dragging) return; const r = workspace.getBoundingClientRect(); const pct = Math.min(55, Math.max(22, (e.clientX - r.left) / r.width * 100)); workspace.style.setProperty('--list-width', pct + '%'); });
    splitter.addEventListener('pointerup', () => { dragging = false; localStorage.setItem('rm.listWidth', workspace.style.getPropertyValue('--list-width')); });
  }

  function moveRelative(step) {
    if (!state.items.length) return;
    let idx = state.current ? state.items.findIndex(i => i.id === state.current.id) : -1;
    idx = (idx + step + state.items.length) % state.items.length;
    selectMedia(state.items[idx], true);
  }

  async function pollScan() {
    if (state.scanning) return; state.scanning = true;
    const t = setInterval(async () => {
      try {
        const s = await api('/api/scan/status');
        if ($('scan-status')) $('scan-status').textContent = s.running ? ('扫描中 ' + s.seen) : '';
        if (!s.running) { clearInterval(t); state.scanning = false; await loadSources(); await loadBrowse(); if ($('scan-status')) $('scan-status').textContent = s.error || ''; }
      } catch { clearInterval(t); state.scanning = false; }
    }, 1200);
  }

  if ('serviceWorker' in navigator && location.protocol === 'https:') {
    // Purge legacy cache-first shell caches that served stale JS after deployments.
    if (window.caches && window.caches.keys) {
      window.caches.keys().then(ks => Promise.all(ks.filter(k => k.startsWith('reelmark-shell-')).map(k => window.caches.delete(k)))).catch(() => {});
    }
    navigator.serviceWorker.register(base + '/sw.js', { scope: base + '/', updateViaCache: 'none' }).then(reg => reg.update()).catch(() => {});
    let swReloaded = false;
    navigator.serviceWorker.addEventListener('controllerchange', () => {
      if (swReloaded || sessionStorage.getItem('rm.swReloaded')) return;
      swReloaded = true;
      try { sessionStorage.setItem('rm.swReloaded', '1'); } catch {}
      location.reload();
    });
  }

  if (body.classList.contains('workspace') || $('workspace')) {
    document.addEventListener('keydown', e => {
      const tag = (e.target.tagName || '').toLowerCase();
      if ((tag === 'input' && e.target.type !== 'checkbox') || tag === 'select' || tag === 'textarea') { if (e.key === 'Escape') e.target.blur(); return; }
      if (state.selectMode) {
        if (e.key === 'Escape') { e.preventDefault(); setSelectMode(false); return; }
        if (e.key === 'ArrowDown' || e.key === 'j') { e.preventDefault(); moveFocus(1, e.shiftKey); return; }
        if (e.key === 'ArrowUp' || e.key === 'k') { e.preventDefault(); moveFocus(-1, e.shiftKey); return; }
        if (e.key === ' ' || e.key === 'Enter') {
          if (tag === 'input' && e.target.type === 'checkbox') return; // let the browser toggle the focused checkbox
          e.preventDefault(); toggleFocusRow(e.shiftKey); return;
        }
        if ((e.key === 'a' || e.key === 'A') && (e.ctrlKey || e.metaKey)) { e.preventDefault(); toggleAllPage(); return; }
      }
      if (e.key === 'Escape' && state.selectMode) { e.preventDefault(); setSelectMode(false); return; }
      if (e.key === 'm' || e.key === 'M') { e.preventDefault(); setSelectMode(!state.selectMode); return; }
      if (e.key === '/') { e.preventDefault(); $('search-input').focus(); }
      else if (e.key === 'ArrowDown' || e.key === 'j') { e.preventDefault(); moveRelative(1); }
      else if (e.key === 'ArrowUp' || e.key === 'k') { e.preventDefault(); moveRelative(-1); }
      else if (e.key === ' ') { e.preventDefault(); if (activePlayer.paused) activePlayer.play(); else activePlayer.pause(); }
      else if (e.key === 'f') { $('fullscreen-btn').click(); }
      else if (e.key === 'w') { if (state.current) toggleWatched(state.current); }
      else if (/^[0-5]$/.test(e.key)) { if (state.current) rateItem(state.current, Number(e.key)); }
    });
    window.addEventListener('pagehide', () => { if (state.current && activePlayer.dataset.mediaId) navigator.sendBeacon(base + '/api/media/' + state.current.id + '/progress', new Blob([JSON.stringify({ position: activePlayer.currentTime, duration: activePlayer.duration || 0, playing: !activePlayer.paused })], { type: 'application/json' })); });
    (async () => { try { await loadSources(); await loadBrowse(); pollScan(); updatePreview(); } catch (e) { toast(e.message, true); } })();
  }
    function confirmModal(title, message, okText = '确认') {
    return new Promise(resolve => {
      const close = (v) => { wrap.remove(); resolve(v); };
      const wrap = el('div', { class: 'modal-backdrop', onclick: (e) => { if (e.target === wrap) close(false); } }, [
        el('div', { class: 'modal', role: 'dialog', 'aria-modal': 'true' }, [
          el('h2', { text: title }), el('p', { text: message }),
          el('div', { class: 'modal-actions' }, [
            el('button', { type: 'button', class: 'ghost', text: '取消', onclick: () => close(false) }),
            el('button', { type: 'button', text: okText, onclick: () => close(true) }),
          ]),
        ]),
      ]);
      document.body.appendChild(wrap);
      wrap.querySelector('button').focus();
    });
  }
  async function organizeFromWorkspace(ids) {
    if (!ids.length) { toast('请先选择文件'); return; }
    const single = ids.length === 1;
    const payload = { target_id: $('org-target').value, ids, subdir: $('org-subdir').value.trim(), suffix: $('org-dice').checked, confirm: false };
    if (single) { payload.stars = (state.current.rating >= 1 ? state.current.rating : 4); payload.tag = $('org-tag').value.trim(); payload.name = $('org-name').value.trim(); }
    try {
      let res;
      try { res = await api('/api/organize/run', { method: 'POST', body: payload }); }
      catch (e) {
        if (!e.data || !e.data.need_confirm) throw e;
        const ok = await confirmModal('确认整理', '整理 ' + (e.data.count || ids.length) + ' 个文件到目标「' + ($('org-target').selectedOptions[0] ? $('org-target').selectedOptions[0].textContent : '') + '」。', '开始整理');
        if (!ok) return;
        payload.confirm = true; res = await api('/api/organize/run', { method: 'POST', body: payload });
      }
      toast('整理已开始 #' + res.batch_id);
      const idx = state.items.findIndex(i => i.id === ids[0]);
      while (true) {
        await new Promise(r => setTimeout(r, 600));
        const b = await api('/api/organize/batches/' + res.batch_id);
        if (b.batch.status !== 'running') { toast('整理完成：' + b.batch.ok_count + ' 成功，' + b.batch.fail_count + ' 失败'); break; }
      }
      state.checked.clear(); await loadBrowse();
      if (single && state.items.length) { const next = state.items.find(i => i.id !== ids[0]) || state.items[idx] || state.items[0]; if (next && !next.organized) selectMedia(next, true); }
    } catch (e) { toast(e.message, true); }
  }
  // Every watched (and not yet organised) file of the current view: source + directory + search query.
  async function watchedIDsInScope() {
    const ids = [];
    for (let page = 1; page <= 20; page++) {
      const params = new URLSearchParams({ source: state.source, path: state.dir, q: state.q, filter: 'watched', page: String(page), page_size: '500' });
      const b = await api('/api/browse?' + params.toString());
      const items = b.items || [];
      for (const it of items) if (it.watched && !it.organized && it.status !== 'organized' && it.status !== 'missing') ids.push(it.id);
      if (items.length < 500) break;
    }
    return ids;
  }
  // Keep the stage consistent when the file that was playing has just been organised away.
  function ensureCurrentListed() {
    if (!state.current || state.items.some(i => i.id === state.current.id)) return;
    const next = state.items.find(i => !i.organized && i.status !== 'missing' && (i.kind === 'video' || i.kind === 'audio'));
    if (next) { selectMedia(next, true); return; }
    activePlayer.pause(); activePlayer.removeAttribute('src'); activePlayer.load(); activePlayer.hidden = true; activePlayer.dataset.mediaId = '';
    state.current = null; $('empty-stage').hidden = false; $('decode-error').hidden = true;
    $('watched-toggle').disabled = true; $('now-name').textContent = '选择一个视频开始'; $('now-meta').textContent = '单击文件即播放，再次单击暂停/继续';
    updateBigPlay(); updateResInfo(); renderList();
  }
  // 「整理已观看」: organise every watched file in the current view, regardless of the current selection.
  async function organizeWatchedFromWorkspace() {
    if (!state.source) { toast('请先选择源'); return; }
    const targetId = $('org-target') ? $('org-target').value : '';
    if (!targetId) { toast('请先选择目标目录'); return; }
    let ids = [];
    try { ids = await watchedIDsInScope(); } catch (e) { toast(e.message, true); return; }
    if (!ids.length) { toast('当前目录没有已看的文件'); return; }
    const targetName = $('org-target').selectedOptions[0] ? $('org-target').selectedOptions[0].textContent : targetId;
    const subdir = $('org-subdir') ? $('org-subdir').value.trim() : '';
    const ok = await confirmModal('确认整理已观看', `将整理当前目录 ${ids.length} 个已看的文件到目标「${targetName}」${subdir ? ' / ' + subdir : ''}。`, '开始整理');
    if (!ok) return;
    const payload = { target_id: targetId, ids, subdir, suffix: !!($('org-dice') && $('org-dice').checked), confirm: true };
    try {
      const res = await api('/api/organize/run', { method: 'POST', body: payload });
      toast('整理已开始 #' + res.batch_id);
      while (true) {
        await new Promise(r => setTimeout(r, 600));
        const b = await api('/api/organize/batches/' + res.batch_id);
        if (b.batch.status !== 'running') { toast('整理完成：' + b.batch.ok_count + ' 成功，' + b.batch.fail_count + ' 失败'); break; }
      }
    } catch (e) { toast(e.message, true); }
    state.checked.clear(); await loadBrowse(); ensureCurrentListed();
  }
  async function deleteFromWorkspace() {
    if (!state.current) { toast('请先选择文件'); return; }
    const item = state.current;
    try {
      try { await api('/api/media/' + item.id, { method: 'DELETE' }); }
      catch (e) {
        if (!e.data || !e.data.need_confirm) throw e;
        const ok = await confirmModal('确认彻底删除', '将永久删除文件「' + item.name + '」（' + fmtSize(item.size) + '），删除后不可恢复。', '彻底删除');
        if (!ok) return;
        await api('/api/media/' + item.id + '?confirm=1', { method: 'DELETE' });
      }
      toast('已删除 ' + item.name);
      activePlayer.pause(); activePlayer.removeAttribute('src'); activePlayer.hidden = true; activePlayer.dataset.mediaId = '';
      $('empty-stage').hidden = false; state.current = null; state.checked.delete(item.id);
      await loadBrowse(); if (state.items.length) selectMedia(state.items[0], true);
    } catch (e) { toast(e.message, true); }
  }
  async function deleteBatchFromWorkspace() {
    const ids = [...state.checked]; if (!ids.length) return;
    try {
      const body = { ids, action: 'delete', confirm: false };
      try { await api('/api/media/batch', { method: 'POST', body }); }
      catch (e) {
        if (!e.data || !e.data.need_confirm) throw e;
        const ok = await confirmModal('确认批量彻底删除', '将永久删除 ' + (e.data.count || ids.length) + ' 个文件（' + fmtSize(e.data.total_size || 0) + '），删除后不可恢复。', '全部删除');
        if (!ok) return;
        body.confirm = true; await api('/api/media/batch', { method: 'POST', body });
      }
      toast('已删除所选文件'); state.checked.clear(); await loadBrowse();
    } catch (e) { toast(e.message, true); }
  }
    async function initTranscodeUI() {
    try {
      const s = await api('/api/settings');
      const tc = (s.config || s).transcode || {};
      if (tc.enabled && $('transcode-btn')) { $('transcode-btn').hidden = false; $('transcode-profile').hidden = false; $('decode-transcode-btn').hidden = false; }
      else { $('decode-transcode-btn').hidden = true; }
    } catch { /* not configured */ }
    if ($('transcode-btn')) $('transcode-btn').onclick = () => startTranscode($('transcode-profile').value);
    if ($('decode-transcode-btn')) $('decode-transcode-btn').onclick = () => {
      const profile = $('transcode-profile') && !$('transcode-profile').hidden ? $('transcode-profile').value : '720p';
      startTranscode(profile);
    };
  }
  let transcodeToken = 0;
  let activeHls = null;
  let activeHlsMeta = null;
  function destroyHls(notifyStop = false) {
    if (activeHls) {
      try { activeHls.destroy(); } catch { /* ignore */ }
      activeHls = null;
    }
    if (notifyStop && activeHlsMeta) {
      const { mediaID, profile } = activeHlsMeta;
      fetch(base + '/api/media/' + mediaID + '/hls/' + encodeURIComponent(profile), {
        method: 'DELETE', credentials: 'same-origin', keepalive: true,
      }).catch(() => {});
    }
    activeHlsMeta = null;
  }
  window.addEventListener('beforeunload', () => destroyHls(true));
  async function startTranscode(profile) {
    if (!state.current) { toast('请先选择文件'); return; }
    if (activePlayer.tagName !== 'VIDEO') { toast('仅视频支持转码播放'); return; }
    const mediaID = state.current.id; const myToken = ++transcodeToken;
    const btn = $('transcode-btn'); const origText = '转码播放';
    const resumeTime = Number.isFinite(activePlayer.currentTime) && activePlayer.currentTime > 1 ? activePlayer.currentTime : 0;
    const hlsUrl = base + '/api/media/' + mediaID + '/hls/' + encodeURIComponent(profile) + '/index.m3u8';
    btn.disabled = true; btn.textContent = '连接实时流…';
    try {
      // Preflight playlist to surface clear errors (disabled transcode, missing ffmpeg, etc.)
      const probeResp = await fetch(hlsUrl, { credentials: 'same-origin' });
      if (!probeResp.ok) {
        let msg = '实时转码启动失败 (' + probeResp.status + ')';
        try { const j = await probeResp.json(); if (j && j.error) msg = j.error; } catch { /* ignore */ }
        throw new Error(msg);
      }
      if (myToken !== transcodeToken || !state.current || state.current.id !== mediaID) return;
      destroyHls(true);
      $('decode-error').hidden = true; $('empty-stage').hidden = true;
      activeHlsMeta = { mediaID, profile };

      if (window.Hls && window.Hls.isSupported()) {
        const hls = new window.Hls({
          xhrSetup: xhr => { xhr.withCredentials = true; },
          startPosition: resumeTime > 0 ? resumeTime : -1,
          maxBufferLength: 24,
          maxMaxBufferLength: 48,
        });
        activeHls = hls;
        hls.attachMedia(activePlayer);
        hls.on(window.Hls.Events.MEDIA_ATTACHED, () => { hls.loadSource(hlsUrl); });
        hls.on(window.Hls.Events.MANIFEST_PARSED, () => {
          if (myToken !== transcodeToken) return;
          activePlayer.play().catch(() => {});
          toast('已切换为 ' + profile + ' 实时转码流');
        });
        hls.on(window.Hls.Events.ERROR, (_, data) => {
          if (!data || !data.fatal) return;
          if (data.type === window.Hls.ErrorTypes.NETWORK_ERROR) {
            hls.startLoad();
          } else if (data.type === window.Hls.ErrorTypes.MEDIA_ERROR) {
            hls.recoverMediaError();
          } else {
            destroyHls(true);
            toast('实时转码流播放中断：' + (data.details || '未知错误'), true);
          }
        });
      } else if (activePlayer.canPlayType('application/vnd.apple.mpegurl')) {
        activePlayer.src = hlsUrl;
        activePlayer.load();
        if (resumeTime > 0) {
          activePlayer.addEventListener('loadedmetadata', () => {
            try { activePlayer.currentTime = resumeTime; } catch { /* ignore */ }
          }, { once: true });
        }
        activePlayer.play().catch(() => {});
        toast('已切换为 ' + profile + ' 实时转码流');
      } else {
        // Legacy browser fallback: offline MP4 transcode
        await api('/api/media/' + mediaID + '/transcode', { method: 'POST', body: { profile } });
        while (myToken === transcodeToken) {
          const st = await api('/api/media/' + mediaID + '/transcode?profile=' + encodeURIComponent(profile));
          btn.textContent = '转码中 ' + Math.round(st.progress || 0) + '%';
          if (st.status === 'done') {
            if (!state.current || state.current.id !== mediaID) break;
            activePlayer.src = base + '/api/media/' + mediaID + '/stream?variant=' + encodeURIComponent(profile);
            activePlayer.load(); activePlayer.play().catch(() => {});
            toast('转码完成，已切换为 ' + profile + ' 播放');
            break;
          }
          if (st.status === 'failed') { toast('转码失败：' + (st.error || '未知错误'), true); break; }
          await new Promise(r => setTimeout(r, 1000));
        }
      }
    } catch (e) { toast(e.message, true); }
    finally { btn.disabled = false; btn.textContent = origText; }
  }
  window.RM = { api, el, clear, toast, fmtSize, fmtTime, starsNode, state, loadSources, updatePreview, confirmModal };
})();
