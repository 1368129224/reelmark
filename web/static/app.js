(() => {
  'use strict';
  const body = document.body;
  const apiClient = window.RMAPI || null;
  const base = apiClient ? apiClient.apiBase : (body.dataset.base || '');
  const appBase = apiClient ? apiClient.appBase : base;
  const $ = (id) => document.getElementById(id);

  const state = {
    sources: [], targets: [], tags: [], items: [], dirs: [],
    source: localStorage.getItem('rm.source') || '',
    dir: '', q: '', filter: '', sort: 'name', order: 'asc',
    page: 1, pageSize: 200, total: 0,
    view: localStorage.getItem('rm.view') || 'list', // 'list' | 'grid'
    zoom: Math.min(3, Math.max(0, Number(localStorage.getItem('rm.zoom') || '1') || 1)),
    theater: localStorage.getItem('rm.theater') === '1',
    gallery: localStorage.getItem('rm.gallery') === '1',
    current: null, checked: new Set(),
    lastProgressSent: 0, scanning: false, organizing: false,
    orgMetaTimer: null, selectMode: false, lastCheckedId: null, focusIdx: -1,
    caps: {},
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
  function toast(msg, bad = false, duration = 3500) {
    const t = $('toast'); if (!t) return;
    t.textContent = msg;
    t.hidden = false;
    t.classList.toggle('is-bad', !!bad);
    t.style.borderColor = bad ? 'var(--danger)' : '';
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { t.hidden = true; }, duration);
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
      const msg = parsed && data.error ? data.error : 'HTTP ' + r.status;
      const err = new Error(msg); err.data = parsed ? data : {}; err.status = r.status; throw err;
    }
    return data;
  }

  function fmtSize(n) {
    if (!n) return '0 B';
    const u = ['B', 'KB', 'MB', 'GB', 'TB'];
    let i = 0;
    while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
    return n.toFixed(i ? 1 : 0) + ' ' + u[i];
  }
  function fmtTime(sec) {
    sec = Math.floor(sec || 0);
    const h = Math.floor(sec / 3600);
    const m = Math.floor((sec % 3600) / 60);
    const s = sec % 60;
    if (h > 0) return `${h}:${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
    return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`;
  }
  function deriveTitle(name) {
    const stem = (name || '').replace(/\.[^.]+$/, '').trim();
    const s = stem.replace(/^-?\d+_\d+_(?:\d+_?)?/, '').trim();
    const short = s.replace(/\s*\(\d+\)$/, '').trim();
    return short || s || stem || '未命名';
  }
  function defaultTag(rel) { const p = (rel || '').split('/'); return p.length > 1 ? p[p.length - 2] : '未分类'; }
  function savePrefs() {
    localStorage.setItem('rm.prefs', JSON.stringify({ sort: state.sort, order: state.order }));
    localStorage.setItem('rm.source', state.source);
  }
  function thumbURL(item) {
    if (apiClient && apiClient.thumbURL) return apiClient.thumbURL(item.id, item.mtime);
    return `${base}/api/media/${item.id}/thumb?v=${encodeURIComponent(String(item.mtime || 0))}`;
  }
  function streamURL(id, q = '') {
    if (apiClient && apiClient.streamURL) return apiClient.streamURL(id, q);
    return `${base}/api/media/${id}/stream${q ? (q.startsWith('?') ? q : '?' + q) : ''}`;
  }

  let serverTheme = body.dataset.theme || 'auto';
  function applyTheme(override) {
    const pref = override || localStorage.getItem('rm.theme') || serverTheme || 'auto';
    const dark = pref === 'dark' || (pref === 'auto' && matchMedia('(prefers-color-scheme: dark)').matches);
    body.classList.toggle('dark', dark);
    if ($('theme-btn')) $('theme-btn').textContent = dark ? '☀️' : '🌙';
  }
  if ($('theme-btn')) $('theme-btn').onclick = () => {
    const next = body.classList.contains('dark') ? 'light' : 'dark';
    localStorage.setItem('rm.theme', next);
    applyTheme(next);
  };
  applyTheme();
  if (!location.pathname.endsWith('/login')) {
    api('/api/auth/me').then(me => {
      if (me && me.capabilities) state.caps = me.capabilities;
      if (me && me.ui_theme && !localStorage.getItem('rm.theme')) { serverTheme = me.ui_theme; applyTheme(); }
    }).catch(() => {});
  }

  if ($('logout-btn')) $('logout-btn').onclick = async () => {
    if (apiClient) await apiClient.logout();
    else await api('/api/auth/logout', { method: 'POST' });
    location.pathname = `${appBase}/login`;
  };

  // Global SSE connection for real-time scan & organize progress across pages.
  let sseSource = null;
  let sseHandlers = { scan: [], organize: [], transcode: [] };
  function onSSE(eventName, fn) {
    if (!sseHandlers[eventName]) sseHandlers[eventName] = [];
    sseHandlers[eventName].push(fn);
  }
  function updateGlobalScanBadge(st) {
    const badge = $('global-scan-badge');
    const scanBtn = $('scan-btn');
    const statusEl = $('scan-status');
    if (st && st.running) {
      const txt = `扫描中 ${st.seen || 0}…`;
      if (badge) { badge.textContent = txt; badge.hidden = false; }
      if (scanBtn) { scanBtn.disabled = true; scanBtn.textContent = '扫描中…'; }
      if (statusEl) statusEl.textContent = txt;
    } else {
      if (badge) badge.hidden = true;
      if (scanBtn) { scanBtn.disabled = false; scanBtn.textContent = '扫描'; }
      if (statusEl) statusEl.textContent = (st && st.error) ? st.error : '';
    }
  }
  function startSSE() {
    if (sseSource || location.pathname.endsWith('/login') || !apiClient || !apiClient.openEvents) return;
    sseSource = apiClient.openEvents({
      scan: (st) => {
        const wasRunning = state.scanning;
        state.scanning = !!st.running;
        updateGlobalScanBadge(st);
        for (const fn of sseHandlers.scan) fn(st, wasRunning);
        if (wasRunning && !st.running && $('file-list')) {
          loadSources().then(() => loadBrowse()).catch(() => {});
          loadTags().catch(() => {});
        }
      },
      organize: (ev) => {
        for (const fn of sseHandlers.organize) fn(ev);
      },
      transcode: (ev) => {
        for (const fn of sseHandlers.transcode) fn(ev);
      },
    });
  }
  startSSE();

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

  async function loadTags() {
    try {
      const q = state.source ? `?source=${encodeURIComponent(state.source)}&limit=60` : '?limit=60';
      const data = await api('/api/tags' + q);
      state.tags = data.items || [];
      const dl = $('tag-suggestions');
      if (dl) {
        clear(dl);
        for (const t of state.tags) dl.appendChild(el('option', { value: t.tag }));
      }
      renderQuickTagChips();
    } catch { /* ignore */ }
  }

  function renderQuickTagChips() {
    const box = $('quick-tag-chips');
    if (!box) return;
    clear(box);
    const top = state.tags.slice(0, 10);
    if (!top.length) { box.hidden = true; return; }
    box.hidden = false;
    box.appendChild(el('span', { class: 'muted quick-tag-lbl', text: '常用分类：' }));
    const curTag = $('org-tag') ? $('org-tag').value.trim() : '';
    for (const t of top) {
      box.appendChild(el('button', {
        type: 'button',
        class: 'cfg-chip' + (curTag === t.tag ? ' active' : ''),
        text: `${t.tag} (${t.count})`,
        onclick: () => {
          if (!$('org-tag')) return;
          $('org-tag').value = t.tag;
          updatePreview();
          if (state.current) saveOrgMetaNow($('org-meta-save'));
          renderQuickTagChips();
        },
      }));
    }
  }

  async function loadSources() {
    const sources = await api('/api/sources');
    state.sources = sources;
    const sel = $('source-select');
    if (sel) {
      clear(sel);
      const enabled = sources.filter(s => s.enabled);
      for (const s of enabled) sel.appendChild(el('option', { value: s.id, text: `${s.name} (${s.total})`, selected: s.id === state.source }));
      if (!state.source || !enabled.some(s => s.id === state.source)) state.source = enabled.length ? enabled[0].id : '';
      sel.value = state.source;
    }
    try { state.targets = await api('/api/targets'); } catch { state.targets = []; }
    const tsel = $('org-target');
    if (tsel) {
      clear(tsel);
      for (const t of state.targets) tsel.appendChild(el('option', { value: t.id, text: t.name, selected: t.id === prefs.target }));
      const savedTarget = localStorage.getItem('rm.target');
      if (savedTarget && state.targets.some(t => t.id === savedTarget)) tsel.value = savedTarget;
      restoreWorkspaceTargetSubdir();
    }
    updateOrganizeNavLink();
  }

  function updateOrganizeNavLink() {
    const link = $('nav-organize-link');
    if (!link || !state.source) return;
    const qs = new URLSearchParams();
    if (state.source) qs.set('source', state.source);
    if (state.dir) qs.set('dir', state.dir);
    link.href = `./organize?${qs.toString()}`;
  }

  async function loadBrowse(resetPage = false) {
    if (resetPage) state.page = 1;
    const params = new URLSearchParams({
      source: state.source, path: state.dir, q: state.q, filter: state.filter,
      sort: state.sort, dir: state.order, page: String(state.page), page_size: String(state.pageSize),
    });
    const data = await api('/api/browse?' + params.toString());
    state.items = data.items || [];
    state.dirs = data.dirs || [];
    state.total = data.total || 0;
    // Sync state.current with latest server fields if still on this page.
    if (state.current) {
      const fresh = state.items.find(i => i.id === state.current.id);
      if (fresh) {
        fresh._nativeW = state.current._nativeW;
        fresh._nativeH = state.current._nativeH;
        state.current = fresh;
        updatePlayerButtons();
        updatePlayerRating();
      }
    }
    renderBreadcrumb(data.breadcrumb || []);
    renderList();
    updateBatchBar();
    updateOrganizeNavLink();
  }

  function renderBreadcrumb(crumbs) {
    const nav = clear($('breadcrumb'));
    nav.appendChild(el('button', { text: '根目录', onclick: () => goDir('') }));
    for (let i = 0; i < crumbs.length; i++) {
      const label = crumbs[i].split('/').pop();
      nav.appendChild(el('span', { text: ' / ' }));
      if (i === crumbs.length - 1) nav.appendChild(el('span', { text: label }));
      else nav.appendChild(el('button', { text: label, onclick: () => goDir(crumbs[i]) }));
    }
  }
  function goDir(d) {
    state.dir = d; state.page = 1; state.checked.clear();
    if ($('search-input')) $('search-input').value = '';
    state.q = '';
    loadBrowse().catch(e => toast(e.message, true));
  }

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

  function applyWorkspaceLayout() {
    const ws = $('workspace');
    if (!ws) return;
    ws.classList.toggle('theater-mode', state.theater);
    ws.classList.toggle('gallery-mode', !state.theater && state.gallery);
    const fl = $('file-list');
    if (fl) {
      fl.classList.toggle('grid-view', state.view === 'grid');
      fl.dataset.zoom = String(state.zoom);
    }
    if ($('view-list-btn')) $('view-list-btn').classList.toggle('active', state.view === 'list');
    if ($('view-grid-btn')) $('view-grid-btn').classList.toggle('active', state.view === 'grid');
    if ($('zoom-controls')) $('zoom-controls').hidden = state.view !== 'grid';
    if ($('zoom-out-btn')) $('zoom-out-btn').disabled = state.zoom <= 0;
    if ($('zoom-in-btn')) $('zoom-in-btn').disabled = state.zoom >= 3;
    if ($('theater-btn')) $('theater-btn').classList.toggle('active', state.theater);
    if ($('gallery-expand-btn')) $('gallery-expand-btn').classList.toggle('active', state.gallery);
    setTimeout(updateVideoFit, 60);
  }

  function setView(v) {
    state.view = v === 'grid' ? 'grid' : 'list';
    localStorage.setItem('rm.view', state.view);
    applyWorkspaceLayout();
    renderList();
  }
  function setZoom(z) {
    state.zoom = Math.min(3, Math.max(0, z));
    localStorage.setItem('rm.zoom', String(state.zoom));
    applyWorkspaceLayout();
  }
  function toggleTheater() {
    state.theater = !state.theater;
    localStorage.setItem('rm.theater', state.theater ? '1' : '0');
    applyWorkspaceLayout();
  }
  function toggleGallery() {
    state.theater = false;
    state.gallery = !state.gallery;
    localStorage.setItem('rm.theater', '0');
    localStorage.setItem('rm.gallery', state.gallery ? '1' : '0');
    if (state.gallery && state.view !== 'grid') {
      state.view = 'grid';
      localStorage.setItem('rm.view', 'grid');
    }
    applyWorkspaceLayout();
    renderList();
  }

  function watchPct(item) {
    if (!item || !item.duration || item.duration <= 0 || !item.position || item.position <= 0) return 0;
    return Math.min(100, Math.max(1, Math.round((item.position / item.duration) * 100)));
  }

  function watchedTag(item) {
    if (item.watched) return el('button', { type: 'button', class: 'tag ok', text: '已看' });
    if (item.position > 0) {
      const pct = watchPct(item);
      return el('button', { type: 'button', class: 'tag warn', text: pct > 0 ? `在看 ${pct}%` : '在看' });
    }
    return el('button', { type: 'button', class: 'tag', text: '未看' });
  }

  function buildGridCard(item, rowIdx) {
    const cb = el('input', { type: 'checkbox', class: 'card-check', 'aria-label': '选择 ' + item.name, checked: state.checked.has(item.id) });
    cb.addEventListener('click', (e) => { e.stopPropagation(); toggleChecked(item, e.shiftKey, cb.checked); });

    const mediaBox = el('div', { class: 'card-thumb-wrap' });
    if (item.kind === 'video') {
      const img = el('img', {
        class: 'card-thumb-img',
        src: thumbURL(item),
        alt: item.name,
        loading: 'lazy',
        decoding: 'async',
      });
      img.addEventListener('error', () => { img.hidden = true; mediaBox.classList.add('no-thumb'); });
      img.addEventListener('load', () => {
        if (img.naturalHeight > img.naturalWidth * 1.1) img.classList.add('portrait');
      });
      mediaBox.appendChild(img);
    } else {
      mediaBox.classList.add('no-thumb', 'is-audio');
      mediaBox.appendChild(el('span', { class: 'card-fallback-icon', text: '🎵' }));
    }

    // Stash-style corner overlays: resolution top-left, rating top-right, duration bottom-right, resume bar bottom.
    if (item.width && item.height) {
      const resLabel = item.height >= 2160 ? '4K' : (item.height >= 1080 ? '1080p' : `${item.height}p`);
      mediaBox.appendChild(el('span', { class: 'card-overlay tl', text: resLabel }));
    }
    if (item.rating > 0) {
      mediaBox.appendChild(el('span', { class: 'card-overlay tr star-pill', text: `★ ${item.rating}` }));
    }
    if (item.duration > 0) {
      mediaBox.appendChild(el('span', { class: 'card-overlay br', text: fmtTime(item.duration) }));
    }
    if (item.organized) {
      mediaBox.appendChild(el('span', { class: 'card-overlay bl org-pill', text: '已整理' }));
    } else if (item.watched) {
      mediaBox.appendChild(el('span', { class: 'card-overlay bl ok-pill', text: '已看' }));
    }
    const pct = watchPct(item);
    if (!item.watched && pct > 0) {
      mediaBox.appendChild(el('div', { class: 'card-progress-track', title: `已播放 ${pct}%` }, [
        el('div', { class: 'card-progress-fill', style: `width:${pct}%` }),
      ]));
    }
    const playBtn = el('button', { type: 'button', class: 'play-ind card-play-ind', text: '▶', title: '播放此媒体', 'aria-label': '播放 ' + item.name });
    playBtn.addEventListener('click', (e) => {
      e.stopPropagation();
      if (isDragGesture(e)) return;
      if (state.current && state.current.id === item.id) togglePlay(); else selectMedia(item, true);
    });
    mediaBox.appendChild(cb);
    mediaBox.appendChild(playBtn);

    const sub = el('div', { class: 'file-sub' }, [el('span', { text: fmtSize(item.size) })]);
    if (item.org_tag) sub.appendChild(el('span', { class: 'tag cat-tag', text: item.org_tag }));
    if (item.title && item.title !== '未命名' && item.title !== deriveTitle(item.name)) {
      sub.appendChild(el('span', { class: 'tag saved-name-tag', text: '名称：' + item.title }));
    }
    if (item.status === 'missing') sub.appendChild(el('span', { class: 'tag warn', text: '缺失' }));

    const footer = el('div', { class: 'card-foot' }, [
      el('div', { class: 'file-title', text: item.name, title: item.rel_path }),
      sub,
      el('div', { class: 'card-stars-row' }, [
        starsNode(item.rating, (s) => rateItem(item, s)),
        (() => { const t = watchedTag(item); t.onclick = (e) => { e.stopPropagation(); toggleWatched(item); }; return t; })(),
      ]),
    ]);

    const cls = 'file-row file-item media-card'
      + (state.current && state.current.id === item.id ? ' active' : '')
      + (state.checked.has(item.id) ? ' picked' : '')
      + (state.selectMode && state.focusIdx === rowIdx ? ' kbd-focus' : '');

    return el('div', {
      class: cls, role: 'listitem', 'data-id': item.id,
      onclick: (e) => onRowClick(item, e),
      ondblclick: (e) => { e.stopPropagation(); onRowDblClick(item); },
    }, [mediaBox, footer]);
  }

  function renderList() {
    const box = clear($('file-list'));
    if (!box) return;
    $('list-summary').textContent = `${state.items.length}/${state.total} 个`;
    for (const d of state.dirs) {
      const label = d.split('/').pop();
      box.appendChild(el('div', { class: 'file-row dir-row', role: 'listitem', onclick: () => goDir(d) }, [
        el('span', { text: '📁' }),
        el('div', { class: 'file-main' }, [el('div', { class: 'file-title', text: label })]),
        el('span', { text: '›', class: 'muted' }),
      ]));
    }
    if (!state.items.length && !state.dirs.length) {
      box.appendChild(el('div', { class: 'empty-stage', text: state.source ? '当前筛选下没有媒体项' : '尚未配置来源目录，请到「设置」添加' }));
    }
    if (state.focusIdx >= state.items.length) state.focusIdx = state.items.length ? state.items.length - 1 : -1;

    let rowIdx = -1;
    for (const item of state.items) {
      rowIdx++;
      if (state.view === 'grid') {
        box.appendChild(buildGridCard(item, rowIdx));
        continue;
      }
      const cb = el('input', { type: 'checkbox', 'aria-label': '选择 ' + item.name, checked: state.checked.has(item.id) });
      cb.addEventListener('click', (e) => { e.stopPropagation(); toggleChecked(item, e.shiftKey, cb.checked); });
      const sub = el('div', { class: 'file-sub' }, [el('span', { text: fmtSize(item.size) })]);
      if (item.org_tag) sub.appendChild(el('span', { class: 'tag cat-tag', text: '分类：' + item.org_tag, title: '已保存分类' }));
      if (item.title && item.title !== '未命名' && item.title !== deriveTitle(item.name)) {
        sub.appendChild(el('span', { class: 'tag saved-name-tag', text: '名称：' + item.title, title: '已保存标题' }));
      }
      if (item.duration) sub.appendChild(el('span', { text: fmtTime(item.duration) }));
      if (item.width && item.height) sub.appendChild(el('span', { text: `${item.height}p` }));
      const tag = watchedTag(item);
      tag.onclick = (e) => { e.stopPropagation(); toggleWatched(item); };
      sub.appendChild(tag);
      if (item.organized) sub.appendChild(el('span', { class: 'tag', text: '已整理' }));
      if (item.status === 'missing') sub.appendChild(el('span', { class: 'tag warn', text: '缺失' }));
      const playBtn = el('button', { type: 'button', class: 'play-ind', text: '▶', title: '播放此媒体', 'aria-label': '播放 ' + item.name });
      playBtn.addEventListener('click', (e) => {
        e.stopPropagation();
        if (isDragGesture(e)) return;
        if (state.current && state.current.id === item.id) togglePlay(); else selectMedia(item, true);
      });
      const cls = 'file-row file-item'
        + (state.current && state.current.id === item.id ? ' active' : '')
        + (state.checked.has(item.id) ? ' picked' : '')
        + (state.selectMode && state.focusIdx === rowIdx ? ' kbd-focus' : '');
      box.appendChild(el('div', {
        class: cls, role: 'listitem', 'data-id': item.id,
        onclick: (e) => onRowClick(item, e),
        ondblclick: (e) => { e.stopPropagation(); onRowDblClick(item); },
      }, [
        cb,
        el('div', { class: 'file-main' }, [el('div', { class: 'file-title', text: item.name, title: item.rel_path }), sub]),
        el('div', { class: 'row-actions' }, [playBtn, starsNode(item.rating, (s) => rateItem(item, s))]),
      ]));
    }
    updateRowPlayState();
    const totalPages = Math.max(1, Math.ceil(state.total / state.pageSize));
    if ($('prev-page')) $('prev-page').disabled = state.page <= 1;
    if ($('next-page')) $('next-page').disabled = state.page >= totalPages;
    if ($('page-info')) $('page-info').textContent = `${state.page} / ${totalPages} 页`;
    updateCheckAll();
  }

  let pointerDownAt = null, pointerDownRowId = null;
  document.addEventListener('pointerdown', (e) => {
    pointerDownAt = { x: e.clientX, y: e.clientY };
    const row = e.target && e.target.closest ? e.target.closest('.file-row[data-id]') : null;
    pointerDownRowId = row ? row.dataset.id : null;
  }, true);
  const listBox = $('file-list');
  if (listBox) listBox.addEventListener('click', (e) => {
    if (e.target.closest && e.target.closest('.file-row[data-id]')) return;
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
    if (e.detail > 1 && Date.now() - lastSwitchAt < 600) return;
    if (state.current && state.current.id === item.id) { togglePlay(); return; }
    lastSwitchAt = Date.now();
    selectMedia(item, true);
  }
  function onRowDblClick(item) {
    if (state.selectMode) selectMedia(item, true);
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
      if (btn) { btn.textContent = isCur && playing ? '⏸' : '▶'; btn.title = isCur ? (playing ? '暂停' : '继续播放') : '播放此媒体'; }
    }
  }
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
    if ($('batch-hint')) $('batch-hint').textContent = state.checked.size ? 'Shift+点击 / Shift+↑↓ 可连选一段' : '单击勾选 · Shift 连选 · ↑↓ 移动 · 空格勾选 · Esc 退出';
    for (const btn of b.querySelectorAll('[data-batch], #batch-organize, #batch-delete, #batch-stars, #batch-tag-apply, #batch-name-apply')) {
      btn.disabled = state.checked.size === 0 || state.organizing;
    }
    if ($('batch-organize-watched')) $('batch-organize-watched').disabled = state.organizing;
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
    if (!ids.length) { toast('请先勾选媒体项'); return; }
    try {
      const r = await api('/api/media/batch', { method: 'POST', body: { ids, action: 'tag', tag } });
      const set = new Set(ids);
      for (const it of state.items) if (set.has(it.id)) it.org_tag = tag;
      if (state.current && set.has(state.current.id) && $('org-tag')) { $('org-tag').value = tag || defaultTag(state.current.rel_path); updatePreview(); }
      renderList();
      loadTags().catch(() => {});
      toast(tag ? `已为 ${r.updated || ids.length} 个媒体项设置分类「${tag}」` : `已清空 ${r.updated || ids.length} 个媒体项的分类`);
    } catch (e) { toast(e.message, true); }
  }
  async function applyBatchName() {
    const ids = orderedCheckedIDs();
    const tpl = ($('batch-name-input') ? $('batch-name-input').value : '').trim();
    if (!ids.length) { toast('请先勾选媒体项'); return; }
    if (!tpl) { toast('请先输入要批量设置的标题'); return; }
    const names = computeBatchNames(tpl, ids);
    try {
      const r = await api('/api/media/batch', { method: 'POST', body: { ids, action: 'name', names } });
      const byId = new Map(ids.map((id, k) => [id, names[k]]));
      for (const it of state.items) if (byId.has(it.id)) it.title = byId.get(it.id);
      if (state.current && byId.has(state.current.id) && $('org-name')) { $('org-name').value = byId.get(state.current.id); updatePreview(); }
      renderList();
      updateBatchNamePreview();
      toast(`已为 ${r.updated || ids.length} 个媒体项批量修改标题`);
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
    if (stars >= 1) stampAfterRate(item);
  }
  async function stampOne(item) {
    const isCur = !!state.current && state.current.id === item.id;
    if (isCur) {
      updatePreview();
      const r = await flushOrgMeta(item);
      if (!r) return false;
    } else {
      const r = await api('/api/media/' + item.id + '/org-meta', {
        method: 'POST',
        body: { tag: item.org_tag || defaultTag(item.rel_path), name: item.title && item.title !== '未命名' ? item.title : deriveTitle(item.name), suffix: !!item.random_suffix },
      });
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
      loadTags().catch(() => {});
      toast(`已评 ${item.rating} 星，保存分类「${item.org_tag}」/标题「${item.title}」并标为已看`);
    } catch (e) {
      renderList(); updatePlayerButtons();
      toast('已评分，但自动保存分类/标题/已看失败：' + e.message, true);
    }
  }
  async function stampBatchAfterRate(ids) {
    const byId = new Map(state.items.map(i => [i.id, i]));
    let ok = 0;
    for (const id of ids) {
      try {
        let it = byId.get(id);
        if (!it) it = await api('/api/media/' + id);
        if (it && await stampOne(it)) ok++;
      } catch { /* keep stamping the rest */ }
    }
    renderList(); updatePlayerButtons(); loadTags().catch(() => {});
    toast(`已为 ${ok} 个媒体项评分，并自动保存分类/标题、标记为已看`);
  }
  async function toggleWatched(item, explicit) {
    const next = explicit !== undefined ? explicit : !item.watched;
    const oldWatched = item.watched, oldPos = item.position;
    item.watched = next; if (!next) item.position = 0;
    if (state.current && state.current.id === item.id) flushOrgMeta(item);
    renderList(); updatePlayerButtons();
    try { await api('/api/media/' + item.id + '/watched', { method: 'POST', body: { watched: next } }); }
    catch (e) { item.watched = oldWatched; item.position = oldPos; renderList(); updatePlayerButtons(); toast(e.message, true); }
  }

  let activePlayer = $('video-player');
  function relDirOf(rel) { const s = rel || '', i = s.lastIndexOf('/'); return i >= 0 ? s.slice(0, i) : ''; }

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

  function syncStripEnabled() {
    const hasCur = !!state.current;
    for (const id of ['org-tag', 'org-name', 'org-meta-save', 'organize-btn', 'delete-btn', 'watched-toggle']) {
      if ($(id)) $(id).disabled = !hasCur || (id === 'organize-btn' && state.organizing);
    }
  }

  function applySavedPlayerSettings(player) {
    if (!player) return;
    const savedSpeed = Number(localStorage.getItem('rm.speed') || ($('speed-select') ? $('speed-select').value : '1')) || 1;
    const savedLoop = localStorage.getItem('rm.loop') === '1';
    if ($('speed-select')) $('speed-select').value = String(savedSpeed);
    if ($('loop-check')) $('loop-check').checked = savedLoop;
    player.playbackRate = savedSpeed;
    player.loop = savedLoop;
  }

  function selectMedia(item, autoplay = true) {
    if (!item || (item.kind !== 'video' && item.kind !== 'audio')) { toast('该媒体类型不支持内嵌播放'); return; }
    if (item.status === 'missing') { toast('源文件缺失，请重新扫描或检查挂载', true); return; }
    const wantPlay = autoplay !== false;
    const prevItem = state.current;
    const prevTagVal = $('org-tag') ? $('org-tag').value.trim() : '', prevNameVal = $('org-name') ? $('org-name').value.trim() : '';
    const pendingEdit = !!state.orgMetaTimer;
    clearTimeout(state.orgMetaTimer);
    if (prevItem && pendingEdit) flushOrgMeta(prevItem);
    const inheritMeta = !!(prevItem && prevItem.id !== item.id && prevItem.source_id === item.source_id
      && relDirOf(prevItem.rel_path) === relDirOf(item.rel_path) && !item.org_tag);
    const prev = activePlayer;
    destroyHls(true);
    activePlayer = item.kind === 'audio' ? $('audio-player') : $('video-player');
    if (prev && prev !== activePlayer) { prev.pause(); prev.removeAttribute('src'); prev.load(); prev.hidden = true; prev.dataset.mediaId = ''; }
    $('video-player').dataset.mediaId = ''; $('audio-player').dataset.mediaId = '';
    state.current = item; state.lastProgressSent = 0;
    $('empty-stage').hidden = true; $('decode-error').hidden = true;
    activePlayer.hidden = false; activePlayer.dataset.mediaId = String(item.id);
    activePlayer.style.width = ''; activePlayer.style.height = '';
    if (activePlayer.tagName === 'VIDEO') activePlayer.poster = thumbURL(item);
    activePlayer.src = streamURL(item.id);
    activePlayer.load();
    applySavedPlayerSettings(activePlayer);
    activePlayer.dataset.started = '0';
    updateResInfo(); updateBigPlay(); updateRowPlayState(); syncStripEnabled();

    activePlayer.onloadedmetadata = () => {
      applySavedPlayerSettings(activePlayer);
      if (activePlayer.tagName === 'VIDEO' && !activeHls && activePlayer.src.indexOf('variant=') === -1 && activePlayer.src.indexOf('/hls/') === -1 && activePlayer.videoWidth) {
        item._nativeW = activePlayer.videoWidth; item._nativeH = activePlayer.videoHeight;
      }
      api('/api/media/' + item.id + '/duration', { method: 'POST', body: { duration: activePlayer.duration || 0, width: activePlayer.videoWidth || 0, height: activePlayer.videoHeight || 0 } }).catch(() => {});
      if (item.position > 0 && activePlayer.duration && item.position < activePlayer.duration - 5) activePlayer.currentTime = item.position;
      else if (!wantPlay && activePlayer.tagName === 'VIDEO' && activePlayer.currentTime === 0) activePlayer.currentTime = 0.05;
      updateVideoFit(); updateResInfo(); updateBigPlay(); updateRowPlayState();
      if (wantPlay && activePlayer.paused) startPlayback();
    };
    activePlayer.onplaying = () => { activePlayer.dataset.started = '1'; sendProgress(item, activePlayer, true); updateBigPlay(); updateRowPlayState(); };
    activePlayer.ontimeupdate = () => { const now = Date.now(); if (now - state.lastProgressSent > 5000) { state.lastProgressSent = now; sendProgress(item, activePlayer, false); } };
    activePlayer.onpause = () => { if (activePlayer.dataset.mediaId) sendProgress(item, activePlayer, false, true); updateBigPlay(); updateRowPlayState(); };
    activePlayer.onended = () => {
      sendProgress(item, activePlayer, true, true);
      updateBigPlay(); updateRowPlayState();
      if (!activePlayer.loop && $('autoplay-next-check') && $('autoplay-next-check').checked) {
        moveRelative(1);
      }
    };
    activePlayer.onerror = () => { if (activePlayer.dataset.mediaId && activePlayer.src) $('decode-error').hidden = false; };
    if (wantPlay) startPlayback();

    $('now-name').textContent = item.name;
    $('now-meta').textContent = `${item.rel_path} · ${fmtSize(item.size)}${item.play_count ? ' · 已播 ' + item.play_count + ' 次' : ''}`;
    $('stage-download').href = streamURL(item.id, 'download=1');
    $('download-link').href = streamURL(item.id, 'download=1');
    if (inheritMeta) {
      $('org-tag').value = prevTagVal || defaultTag(item.rel_path);
      $('org-name').value = prevNameVal || deriveTitle(item.name);
    } else {
      const serverTag = item.org_tag || '', serverName = item.title || '';
      $('org-tag').value = serverTag || defaultTag(item.rel_path);
      $('org-name').value = serverName && serverName !== '未命名' ? serverName : deriveTitle(item.name);
    }
    if ($('org-dice')) {
      $('org-dice').checked = item.random_suffix !== undefined ? !!item.random_suffix : (localStorage.getItem('rm.dice') === '1');
    }
    updatePlayerButtons(); updatePlayerRating(); renderQuickTagChips(); renderList();
  }

  async function sendProgress(item, player, playing, force = false) {
    if (!player.dataset.mediaId) return;
    const dur = isFinite(player.duration) ? player.duration : item.duration || 0;
    try {
      const res = await api('/api/media/' + item.id + '/progress', {
        method: 'POST',
        body: { position: player.currentTime || 0, duration: dur, width: player.videoWidth || 0, height: player.videoHeight || 0, ended: force && player.ended, playing: !!playing },
      });
      const changed = item.watched !== res.watched;
      item.watched = res.watched;
      item.position = res.position;
      if (changed) renderList();
      updatePlayerButtons();
    } catch {}
  }

  function updatePlayerButtons() {
    if (!state.current || !$('watched-toggle')) return;
    const pct = watchPct(state.current);
    $('watched-toggle').textContent = state.current.watched ? '已看 ✓' : (state.current.position > 0 ? `在看 ${pct}% · 标已看` : '标为已看');
  }
  function updatePlayerRating() {
    if (!state.current) return;
    const os = $('org-stars');
    if (os) { clear(os); os.replaceChildren(...starsNode(state.current.rating, (s) => rateItem(state.current, s)).childNodes); }
    updatePreview();
  }

  function updatePreview() {
    const n = state.current ? (state.current.rating >= 1 ? state.current.rating : 0) : 4;
    const tag = $('org-tag') ? ($('org-tag').value.trim() || '未分类') : '未分类';
    const name = $('org-name') ? ($('org-name').value.trim() || '未命名') : '未命名';
    const ext = state.current ? state.current.ext : '.mp4';
    const dice = $('org-dice') && $('org-dice').checked ? '-xxxxxx' : '';
    if ($('name-preview')) $('name-preview').textContent = `${n}星-${tag}-${name}${dice}${ext}`;
    updateDstPreview();
  }

  let dstPreviewTimer = null;
  function updateDstPreview() {
    const box = $('dst-preview'); if (!box) return;
    const n = state.current ? (state.current.rating >= 1 ? state.current.rating : 0) : 4;
    const tag = $('org-tag') ? ($('org-tag').value.trim() || '未分类') : '未分类';
    const name = $('org-name') ? ($('org-name').value.trim() || '未命名') : '未命名';
    const ext = state.current ? String(state.current.ext || '.mp4') : '.mp4';
    const targetId = $('org-target') ? $('org-target').value : '';
    const subdir = $('org-subdir') ? $('org-subdir').value.trim() : '';
    const suffix = !!($('org-dice') && $('org-dice').checked);
    clearTimeout(dstPreviewTimer);
    dstPreviewTimer = setTimeout(async () => {
      try {
        const r = await api('/api/settings/preview-name', {
          method: 'POST',
          body: { target_id: targetId, subdir, stars: n, tag, name, ext: ext.replace(/^\./, ''), suffix },
        });
        if ($('name-preview') && r.name) $('name-preview').textContent = r.name;
        box.textContent = r.abs || r.path;
        const warn = $('dst-warn');
        if (warn) {
          const first = subdir.split('/').filter(Boolean)[0] || '';
          const tplSegs = String(r.subdir || '').split('/').filter(Boolean);
          const dup = !!first && (first === tag || tplSegs.includes(first));
          clear(warn);
          if (dup) {
            warn.append(`⚠ 附加子目录「${first}」与分类目录重复，会多套一层：`);
            warn.append(el('button', { type: 'button', class: 'link-btn', text: '清空', onclick: () => { $('org-subdir').value = ''; saveWorkspaceTarget(''); updatePreview(); } }));
          }
        }
      } catch (e) { box.textContent = `（预览失败：${e.message}）`; }
    }, 220);
  }

  function orgMetaBody(item) {
    return {
      tag: $('org-tag').value.trim() || defaultTag(item.rel_path),
      name: $('org-name').value.trim() || deriveTitle(item.name),
      suffix: !!($('org-dice') && $('org-dice').checked),
    };
  }
  function flushOrgMeta(item) {
    clearTimeout(state.orgMetaTimer);
    state.orgMetaTimer = null;
    if (!item) return Promise.resolve(null);
    return api('/api/media/' + item.id + '/org-meta', { method: 'POST', body: orgMetaBody(item) })
      .then((res) => {
        item.org_tag = res.org_tag;
        item.title = res.title;
        item.random_suffix = !!res.random_suffix;
        renderList();
        return res;
      })
      .catch((e) => { toast(e.message, true); return null; });
  }
  function saveOrgMetaNow(btn) {
    const item = state.current;
    if (!item) { toast('请先选择媒体项'); return; }
    updatePreview();
    const wasWatched = item.watched;
    flushOrgMeta(item).then(async (res) => {
      if (!res) return;
      if (!item.watched) {
        try {
          await api('/api/media/' + item.id + '/watched', { method: 'POST', body: { watched: true } });
          item.watched = true; updatePlayerButtons(); renderList();
        } catch (e) { toast('已保存分类和标题，但自动标已看失败：' + e.message, true); return; }
      }
      loadTags().catch(() => {});
      toast(wasWatched ? '已保存分类和标题（已看 ✓）' : '已保存分类和标题，并自动标记为已看');
      if (btn) { btn.textContent = '已保存 ✓'; setTimeout(() => { btn.textContent = '保存'; }, 1500); }
    });
  }
  function saveOrgMeta() {
    const item = state.current;
    if (!item || !$('org-tag') || !$('org-name')) return;
    clearTimeout(state.orgMetaTimer);
    state.orgMetaTimer = setTimeout(() => flushOrgMeta(item), 350);
  }

  function showShortcutsModal() {
    const rows = [
      ['J / ↓ · K / ↑', '切换下一个 / 上一个媒体（多选模式下移动光标）'],
      ['空格', '播放 / 暂停（多选模式下勾选光标行）'],
      ['← / →', '快退 / 快进 10 秒（Shift ±5 秒，Alt ±60 秒）'],
      ['1 – 5 / 0', '打 1–5 星评分 / 清除评分'],
      ['W', '切换当前媒体「已看 / 未看」'],
      ['O / Delete', '整理当前媒体 / 删除当前媒体'],
      ['F / L', '全屏播放 / 单曲循环开关'],
      ['V / + / -', '切换列表与海报卡片墙 / 放大缩小海报'],
      ['T / G', '影院宽屏模式 / 宽栏画廊模式'],
      ['M / Esc', '进入多选模式 / 退出多选或清空搜索'],
      ['/ / ?', '聚焦搜索框 / 打开快捷键说明'],
    ];
    const table = el('table', { class: 'shortcut-table' }, [
      el('tbody', {}, rows.map(([k, d]) => el('tr', {}, [
        el('td', {}, el('kbd', { text: k })),
        el('td', { text: d }),
      ]))),
    ]);
    const close = () => { wrap.remove(); document.removeEventListener('keydown', onKey); };
    const onKey = (e) => { if (e.key === 'Escape' || e.key === '?') { e.preventDefault(); close(); } };
    const wrap = el('div', { class: 'modal-backdrop', onclick: (e) => { if (e.target === wrap) close(); } }, [
      el('div', { class: 'modal', role: 'dialog', 'aria-modal': 'true' }, [
        el('div', { class: 'section-title' }, [
          el('h2', { text: '⌨ 工作区快捷键速查' }),
          el('button', { type: 'button', class: 'ghost small', text: '✕', onclick: close }),
        ]),
        table,
      ]),
    ]);
    document.body.appendChild(wrap);
    document.addEventListener('keydown', onKey);
  }

  // Workspace controls & listeners
  if ($('source-select')) {
    $('source-select').onchange = () => {
      state.source = $('source-select').value;
      state.dir = '';
      state.checked.clear();
      savePrefs();
      loadBrowse(true).catch(e => toast(e.message, true));
      loadTags().catch(() => {});
    };
    $('search-input').addEventListener('input', () => {
      clearTimeout(state.qTimer);
      state.qTimer = setTimeout(() => {
        state.q = $('search-input').value.trim();
        state.checked.clear();
        loadBrowse(true).catch(() => {});
      }, 220);
    });
    $('filter-select').onchange = () => {
      state.filter = $('filter-select').value;
      state.checked.clear();
      loadBrowse(true).catch(() => {});
    };
    $('sort-select').value = state.sort + ':' + state.order;
    $('sort-select').onchange = () => {
      const p = $('sort-select').value.split(':');
      state.sort = p[0]; state.order = p[1];
      savePrefs();
      loadBrowse(true).catch(() => {});
    };
    if ($('view-list-btn')) $('view-list-btn').onclick = () => setView('list');
    if ($('view-grid-btn')) $('view-grid-btn').onclick = () => setView('grid');
    if ($('zoom-out-btn')) $('zoom-out-btn').onclick = () => setZoom(state.zoom - 1);
    if ($('zoom-in-btn')) $('zoom-in-btn').onclick = () => setZoom(state.zoom + 1);
    if ($('theater-btn')) $('theater-btn').onclick = toggleTheater;
    if ($('gallery-expand-btn')) $('gallery-expand-btn').onclick = toggleGallery;
    if ($('shortcuts-btn')) $('shortcuts-btn').onclick = showShortcutsModal;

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
    for (const b of document.querySelectorAll('[data-batch]')) {
      b.onclick = async () => {
        try {
          await api('/api/media/batch', { method: 'POST', body: { ids: [...state.checked], action: 'watched', watched: b.dataset.batch === 'seen' } });
          await loadSources(); await loadBrowse();
        } catch (e) { toast(e.message, true); }
      };
    }
    $('batch-stars').onchange = async () => {
      const val = $('batch-stars').value; if (val === '') return;
      const ids = [...state.checked];
      try {
        await api('/api/media/batch', { method: 'POST', body: { ids, action: 'rate', stars: Number(val) } });
        $('batch-stars').value = '';
        await loadBrowse();
      } catch (e) { toast(e.message, true); return; }
      if (Number(val) >= 1) await stampBatchAfterRate(ids);
    };
    $('prev-page').onclick = () => { if (state.page > 1) { state.page--; loadBrowse().catch(() => {}); } };
    $('next-page').onclick = () => { if (state.page * state.pageSize < state.total) { state.page++; loadBrowse().catch(() => {}); } };
    $('scan-btn').onclick = async () => {
      try {
        await api('/api/scan', { method: 'POST', body: { source: state.source } });
        toast('已开始扫描');
        pollScan();
      } catch (e) { toast(e.message, true); }
    };

    const savedSpeed = localStorage.getItem('rm.speed');
    if (savedSpeed && $('speed-select')) $('speed-select').value = savedSpeed;
    $('speed-select').onchange = () => {
      localStorage.setItem('rm.speed', $('speed-select').value);
      if (activePlayer) activePlayer.playbackRate = Number($('speed-select').value);
    };
    if ($('loop-check')) {
      $('loop-check').checked = localStorage.getItem('rm.loop') === '1';
      $('loop-check').onchange = () => {
        localStorage.setItem('rm.loop', $('loop-check').checked ? '1' : '0');
        $('video-player').loop = $('loop-check').checked;
        $('audio-player').loop = $('loop-check').checked;
      };
    }
    if ($('autoplay-next-check')) {
      $('autoplay-next-check').checked = localStorage.getItem('rm.autoplayNext') === '1';
      $('autoplay-next-check').onchange = () => {
        localStorage.setItem('rm.autoplayNext', $('autoplay-next-check').checked ? '1' : '0');
      };
    }
    $('fullscreen-btn').onclick = () => {
      if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
      else if ($('player-box').requestFullscreen) $('player-box').requestFullscreen();
    };
    if ($('big-play')) $('big-play').onclick = () => { if (activePlayer && state.current) startPlayback(); };
    if (typeof ResizeObserver !== 'undefined' && $('player-box')) new ResizeObserver(() => updateVideoFit()).observe($('player-box'));
    window.addEventListener('resize', updateVideoFit);
    document.addEventListener('fullscreenchange', updateVideoFit);
    $('watched-toggle').onclick = () => { if (state.current) toggleWatched(state.current); };
    $('prev-btn').onclick = () => moveRelative(-1);
    $('next-btn').onclick = () => moveRelative(1);

    $('org-tag').addEventListener('input', () => { updatePreview(); renderQuickTagChips(); saveOrgMeta(); });
    $('org-name').addEventListener('input', () => { updatePreview(); saveOrgMeta(); });
    for (const id of ['org-tag', 'org-name']) {
      $(id).addEventListener('keydown', (e) => {
        if (e.key === 'Enter') { e.preventDefault(); saveOrgMetaNow($('org-meta-save')); e.target.blur(); }
      });
    }
    if ($('org-meta-save')) $('org-meta-save').onclick = () => saveOrgMetaNow($('org-meta-save'));
    $('org-dice').checked = localStorage.getItem('rm.dice') === '1';
    $('org-dice').addEventListener('change', () => {
      localStorage.setItem('rm.dice', $('org-dice').checked ? '1' : '0');
      updatePreview();
      saveOrgMeta();
    });
    if ($('org-target')) $('org-target').onchange = () => { localStorage.setItem('rm.target', $('org-target').value); restoreWorkspaceTargetSubdir(); updatePreview(); };
    if ($('org-subdir')) $('org-subdir').addEventListener('input', () => { saveWorkspaceTarget($('org-subdir').value); updatePreview(); });
    if ($('org-subdir-browse')) $('org-subdir-browse').onclick = () => {
      if (!window.RMPathPicker || !$('org-target').value) { toast('请先选择整理目标'); return; }
      window.RMPathPicker.open({
        targetId: $('org-target').value, mode: 'subdir', initialRel: $('org-subdir').value, title: '选择或新建目标子目录',
        onChoose: (rel) => { $('org-subdir').value = rel; saveWorkspaceTarget(rel); updatePreview(); toast(rel ? '已选中子目录：' + rel : '已选中目标根目录'); },
      });
    };

    initTranscodeUI();
    if ($('organize-btn')) $('organize-btn').onclick = () => organizeFromWorkspace(state.current ? [state.current.id] : []);
    if ($('delete-btn')) $('delete-btn').onclick = () => deleteFromWorkspace();
    if ($('batch-organize')) $('batch-organize').onclick = () => organizeFromWorkspace([...state.checked]);
    if ($('batch-organize-watched')) $('batch-organize-watched').onclick = organizeWatchedFromWorkspace;
    if ($('batch-delete')) $('batch-delete').onclick = () => deleteBatchFromWorkspace();

    const splitter = $('splitter'), workspace = $('workspace');
    if (localStorage.getItem('rm.listWidth')) workspace.style.setProperty('--list-width', localStorage.getItem('rm.listWidth'));
    let dragging = false;
    splitter.addEventListener('pointerdown', e => { dragging = true; splitter.setPointerCapture(e.pointerId); });
    splitter.addEventListener('pointermove', e => {
      if (!dragging) return;
      const r = workspace.getBoundingClientRect();
      const pct = Math.min(62, Math.max(20, (e.clientX - r.left) / r.width * 100));
      workspace.style.setProperty('--list-width', pct + '%');
    });
    splitter.addEventListener('pointerup', () => { dragging = false; localStorage.setItem('rm.listWidth', workspace.style.getPropertyValue('--list-width')); });
    splitter.addEventListener('dblclick', () => { workspace.style.removeProperty('--list-width'); localStorage.removeItem('rm.listWidth'); updateVideoFit(); });

    applyWorkspaceLayout();
    syncStripEnabled();
  }

  function moveRelative(step) {
    if (!state.items.length) return;
    let idx = state.current ? state.items.findIndex(i => i.id === state.current.id) : -1;
    idx = (idx + step + state.items.length) % state.items.length;
    selectMedia(state.items[idx], true);
  }

  async function pollScan() {
    if (state.scanning) return;
    try {
      const s = await api('/api/scan/status');
      state.scanning = !!s.running;
      updateGlobalScanBadge(s);
      if (!s.running) return;
    } catch { return; }
    // Fallback polling only if SSE isn't connected; if SSE is alive it updates instantaneously.
    const t = setInterval(async () => {
      if (!state.scanning) { clearInterval(t); return; }
      try {
        const s = await api('/api/scan/status');
        updateGlobalScanBadge(s);
        if (!s.running) {
          clearInterval(t);
          state.scanning = false;
          await loadSources();
          await loadBrowse();
          loadTags().catch(() => {});
        }
      } catch { clearInterval(t); state.scanning = false; }
    }, 1500);
  }

  if ('serviceWorker' in navigator && location.protocol === 'https:') {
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
      // Do not handle shortcuts when a modal dialog is open.
      if (document.querySelector('.modal-backdrop')) return;
      const tag = (e.target.tagName || '').toLowerCase();
      if ((tag === 'input' && e.target.type !== 'checkbox') || tag === 'select' || tag === 'textarea') {
        if (e.key === 'Escape') {
          if (e.target.id === 'search-input' && e.target.value) {
            e.target.value = '';
            state.q = '';
            loadBrowse(true).catch(() => {});
          }
          e.target.blur();
        }
        return;
      }
      if (state.selectMode) {
        if (e.key === 'Escape') { e.preventDefault(); setSelectMode(false); return; }
        if (e.key === 'ArrowDown' || e.key === 'j') { e.preventDefault(); moveFocus(1, e.shiftKey); return; }
        if (e.key === 'ArrowUp' || e.key === 'k') { e.preventDefault(); moveFocus(-1, e.shiftKey); return; }
        if (e.key === ' ' || e.key === 'Enter') {
          if (tag === 'input' && e.target.type === 'checkbox') return;
          e.preventDefault(); toggleFocusRow(e.shiftKey); return;
        }
        if ((e.key === 'a' || e.key === 'A') && (e.ctrlKey || e.metaKey)) { e.preventDefault(); toggleAllPage(); return; }
      }
      // Never hijack browser Ctrl/Cmd/Alt shortcuts (Ctrl+F, Ctrl+W, Ctrl+1..5, etc.).
      if (e.ctrlKey || e.metaKey) return;
      if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') {
        if (!state.current || !activePlayer || !Number.isFinite(activePlayer.duration)) return;
        e.preventDefault();
        const step = e.altKey ? 60 : (e.shiftKey ? 5 : 10);
        const dir = e.key === 'ArrowRight' ? 1 : -1;
        activePlayer.currentTime = Math.min(activePlayer.duration, Math.max(0, (activePlayer.currentTime || 0) + dir * step));
        return;
      }
      if (e.altKey) return;
      if (e.key === '?') { e.preventDefault(); showShortcutsModal(); return; }
      if (e.key === 'm' || e.key === 'M') { e.preventDefault(); setSelectMode(!state.selectMode); return; }
      if (e.key === 'v' || e.key === 'V') { e.preventDefault(); setView(state.view === 'grid' ? 'list' : 'grid'); return; }
      if (e.key === 't' || e.key === 'T') { e.preventDefault(); toggleTheater(); return; }
      if (e.key === 'g' || e.key === 'G') { e.preventDefault(); toggleGallery(); return; }
      if ((e.key === '+' || e.key === '=') && state.view === 'grid') { e.preventDefault(); setZoom(state.zoom + 1); return; }
      if ((e.key === '-' || e.key === '_') && state.view === 'grid') { e.preventDefault(); setZoom(state.zoom - 1); return; }
      if (e.key === '/') { e.preventDefault(); $('search-input').focus(); }
      else if (e.key === 'ArrowDown' || e.key === 'j') { e.preventDefault(); moveRelative(1); }
      else if (e.key === 'ArrowUp' || e.key === 'k') { e.preventDefault(); moveRelative(-1); }
      else if (e.key === ' ') { e.preventDefault(); togglePlay(); }
      else if (e.key === 'f' || e.key === 'F') { e.preventDefault(); $('fullscreen-btn').click(); }
      else if (e.key === 'l' || e.key === 'L') { e.preventDefault(); if ($('loop-check')) { $('loop-check').checked = !$('loop-check').checked; $('loop-check').dispatchEvent(new Event('change')); toast($('loop-check').checked ? '已开启单曲循环' : '已关闭单曲循环'); } }
      else if (e.key === 'w' || e.key === 'W') { if (state.current) toggleWatched(state.current); }
      else if (e.key === 'o' || e.key === 'O') { if (state.current && !state.organizing) organizeFromWorkspace([state.current.id]); }
      else if (e.key === 'Delete') { if (state.current) deleteFromWorkspace(); }
      else if (/^[0-5]$/.test(e.key)) { if (state.current) rateItem(state.current, Number(e.key)); }
    });
    window.addEventListener('pagehide', () => {
      if (state.current && activePlayer && activePlayer.dataset.mediaId) {
        navigator.sendBeacon(base + '/api/media/' + state.current.id + '/progress', new Blob([JSON.stringify({
          position: activePlayer.currentTime, duration: activePlayer.duration || 0, playing: !activePlayer.paused,
        })], { type: 'application/json' }));
      }
    });
    (async () => {
      try {
        await loadSources();
        await Promise.all([loadBrowse(), loadTags()]);
        pollScan();
        updatePreview();
      } catch (e) { toast(e.message, true); }
    })();
  }

  function confirmModal(title, message, okText = '确认') {
    return new Promise(resolve => {
      let settled = false;
      const close = (v) => {
        if (settled) return;
        settled = true;
        document.removeEventListener('keydown', onKey);
        wrap.remove();
        resolve(v);
      };
      const onKey = (e) => {
        if (e.key === 'Escape') { e.preventDefault(); close(false); }
      };
      const okBtn = el('button', { type: 'button', text: okText, onclick: () => close(true) });
      const wrap = el('div', { class: 'modal-backdrop', onclick: (e) => { if (e.target === wrap) close(false); } }, [
        el('div', { class: 'modal', role: 'dialog', 'aria-modal': 'true' }, [
          el('h2', { text: title }),
          el('p', { text: message }),
          el('div', { class: 'modal-actions' }, [
            el('button', { type: 'button', class: 'ghost', text: '取消', onclick: () => close(false) }),
            okBtn,
          ]),
        ]),
      ]);
      document.body.appendChild(wrap);
      document.addEventListener('keydown', onKey);
      okBtn.focus();
    });
  }

  function showLiveJob(text, pct) {
    const bar = $('live-job-bar'), txt = $('live-job-text'), fill = $('live-job-fill');
    if (!bar) return;
    if (!text) { bar.hidden = true; return; }
    bar.hidden = false;
    if (txt) txt.textContent = text;
    if (fill) fill.style.width = `${Math.min(100, Math.max(0, Math.round(pct || 0)))}%`;
  }

  function waitForBatch(batchId) {
    return new Promise((resolve, reject) => {
      let finished = false;
      const finish = (b) => {
        if (finished) return;
        finished = true;
        clearInterval(pollTimer);
        clearTimeout(hardTimer);
        showLiveJob('', 0);
        resolve(b);
      };
      onSSE('organize', (ev) => {
        if (finished || Number(ev.batch_id) !== Number(batchId)) return;
        const total = Number(ev.total) || 1;
        const done = Number(ev.done || (Number(ev.ok || 0) + Number(ev.fail || 0)));
        if (ev.status === 'running') {
          showLiveJob(`正在整理批次 #${batchId}：${done}/${total}（成功 ${ev.ok || 0}，失败 ${ev.fail || 0}）`, (done / total) * 100);
        } else {
          finish({ status: ev.status, ok_count: ev.ok || 0, fail_count: ev.fail || 0, total });
        }
      });
      const pollTimer = setInterval(async () => {
        if (finished) return;
        try {
          const d = await api('/api/organize/batches/' + batchId);
          const b = d.batch;
          const total = b.total || 1;
          const done = (b.ok_count || 0) + (b.fail_count || 0);
          if (b.status === 'running') {
            showLiveJob(`正在整理批次 #${batchId}：${done}/${total}（成功 ${b.ok_count || 0}，失败 ${b.fail_count || 0}）`, (done / total) * 100);
          } else {
            finish(b);
          }
        } catch (err) {
          if (!finished) { finished = true; clearInterval(pollTimer); clearTimeout(hardTimer); showLiveJob('', 0); reject(err); }
        }
      }, 900);
      const hardTimer = setTimeout(() => {
        if (!finished) { finished = true; clearInterval(pollTimer); showLiveJob('', 0); reject(new Error('整理状态查询超时，请到整理中心查看批次进度')); }
      }, 600000);
    });
  }

  async function organizeFromWorkspace(ids) {
    if (state.organizing) return;
    if (!ids.length) { toast('请先选择媒体项'); return; }
    const isCurrentSingle = ids.length === 1 && !!state.current && state.current.id === ids[0];
    const targetName = $('org-target').selectedOptions[0] ? $('org-target').selectedOptions[0].textContent : '';
    const subdir = $('org-subdir').value.trim();
    const payload = {
      target_id: $('org-target').value, ids, subdir,
      suffix: !!($('org-dice') && $('org-dice').checked),
      confirm: false,
    };
    if (isCurrentSingle) {
      payload.stars = state.current.rating >= 1 ? state.current.rating : 0;
      payload.tag = $('org-tag').value.trim();
      payload.name = $('org-name').value.trim();
    }
    state.organizing = true;
    syncStripEnabled();
    updateBatchBar();
    try {
      let res;
      try { res = await api('/api/organize/run', { method: 'POST', body: payload }); }
      catch (e) {
        if (!e.data || !e.data.need_confirm) throw e;
        const dstHint = isCurrentSingle && $('dst-preview') ? `\n落点：${$('dst-preview').textContent}` : '';
        const ok = await confirmModal('确认整理', `将整理 ${e.data.count || ids.length} 个媒体项到目标「${targetName}」${subdir ? ' / ' + subdir : ''}。${dstHint}`, '开始整理');
        if (!ok) return;
        payload.confirm = true;
        res = await api('/api/organize/run', { method: 'POST', body: payload });
      }
      const prevIdx = state.current ? state.items.findIndex(i => i.id === state.current.id) : state.items.findIndex(i => i.id === ids[0]);
      showLiveJob(`整理已启动 #${res.batch_id}…`, 5);
      const b = await waitForBatch(res.batch_id);
      toast(`整理完成：${b.ok_count} 成功，${b.fail_count} 失败`, b.fail_count > 0);
      state.checked.clear();
      await loadSources();
      await loadBrowse();
      ensureCurrentListed(prevIdx);
    } catch (e) { toast(e.message, true); }
    finally {
      state.organizing = false;
      syncStripEnabled();
      updateBatchBar();
    }
  }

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

  function ensureCurrentListed(preferredIdx = -1) {
    if (!state.current) return;
    if (state.items.some(i => i.id === state.current.id)) return;
    const playable = state.items.filter(i => !i.organized && i.status !== 'missing' && (i.kind === 'video' || i.kind === 'audio'));
    let next = null;
    if (preferredIdx >= 0 && state.items.length) {
      const clamped = Math.min(preferredIdx, state.items.length - 1);
      const cand = state.items[clamped];
      if (cand && !cand.organized && cand.status !== 'missing' && (cand.kind === 'video' || cand.kind === 'audio')) next = cand;
    }
    if (!next) next = playable[0] || null;
    if (next) { selectMedia(next, true); return; }
    destroyHls(true);
    if (activePlayer) {
      activePlayer.pause(); activePlayer.removeAttribute('src'); activePlayer.load(); activePlayer.hidden = true; activePlayer.dataset.mediaId = '';
    }
    state.current = null;
    $('empty-stage').hidden = false; $('decode-error').hidden = true;
    $('now-name').textContent = '选择一个媒体项开始';
    $('now-meta').textContent = '单击即播放，再次单击暂停/继续';
    syncStripEnabled(); updateBigPlay(); updateResInfo(); renderList();
  }

  async function organizeWatchedFromWorkspace() {
    if (state.organizing) return;
    if (!state.source) { toast('请先选择来源目录'); return; }
    const targetId = $('org-target') ? $('org-target').value : '';
    if (!targetId) { toast('请先选择整理目标'); return; }
    let ids = [];
    try { ids = await watchedIDsInScope(); } catch (e) { toast(e.message, true); return; }
    if (!ids.length) { toast('当前目录没有已看的媒体项'); return; }
    const targetName = $('org-target').selectedOptions[0] ? $('org-target').selectedOptions[0].textContent : targetId;
    const subdir = $('org-subdir') ? $('org-subdir').value.trim() : '';
    const ok = await confirmModal('确认整理已观看', `将整理当前目录 ${ids.length} 个已看媒体项到目标「${targetName}」${subdir ? ' / ' + subdir : ''}。`, '开始整理');
    if (!ok) return;
    state.organizing = true;
    syncStripEnabled();
    updateBatchBar();
    const prevIdx = state.current ? state.items.findIndex(i => i.id === state.current.id) : 0;
    const payload = { target_id: targetId, ids, subdir, suffix: !!($('org-dice') && $('org-dice').checked), confirm: true };
    try {
      const res = await api('/api/organize/run', { method: 'POST', body: payload });
      showLiveJob(`整理已启动 #${res.batch_id}…`, 5);
      const b = await waitForBatch(res.batch_id);
      toast(`整理完成：${b.ok_count} 成功，${b.fail_count} 失败`, b.fail_count > 0);
    } catch (e) { toast(e.message, true); }
    finally {
      state.organizing = false;
      state.checked.clear();
      await loadSources().catch(() => {});
      await loadBrowse().catch(() => {});
      ensureCurrentListed(prevIdx);
      syncStripEnabled();
      updateBatchBar();
    }
  }

  async function deleteFromWorkspace() {
    if (!state.current) { toast('请先选择媒体项'); return; }
    const item = state.current;
    const prevIdx = state.items.findIndex(i => i.id === item.id);
    try {
      try { await api('/api/media/' + item.id, { method: 'DELETE' }); }
      catch (e) {
        if (!e.data || !e.data.need_confirm) throw e;
        const ok = await confirmModal('确认彻底删除', `将永久删除磁盘文件「${item.name}」（${fmtSize(item.size)}），删除后不可恢复。`, '彻底删除');
        if (!ok) return;
        await api('/api/media/' + item.id + '?confirm=1', { method: 'DELETE' });
      }
      toast('已删除 ' + item.name);
      state.checked.delete(item.id);
      await loadSources();
      await loadBrowse();
      ensureCurrentListed(prevIdx);
    } catch (e) { toast(e.message, true); }
  }

  async function deleteBatchFromWorkspace() {
    const ids = [...state.checked]; if (!ids.length) return;
    const prevIdx = state.current ? state.items.findIndex(i => i.id === state.current.id) : 0;
    try {
      const body = { ids, action: 'delete', confirm: false };
      try { await api('/api/media/batch', { method: 'POST', body }); }
      catch (e) {
        if (!e.data || !e.data.need_confirm) throw e;
        const ok = await confirmModal('确认批量彻底删除', `将永久删除 ${e.data.count || ids.length} 个磁盘文件（${fmtSize(e.data.total_size || 0)}），删除后不可恢复。`, '全部删除');
        if (!ok) return;
        body.confirm = true; await api('/api/media/batch', { method: 'POST', body });
      }
      toast('已删除所选媒体项');
      state.checked.clear();
      await loadSources();
      await loadBrowse();
      ensureCurrentListed(prevIdx);
    } catch (e) { toast(e.message, true); }
  }

  async function initTranscodeUI() {
    try {
      const s = await api('/api/settings');
      const tc = (s.config || s).transcode || {};
      if (tc.enabled && $('transcode-btn')) {
        $('transcode-btn').hidden = false;
        $('transcode-profile').hidden = false;
        $('decode-transcode-btn').hidden = false;
      } else if ($('decode-transcode-btn')) {
        $('decode-transcode-btn').hidden = true;
      }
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
    if (!state.current) { toast('请先选择媒体项'); return; }
    if (activePlayer.tagName !== 'VIDEO') { toast('仅视频支持转码播放'); return; }
    const mediaID = state.current.id; const myToken = ++transcodeToken;
    const btn = $('transcode-btn'); const origText = '转码播放';
    const resumeTime = Number.isFinite(activePlayer.currentTime) && activePlayer.currentTime > 1 ? activePlayer.currentTime : 0;
    const hlsUrl = base + '/api/media/' + mediaID + '/hls/' + encodeURIComponent(profile) + '/index.m3u8';
    btn.disabled = true; btn.textContent = '连接实时流…';
    try {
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
          manifestLoadingMaxRetry: 3,
          levelLoadingMaxRetry: 3,
          fragLoadingMaxRetry: 3,
          manifestLoadingTimeOut: 20000,
          levelLoadingTimeOut: 20000,
          fragLoadingTimeOut: 45000,
        });
        activeHls = hls;
        hls.attachMedia(activePlayer);
        hls.on(window.Hls.Events.MEDIA_ATTACHED, () => { hls.loadSource(hlsUrl); });
        hls.on(window.Hls.Events.MANIFEST_PARSED, () => {
          if (myToken !== transcodeToken) return;
          applySavedPlayerSettings(activePlayer);
          activePlayer.play().catch(() => {});
          toast('已切换为 ' + profile + ' 实时转码流');
        });
        hls.on(window.Hls.Events.ERROR, (_, data) => {
          if (!data || !data.fatal) return;
          if (data.type === window.Hls.ErrorTypes.NETWORK_ERROR) hls.startLoad();
          else if (data.type === window.Hls.ErrorTypes.MEDIA_ERROR) hls.recoverMediaError();
          else {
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
        await api('/api/media/' + mediaID + '/transcode', { method: 'POST', body: { profile } });
        while (myToken === transcodeToken) {
          const st = await api('/api/media/' + mediaID + '/transcode?profile=' + encodeURIComponent(profile));
          btn.textContent = '转码中 ' + Math.round(st.progress || 0) + '%';
          if (st.status === 'done') {
            if (!state.current || state.current.id !== mediaID) break;
            activePlayer.src = streamURL(mediaID, 'variant=' + encodeURIComponent(profile));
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

  window.RM = { api, el, clear, toast, fmtSize, fmtTime, starsNode, state, loadSources, updatePreview, confirmModal, applyTheme, onSSE };
})();
