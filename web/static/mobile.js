/* Mobile PWA (/m): clean file-list home, gesture-ready player sheet, infinite load-more, SSE progress. */
(() => {
  'use strict';
  const RM = window.RM;
  const apiClient = window.RMAPI || null;
  if (!RM || !document.getElementById('m-open-tools')) return;
  const $ = (id) => document.getElementById(id);
  const { api, el, clear, toast, fmtSize, fmtTime, starsNode } = RM;
  const base = apiClient ? apiClient.apiBase : (document.body.dataset.base || '');
  const appBase = apiClient ? apiClient.appBase : base;

  let cfg = null, sources = [], targets = [], items = [], dirs = [], current = null, active = null;
  let source = localStorage.getItem('rm.m.source') || '';
  let dir = '', filter = '', query = '', page = 1, total = 0;
  const pageSize = 100;
  let sort = localStorage.getItem('rm.m.sort') || 'name';
  let order = localStorage.getItem('rm.m.order') || 'asc';
  let searchTimer = null, orgMetaTimer = null, listSeq = 0;

  function deriveTitle(name) {
    const stem = (name || '').replace(/\.[^.]+$/, '').trim();
    const stripped = stem.replace(/^-?\d+_\d+_(?:\d+_?)?/, '').trim();
    const short = stripped.replace(/\s*\(\d+\)$/, '').trim();
    return short || stripped || stem || '未命名';
  }
  function defaultTag(rel) { const parts = (rel || '').split('/'); return parts.length > 1 ? parts[parts.length - 2] : '未分类'; }
  function subdirMap() { try { return JSON.parse(localStorage.getItem('rm.m.subdirs') || '{}') || {}; } catch { return {}; } }
  function streamURL(id, q = '') {
    if (apiClient && apiClient.streamURL) return apiClient.streamURL(id, q);
    return `${base}/api/media/${id}/stream${q ? (q.startsWith('?') ? q : '?' + q) : ''}`;
  }
  function thumbURL(item) {
    if (apiClient && apiClient.thumbURL) return apiClient.thumbURL(item.id, item.mtime);
    return `${base}/api/media/${item.id}/thumb?v=${encodeURIComponent(String(item.mtime || 0))}`;
  }
  function watchPct(it) {
    if (!it || !it.duration || it.duration <= 0 || !it.position || it.position <= 0) return 0;
    return Math.min(100, Math.max(1, Math.round((it.position / it.duration) * 100)));
  }

  async function loadTags() {
    try {
      const q = source ? `?source=${encodeURIComponent(source)}&limit=50` : '?limit=50';
      const d = await api('/api/tags' + q);
      const dl = $('m-tag-list');
      if (dl) {
        clear(dl);
        for (const t of (d.items || [])) dl.appendChild(el('option', { value: t.tag }));
      }
    } catch {}
  }

  async function init() {
    const [settingsData, srcList, tgtList] = await Promise.all([api('/api/settings'), api('/api/sources'), api('/api/targets')]);
    cfg = settingsData.config || settingsData;
    sources = srcList; targets = tgtList;
    const sel = $('m-source');
    clear(sel);
    for (const s of sources.filter((x) => x.enabled)) sel.appendChild(el('option', { value: s.id, text: `${s.name} (${s.total})` }));
    if (!sources.some((s) => s.id === source && s.enabled)) source = sources.length ? (sources.find((x) => x.enabled) || {}).id || '' : '';
    sel.value = source;

    for (const targetSel of [$('m-target'), $('m-root-target')]) {
      clear(targetSel);
      for (const t of targets) targetSel.appendChild(el('option', { value: t.id, text: t.name }));
      const savedT = localStorage.getItem('rm.m.target');
      const defT = cfg && cfg.organize && cfg.organize.default_target;
      if (savedT && targets.some((t) => t.id === savedT)) targetSel.value = savedT;
      else if (defT && targets.some((t) => t.id === defT)) targetSel.value = defT;
      else targetSel.value = targets.length ? targets[0].id : '';
    }
    if ($('m-sort')) $('m-sort').value = `${sort}:${order}`;
    if ($('m-speed')) $('m-speed').value = localStorage.getItem('rm.m.speed') || '1';
    if ($('m-loop')) $('m-loop').checked = localStorage.getItem('rm.m.loop') === '1';
    if ($('m-dice')) $('m-dice').checked = localStorage.getItem('rm.m.dice') === '1';
    updateTargetRoot(); restoreSubdir(); renderStars(); updatePreview();
    await Promise.all([loadList(true), loadTags()]);
  }

  // Real-time SSE updates for scan completion on mobile
  if (RM.onSSE) {
    RM.onSSE('scan', (st, wasRunning) => {
      if ($('m-org-status')) $('m-org-status').textContent = st.running ? `正在扫描… 已发现 ${st.seen || 0}` : (st.error || '');
      if (wasRunning && !st.running) {
        loadList(true).catch(() => {});
        loadTags().catch(() => {});
      }
    });
  }

  // Source, search, filter chips, sort, refresh
  $('m-source').onchange = () => { source = $('m-source').value; dir = ''; localStorage.setItem('rm.m.source', source); loadList(true); loadTags(); };
  $('m-search').addEventListener('input', () => { clearTimeout(searchTimer); searchTimer = setTimeout(() => { query = $('m-search').value.trim(); loadList(true); }, 220); });
  if ($('m-sort')) {
    $('m-sort').onchange = () => {
      const [s, o] = $('m-sort').value.split(':');
      sort = s || 'name'; order = o || 'asc';
      localStorage.setItem('rm.m.sort', sort); localStorage.setItem('rm.m.order', order);
      loadList(true);
    };
  }
  if ($('m-refresh')) $('m-refresh').onclick = () => { loadList(true).then(() => toast('列表已刷新')).catch((e) => toast(e.message, true)); };
  for (const chip of document.querySelectorAll('.m-chip')) {
    chip.addEventListener('click', () => {
      for (const c of document.querySelectorAll('.m-chip')) c.classList.toggle('active', c === chip);
      filter = chip.dataset.filter || '';
      loadList(true);
    });
  }

  function saveSubdir() {
    const id = $('m-target').value, v = $('m-subdir').value;
    localStorage.setItem('rm.m.target', id);
    localStorage.setItem('rm.m.subdir', v);
    const map = subdirMap(); map[id] = v;
    localStorage.setItem('rm.m.subdirs', JSON.stringify(map));
    syncTargetSelects(id);
  }
  function restoreSubdir() {
    const map = subdirMap(), id = $('m-target').value;
    $('m-subdir').value = Object.prototype.hasOwnProperty.call(map, id) ? map[id] : (localStorage.getItem('rm.m.subdir') || '');
  }
  function syncTargetSelects(id) {
    for (const sid of ['m-target', 'm-root-target']) if ($(sid).value !== id) $(sid).value = id;
  }
  $('m-target').onchange = () => { syncTargetSelects($('m-target').value); restoreSubdir(); saveSubdir(); updatePreview(); };
  $('m-subdir').addEventListener('input', () => { saveSubdir(); updatePreview(); });
  $('m-root-target').onchange = () => { syncTargetSelects($('m-root-target').value); updateTargetRoot(); };

  async function loadList(reset = true) {
    const seq = ++listSeq;
    if (reset) page = 1;
    const params = new URLSearchParams({ source, path: dir, q: query, filter, sort, dir: order, page: String(page), page_size: String(pageSize) });
    const data = await api(`/api/browse?${params.toString()}`);
    if (seq !== listSeq) return;
    const fetched = (data.items || []).filter((it) => it.status !== 'missing');
    if (reset) {
      items = fetched;
      dirs = data.dirs || [];
    } else {
      const seen = new Set(items.map((x) => x.id));
      for (const it of fetched) if (!seen.has(it.id)) items.push(it);
    }
    total = data.total || items.length;
    renderBreadcrumb(); renderList();
    $('m-summary').textContent = `${items.length}/${total} 个`;
    const lm = $('m-load-more');
    if (lm) {
      const hasMore = page * pageSize < total;
      lm.hidden = !hasMore;
      lm.textContent = `加载更多（剩余约 ${Math.max(0, total - items.length)} 个）`;
    }
  }
  if ($('m-load-more')) $('m-load-more').onclick = () => { page++; loadList(false).catch((e) => toast(e.message, true)); };

  function renderBreadcrumb() {
    const box = clear($('m-breadcrumb'));
    box.appendChild(el('button', { class: 'crumb-btn', text: '根目录', onclick: () => goDir('') }));
    let acc = '';
    for (const part of dir ? dir.split('/') : []) {
      acc = acc ? `${acc}/${part}` : part;
      const full = acc;
      box.appendChild(el('span', { class: 'muted', text: '/' }));
      box.appendChild(el('button', { class: 'crumb-btn', text: part, onclick: () => goDir(full) }));
    }
  }
  function goDir(d) { dir = d; loadList(true).catch((e) => toast(e.message, true)); }

  function renderList() {
    const box = clear($('m-list'));
    for (const d of dirs) {
      box.appendChild(el('button', { type: 'button', class: 'm-dir-row', onclick: () => goDir(d) }, [
        el('span', { text: `📁 ${d.split('/').pop()}` }), el('span', { class: 'muted', text: '›' }),
      ]));
    }
    for (const it of items) {
      let badgeCls = 'm-badge', badgeText = '未看';
      if (it.watched) { badgeCls += ' ok'; badgeText = '已看'; }
      else if (it.position > 0) { const pct = watchPct(it); badgeCls += ' warn'; badgeText = pct > 0 ? `在看 ${pct}%` : '在看'; }
      const meta = el('div', { class: 'm-item-meta' }, [
        el('span', { class: badgeCls, text: badgeText }),
        el('span', { text: fmtSize(it.size) }),
      ]);
      if (it.duration) meta.appendChild(el('span', { text: fmtTime(it.duration) }));
      if (it.organized) meta.appendChild(el('span', { class: 'm-badge', text: '已整理' }));
      const sub = el('div', { class: 'm-item-sub' }, [
        meta,
        it.rating ? el('span', { class: 'm-stars-label', text: `★${it.rating}` }) : el('span', { class: 'muted', text: '未评' }),
      ]);
      const mainChildren = [el('div', { class: 'm-item-title', text: it.name }), sub];
      if (it.org_tag || (it.title && it.title !== '未命名' && it.title !== deriveTitle(it.name))) {
        const tagRow = el('div', { class: 'm-item-tags' });
        if (it.org_tag) tagRow.appendChild(el('span', { class: 'tag cat-tag', text: '分类：' + it.org_tag }));
        if (it.title && it.title !== '未命名' && it.title !== deriveTitle(it.name)) tagRow.appendChild(el('span', { class: 'tag saved-name-tag', text: '标题：' + it.title }));
        mainChildren.push(tagRow);
      }
      const rowKids = [];
      if (it.kind === 'video') {
        const thumb = el('img', { class: 'm-item-thumb', src: thumbURL(it), alt: '', loading: 'lazy', decoding: 'async' });
        thumb.addEventListener('error', () => { thumb.hidden = true; });
        rowKids.push(thumb);
      }
      const isCur = !!current && current.id === it.id;
      rowKids.push(
        el('div', { class: 'm-item-main' }, mainChildren),
        el('span', { class: 'm-chev muted', text: isCur ? '▶' : '›' }),
      );
      box.appendChild(el('button', {
        type: 'button', class: `m-item${isCur ? ' active' : ''}`, 'data-id': it.id,
        onclick: () => { if (isCur) toggleMobilePlay(); else select(it, true); },
      }, rowKids));
    }
    if (!dirs.length && !items.length) box.appendChild(el('div', { class: 'm-empty', text: query || filter ? '没有匹配的媒体项' : '这里暂时没有媒体项' }));
  }

  // Player sheet
  function relDirOf(rel) { const s = rel || '', i = s.lastIndexOf('/'); return i >= 0 ? s.slice(0, i) : ''; }

  function applyMobilePlayerSettings() {
    if (!active) return;
    const sp = Number(localStorage.getItem('rm.m.speed') || '1') || 1;
    const lp = localStorage.getItem('rm.m.loop') === '1';
    active.playbackRate = sp;
    active.loop = lp;
  }

  function select(it, autoplay = true) {
    if (it.kind !== 'video' && it.kind !== 'audio') { toast('此格式不支持内嵌播放'); return; }
    const wantPlay = autoplay !== false;
    const prev = current;
    const prevTagVal = $('m-tag').value.trim(), prevNameVal = $('m-name-input').value.trim();
    const pendingEdit = !!orgMetaTimer;
    clearTimeout(orgMetaTimer);
    if (prev && pendingEdit && prev.id !== it.id) flushOrgMeta(prev);
    const inheritMeta = !!(prev && prev.id !== it.id && prev.source_id === it.source_id && relDirOf(prev.rel_path) === relDirOf(it.rel_path) && !it.org_tag);
    current = it;
    destroyMobileHls(true);
    const nextPlayer = it.kind === 'audio' ? $('m-audio') : $('m-video');
    if (active && active !== nextPlayer) { active.pause(); active.removeAttribute('src'); active.load(); active.hidden = true; }
    active = nextPlayer;
    active.hidden = false; $('m-play-error').hidden = true;
    const tcEnabled = !!(cfg && cfg.transcode && cfg.transcode.enabled && it.kind === 'video');
    if ($('m-quality')) { $('m-quality').hidden = !tcEnabled; $('m-quality').value = 'orig'; }
    if ($('m-decode-transcode')) $('m-decode-transcode').hidden = !tcEnabled;
    if (active.tagName === 'VIDEO') active.poster = thumbURL(it);
    active.src = streamURL(it.id);
    active.load();
    applyMobilePlayerSettings();
    if (wantPlay) startMobilePlay();
    active.ontimeupdate = () => { const now = Date.now(); if (now - (it._last || 0) > 5000) { it._last = now; sendProg(false, true).catch(() => {}); } };
    active.onplaying = () => sendProg(false, true).catch(() => {});
    active.onpause = () => sendProg(false, false).catch(() => {});
    active.onended = () => sendProg(true, false).catch(() => {});
    active.onloadedmetadata = () => {
      applyMobilePlayerSettings();
      api(`/api/media/${it.id}/duration`, { method: 'POST', body: { duration: active.duration || 0, width: active.videoWidth || 0, height: active.videoHeight || 0 } }).catch(() => {});
      if ($('m-res-info')) $('m-res-info').textContent = active.videoWidth && active.videoHeight ? `${active.videoWidth}×${active.videoHeight}` : '';
      if (it.position > 0 && it.position < active.duration - 5) active.currentTime = it.position;
      else if (!wantPlay && active === $('m-video') && active.currentTime === 0) active.currentTime = 0.05;
      fitMobileVideo(); updateMobilePlayState();
      if (wantPlay && active.paused) startMobilePlay();
    };
    $('m-video').style.width = ''; $('m-video').style.height = '';
    active.onerror = () => { $('m-play-error').hidden = false; $('m-download').href = streamURL(it.id, 'download=1'); };
    updateMobilePlayState();

    $('m-now-title').textContent = it.name;
    $('m-seen').disabled = false; $('m-delete').disabled = false; $('m-organize').disabled = false;
    if (inheritMeta) {
      $('m-tag').value = prevTagVal || defaultTag(it.rel_path);
      $('m-name-input').value = prevNameVal || deriveTitle(it.name);
    } else {
      $('m-tag').value = it.org_tag || defaultTag(it.rel_path);
      $('m-name-input').value = it.title && it.title !== '未命名' ? it.title : deriveTitle(it.name);
    }
    if ($('m-dice')) $('m-dice').checked = it.random_suffix !== undefined ? !!it.random_suffix : (localStorage.getItem('rm.m.dice') === '1');
    $('m-download').href = streamURL(it.id, 'download=1');
    updateSeenBtn(); renderStars(); updatePreview(); renderList();
    $('m-player-modal').hidden = false;
    setTimeout(fitMobileVideo, 50);
  }

  function startMobilePlay() {
    if (!active || !active.play) return;
    const p = active.play();
    if (p && typeof p.catch === 'function') p.catch(() => updateMobilePlayState());
  }
  function toggleMobilePlay() {
    if (!active) return;
    if (active.paused) startMobilePlay(); else active.pause();
  }
  function updateMobilePlayState() {
    const playing = !!current && !!active && !active.paused && !active.ended;
    for (const node of document.querySelectorAll('#m-list .m-item')) {
      const isCur = !!current && String(current.id) === node.dataset.id;
      node.classList.toggle('playing', isCur && playing);
      const chev = node.querySelector('.m-chev');
      if (chev) chev.textContent = isCur ? (playing ? '⏸' : '▶') : '›';
    }
    updateMobileBigPlay();
  }
  function updateMobileBigPlay() {
    const btn = $('m-big-play');
    if (!btn) return;
    const ready = !!current && current.kind === 'video' && active === $('m-video') && active.readyState >= 1 && active.paused && !active.ended;
    btn.hidden = !ready;
  }
  function fitMobileVideo() {
    const v = $('m-video');
    if ($('m-player-modal').hidden || v.hidden || !v.videoWidth || !v.videoHeight) return;
    const availW = v.parentElement.clientWidth || window.innerWidth - 40;
    const maxH = Math.round(window.innerHeight * 0.46);
    const scale = Math.min(availW / v.videoWidth, maxH / v.videoHeight);
    v.style.width = `${Math.floor(v.videoWidth * scale)}px`;
    v.style.height = `${Math.floor(v.videoHeight * scale)}px`;
  }
  window.addEventListener('resize', fitMobileVideo);

  // Touch gestures on player: horizontal swipe = prev/next, downward swipe on top handle/head = close.
  let touchStart = null;
  const playerBox = $('m-player-box');
  if (playerBox) {
    playerBox.addEventListener('touchstart', (e) => {
      if (e.touches.length !== 1) return;
      touchStart = { x: e.touches[0].clientX, y: e.touches[0].clientY, t: Date.now() };
    }, { passive: true });
    playerBox.addEventListener('touchend', (e) => {
      if (!touchStart || !e.changedTouches.length) return;
      const dx = e.changedTouches[0].clientX - touchStart.x;
      const dy = e.changedTouches[0].clientY - touchStart.y;
      const dt = Date.now() - touchStart.t;
      touchStart = null;
      if (dt < 500 && Math.abs(dx) > 65 && Math.abs(dx) > Math.abs(dy) * 1.5) {
        stepItem(dx < 0 ? 1 : -1);
      }
    }, { passive: true });
  }
  const sheetHead = document.querySelector('#m-player-sheet .m-sheet-head');
  if (sheetHead) {
    let downY = null;
    sheetHead.addEventListener('touchstart', (e) => { if (e.touches.length === 1) downY = e.touches[0].clientY; }, { passive: true });
    sheetHead.addEventListener('touchend', (e) => {
      if (downY !== null && e.changedTouches.length && e.changedTouches[0].clientY - downY > 70) closePlayer();
      downY = null;
    }, { passive: true });
  }

  let mobileHls = null;
  let mobileHlsMeta = null;
  function destroyMobileHls(notifyStop = false) {
    if (mobileHls) {
      try { mobileHls.destroy(); } catch { /* ignore */ }
      mobileHls = null;
    }
    if (notifyStop && mobileHlsMeta) {
      const { mediaID, profile } = mobileHlsMeta;
      fetch(`${base}/api/media/${mediaID}/hls/${encodeURIComponent(profile)}`, {
        method: 'DELETE', credentials: 'same-origin', keepalive: true,
      }).catch(() => {});
    }
    mobileHlsMeta = null;
  }
  window.addEventListener('beforeunload', () => destroyMobileHls(true));
  window.addEventListener('pagehide', () => {
    if (current && active) {
      navigator.sendBeacon(`${base}/api/media/${current.id}/progress`, new Blob([JSON.stringify({
        position: active.currentTime || 0, duration: active.duration || 0, playing: !active.paused,
      })], { type: 'application/json' }));
    }
  });

  async function switchMobileQuality(profile) {
    if (!current || current.kind !== 'video' || !active) return;
    const mediaID = current.id;
    const resumeTime = Number.isFinite(active.currentTime) && active.currentTime > 1 ? active.currentTime : 0;
    destroyMobileHls(true);
    $('m-play-error').hidden = true;
    if (!profile || profile === 'orig') {
      active.src = streamURL(mediaID);
      active.load();
      if (resumeTime > 0) {
        active.addEventListener('loadedmetadata', () => { try { active.currentTime = resumeTime; } catch {} }, { once: true });
      }
      startMobilePlay();
      return;
    }
    const hlsUrl = `${base}/api/media/${mediaID}/hls/${encodeURIComponent(profile)}/index.m3u8`;
    try {
      const probeResp = await fetch(hlsUrl, { credentials: 'same-origin' });
      if (!probeResp.ok) {
        let msg = `实时转码启动失败 (${probeResp.status})`;
        try { const j = await probeResp.json(); if (j && j.error) msg = j.error; } catch {}
        throw new Error(msg);
      }
      if (!current || current.id !== mediaID) return;
      mobileHlsMeta = { mediaID, profile };
      if (window.Hls && window.Hls.isSupported()) {
        const hls = new window.Hls({
          xhrSetup: (xhr) => { xhr.withCredentials = true; },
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
        mobileHls = hls;
        hls.attachMedia(active);
        hls.on(window.Hls.Events.MEDIA_ATTACHED, () => hls.loadSource(hlsUrl));
        hls.on(window.Hls.Events.MANIFEST_PARSED, () => {
          applyMobilePlayerSettings();
          startMobilePlay();
          toast(`已切换 ${profile} 实时转码`);
        });
        hls.on(window.Hls.Events.ERROR, (_, data) => {
          if (!data || !data.fatal) return;
          if (data.type === window.Hls.ErrorTypes.NETWORK_ERROR) hls.startLoad();
          else if (data.type === window.Hls.ErrorTypes.MEDIA_ERROR) hls.recoverMediaError();
          else { destroyMobileHls(true); toast(`转码流中断：${data.details || '未知错误'}`, true); }
        });
      } else if (active.canPlayType('application/vnd.apple.mpegurl')) {
        active.src = hlsUrl;
        active.load();
        if (resumeTime > 0) {
          active.addEventListener('loadedmetadata', () => { try { active.currentTime = resumeTime; } catch {} }, { once: true });
        }
        startMobilePlay();
        toast(`已切换 ${profile} 实时转码`);
      } else {
        toast('当前浏览器不支持 HLS 实时转码播放', true);
      }
    } catch (e) {
      toast(e.message, true);
      if ($('m-quality')) $('m-quality').value = 'orig';
    }
  }
  if ($('m-quality')) $('m-quality').onchange = () => switchMobileQuality($('m-quality').value);
  if ($('m-decode-transcode')) $('m-decode-transcode').onclick = () => {
    if ($('m-quality')) $('m-quality').value = '720p';
    switchMobileQuality('720p');
  };
  if ($('m-speed')) $('m-speed').onchange = () => { localStorage.setItem('rm.m.speed', $('m-speed').value); applyMobilePlayerSettings(); };
  if ($('m-loop')) $('m-loop').onchange = () => { localStorage.setItem('rm.m.loop', $('m-loop').checked ? '1' : '0'); applyMobilePlayerSettings(); };
  if ($('m-dice')) $('m-dice').onchange = () => { localStorage.setItem('rm.m.dice', $('m-dice').checked ? '1' : '0'); updatePreview(); if (current) scheduleOrgMeta(); };

  function closePlayer() {
    clearTimeout(orgMetaTimer);
    // Capture & send final progress synchronously BEFORE nulling current (prevents async pause handler losing position).
    if (current) {
      flushOrgMeta(current);
      if (active && Number.isFinite(active.currentTime) && active.currentTime > 0) {
        const snapId = current.id, pos = active.currentTime, dur = Number.isFinite(active.duration) ? active.duration : (current.duration || 0);
        api(`/api/media/${snapId}/progress`, { method: 'POST', body: { position: pos, duration: dur, ended: false, playing: false } }).catch(() => {});
      }
    }
    destroyMobileHls(true);
    $('m-video').pause(); $('m-audio').pause();
    current = null;
    $('m-player-modal').hidden = true;
    updateMobilePlayState();
    $('m-seen').disabled = true; $('m-delete').disabled = true; $('m-organize').disabled = true;
    renderStars(); renderList();
    loadList(true).catch(() => {});
  }
  $('m-close-player').onclick = closePlayer;
  $('m-big-play').onclick = () => { if (current) startMobilePlay(); };
  for (const ev of ['play', 'pause', 'ended']) for (const id of ['m-video', 'm-audio']) $(id).addEventListener(ev, updateMobilePlayState);
  $('m-player-modal').addEventListener('pointerdown', (e) => { if (e.target === $('m-player-modal')) closePlayer(); });
  document.addEventListener('keydown', (e) => {
    if (e.key !== 'Escape') return;
    if (!$('m-player-modal').hidden) closePlayer();
    else if (!$('m-tools-modal').hidden) $('m-tools-modal').hidden = true;
  });
  $('m-prev').onclick = () => stepItem(-1);
  $('m-next').onclick = () => stepItem(1);
  function stepItem(delta) {
    if (!items.length) return;
    const idx = current ? items.findIndex((i) => i.id === current.id) : 0;
    const next = items[(Math.max(0, idx) + delta + items.length) % items.length];
    if (next) select(next, true);
  }

  async function sendProg(ended, playing) {
    if (!current || !active) return;
    const snap = current;
    const r = await api(`/api/media/${snap.id}/progress`, {
      method: 'POST',
      body: { position: active.currentTime || 0, duration: active.duration || 0, width: active.videoWidth || 0, height: active.videoHeight || 0, ended: !!ended, playing: !!playing },
    });
    snap.watched = r.watched; snap.position = r.position;
    if (current && current.id === snap.id) updateSeenBtn();
    renderList();
  }
  function updateSeenBtn() { if (current) $('m-seen').textContent = current.watched ? '已看 ✓' : '标为已看'; }

  function renderStars() {
    const rating = current ? current.rating : 0;
    $('m-stars').replaceChildren(...starsNode(rating, async (s) => {
      if (!current) return;
      const old = current.rating; current.rating = s; renderStars(); updatePreview();
      try { await api(`/api/media/${current.id}/rating`, { method: 'POST', body: { stars: s } }); renderList(); if (s >= 1) saveOrgMetaNow(s); }
      catch (e) { current.rating = old; renderStars(); updatePreview(); toast(e.message, true); }
    }).childNodes);
  }

  $('m-seen').onclick = async () => {
    if (!current) return;
    flushOrgMeta(current);
    const next = !current.watched, oldWatched = current.watched, oldPos = current.position;
    current.watched = next; if (!next) current.position = 0; updateSeenBtn(); renderList();
    try { await api(`/api/media/${current.id}/watched`, { method: 'POST', body: { watched: next } }); }
    catch (e) { current.watched = oldWatched; current.position = oldPos; updateSeenBtn(); renderList(); toast(e.message, true); }
  };

  function updatePreview() {
    const n = current ? (current.rating >= 1 ? current.rating : 0) : 4;
    const tag = $('m-tag').value.trim() || '未分类', name = $('m-name-input').value.trim() || '未命名';
    const ext = current ? current.ext : '.mp4';
    const dice = $('m-dice') && $('m-dice').checked ? '-xxxxxx' : '';
    $('m-preview').textContent = `${n}星-${tag}-${name}${dice}${ext}`;
    updateDstPreview();
  }

  let dstPreviewTimer = null;
  function updateDstPreview() {
    const box = $('m-dst-preview'); if (!box) return;
    const n = current ? (current.rating >= 1 ? current.rating : 0) : 4;
    const tag = $('m-tag').value.trim() || '未分类', name = $('m-name-input').value.trim() || '未命名';
    const ext = current ? String(current.ext || '.mp4') : '.mp4';
    const targetId = $('m-target').value, subdir = $('m-subdir').value.trim();
    const suffix = !!($('m-dice') && $('m-dice').checked);
    clearTimeout(dstPreviewTimer);
    dstPreviewTimer = setTimeout(async () => {
      try {
        const r = await api('/api/settings/preview-name', {
          method: 'POST',
          body: { target_id: targetId, subdir, stars: n, tag, name, ext: ext.replace(/^\./, ''), suffix },
        });
        if ($('m-preview') && r.name) $('m-preview').textContent = r.name;
        box.textContent = r.abs || r.path;
        const warn = $('m-dst-warn');
        if (warn) {
          const first = subdir.split('/').filter(Boolean)[0] || '';
          const tplSegs = String(r.subdir || '').split('/').filter(Boolean);
          clear(warn);
          if (first && (first === tag || tplSegs.includes(first))) {
            warn.append(`⚠ 附加子目录「${first}」与分类目录重复：`);
            warn.append(el('button', { type: 'button', class: 'link-btn', text: '清空', onclick: () => { $('m-subdir').value = ''; saveSubdir(); updatePreview(); } }));
          }
        }
      } catch (e) { box.textContent = `（预览失败：${e.message}）`; }
    }, 220);
  }

  function flushOrgMeta(item) {
    clearTimeout(orgMetaTimer);
    orgMetaTimer = null;
    return api(`/api/media/${item.id}/org-meta`, {
      method: 'POST',
      body: { tag: $('m-tag').value.trim() || defaultTag(item.rel_path), name: $('m-name-input').value.trim() || deriveTitle(item.name), suffix: !!($('m-dice') && $('m-dice').checked) },
    })
      .then((r) => { item.org_tag = r.org_tag; item.title = r.title; item.random_suffix = !!r.random_suffix; return r; })
      .catch((e) => { toast(e.message, true); return null; });
  }
  function saveOrgMetaNow(rated) {
    const item = current;
    if (!item) { toast('请先选择媒体项'); return; }
    const btn = $('m-org-meta-save');
    flushOrgMeta(item).then(async (r) => {
      if (!r) return;
      const wasWatched = item.watched;
      if (!item.watched) {
        try {
          await api(`/api/media/${item.id}/watched`, { method: 'POST', body: { watched: true } });
          item.watched = true; updateSeenBtn(); renderList();
        } catch (e) { toast(`已保存分类和标题，但自动标已看失败：${e.message}`, true); return; }
      }
      loadTags().catch(() => {});
      const stars = typeof rated === 'number' ? rated : 0;
      toast(stars ? `已评 ${stars} 星，并保存分类和标题、标记为已看` : (wasWatched ? '已保存分类和标题（已看 ✓）' : '已保存分类和标题，并自动标记为已看'));
      if (btn) { btn.textContent = '已保存 ✓'; setTimeout(() => { btn.textContent = '保存'; }, 1500); }
    });
  }
  function scheduleOrgMeta() {
    updatePreview();
    const item = current; if (!item) return;
    clearTimeout(orgMetaTimer);
    orgMetaTimer = setTimeout(() => flushOrgMeta(item), 350);
  }
  $('m-tag').addEventListener('input', scheduleOrgMeta);
  $('m-name-input').addEventListener('input', scheduleOrgMeta);
  for (const id of ['m-tag', 'm-name-input']) {
    $(id).addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); saveOrgMetaNow(); e.target.blur(); } });
  }
  $('m-org-meta-save').onclick = saveOrgMetaNow;

  $('m-newdir').onclick = () => {
    if (!$('m-target').value) { toast('请先选择整理目标'); return; }
    window.RMPathPicker.open({
      targetId: $('m-target').value, mode: 'subdir', initialRel: $('m-subdir').value, title: '选择或新建目标子目录',
      onChoose: (rel) => {
        $('m-subdir').value = rel;
        saveSubdir();
        updatePreview();
        toast(rel ? `已选子目录：${rel}` : '已选目标根目录');
      },
    });
  };

  async function runOrganize(payload, title, detail) {
    let r;
    try { r = await api('/api/organize/run', { method: 'POST', body: payload }); }
    catch (e) {
      if (!e.data || !e.data.need_confirm) throw e;
      const ok = await RM.confirmModal(title, detail, '开始整理');
      if (!ok) return null;
      payload.confirm = true;
      r = await api('/api/organize/run', { method: 'POST', body: payload });
    }
    return r;
  }

  async function pollBatch(id, onProgress) {
    for (let i = 0; i < 180; i++) {
      await new Promise((res) => setTimeout(res, 700));
      const d = await api(`/api/organize/batches/${id}`);
      const b = d.batch;
      if (onProgress) onProgress(b);
      if (b.status !== 'running') return b;
      $('m-org-status').textContent = `整理中… 成功 ${b.ok_count} / 失败 ${b.fail_count}（共 ${b.total || 0}）`;
    }
    return null;
  }

  $('m-organize').onclick = async () => {
    if (!current) return;
    if (!$('m-target').value) { toast('请先选择整理目标'); return; }
    flushOrgMeta(current);
    const item = current, targetId = $('m-target').value, subdir = $('m-subdir').value.trim();
    const targetName = $('m-target').selectedOptions[0] ? $('m-target').selectedOptions[0].textContent : targetId;
    const payload = {
      target_id: targetId, ids: [item.id], subdir, confirm: false,
      tag: $('m-tag').value.trim() || defaultTag(item.rel_path),
      name: $('m-name-input').value.trim() || deriveTitle(item.name),
      stars: item.rating >= 1 ? item.rating : 0,
      suffix: !!($('m-dice') && $('m-dice').checked),
    };
    const btn = $('m-organize');
    try {
      const r = await runOrganize(payload, '确认整理当前媒体', `将「${item.name}」整理到「${targetName}」${subdir ? ' / ' + subdir : ''}。`);
      if (!r) return;
      btn.disabled = true; btn.textContent = '整理中…';
      const b = await pollBatch(r.batch_id, (st) => { btn.textContent = `整理中 ${st.ok_count}/${st.total || 1}…`; });
      let msg = '整理失败';
      if (b && b.ok_count) msg = '整理完成'; else if (b) msg = `整理结束：${b.fail_count} 个失败`;
      toast(msg, !(b && b.ok_count));
      closePlayer();
    } catch (e) { toast(e.message, true); }
    finally { btn.textContent = '整理'; if (current) btn.disabled = false; }
  };

  $('m-delete').onclick = async () => {
    if (!current) return;
    const item = current;
    const prevIdx = items.findIndex((i) => i.id === item.id);
    try {
      try { await api(`/api/media/${item.id}`, { method: 'DELETE' }); }
      catch (e) {
        if (!e.data || !e.data.need_confirm) throw e;
        if (!await RM.confirmModal('确认彻底删除', `永久删除磁盘文件「${item.name}」（${fmtSize(item.size)}）？此操作不可恢复。`, '彻底删除')) return;
        await api(`/api/media/${item.id}?confirm=1`, { method: 'DELETE' });
      }
      toast('已删除 ' + item.name);
      items = items.filter((i) => i.id !== item.id);
      if (items.length) {
        const next = items[Math.min(prevIdx, items.length - 1)];
        select(next, true);
      } else {
        closePlayer();
      }
    } catch (e) { toast(e.message, true); }
  };

  // Management sheet
  $('m-open-tools').onclick = () => { $('m-tools-modal').hidden = false; updateTargetRoot(); };
  $('m-close-tools').onclick = () => { $('m-tools-modal').hidden = true; };
  $('m-tools-modal').addEventListener('pointerdown', (e) => { if (e.target === $('m-tools-modal')) $('m-tools-modal').hidden = true; });
  $('m-logout').onclick = async () => {
    try { if (apiClient) await apiClient.logout(); else await api('/api/auth/logout', { method: 'POST' }); } catch {}
    location.pathname = `${appBase}/login`;
  };

  $('m-organize-watched').onclick = async () => {
    if (!$('m-target').value) { toast('请先选择整理目标'); return; }
    const minStars = cfg && cfg.organize && typeof cfg.organize.min_stars === 'number' ? cfg.organize.min_stars : 1;
    const payload = { target_id: $('m-target').value, source, dir, min_stars: minStars, only_watched: true, subdir: $('m-subdir').value.trim(), confirm: false };
    try {
      const r = await runOrganize(payload, '确认批量整理', `将把当前目录下已看且 ≥${minStars} 星的媒体整理到所选目标。`);
      if (!r) return;
      $('m-org-status').textContent = `批次 #${r.batch_id} 已开始`;
      toast('整理已开始');
      const b = await pollBatch(r.batch_id);
      if (b) { $('m-org-status').textContent = `完成：${b.ok_count} 成功，${b.fail_count} 失败`; toast('整理完成', b.fail_count > 0); }
      loadList(true).catch(() => {});
    } catch (e) { toast(e.message, true); }
  };
  $('m-scan').onclick = async () => {
    try {
      await api('/api/scan', { method: 'POST', body: { source } });
      toast('扫描已开始');
      $('m-org-status').textContent = '正在扫描当前来源目录…';
      const poll = setInterval(async () => {
        try {
          const st = await api('/api/scan/status');
          if (st.running) { $('m-org-status').textContent = `扫描中… 已发现 ${st.seen || 0}`; return; }
          clearInterval(poll);
          $('m-org-status').textContent = st.error || '扫描完成';
          await loadList(true);
          loadTags().catch(() => {});
        } catch { clearInterval(poll); }
      }, 1000);
    } catch (e) { toast(e.message, true); }
  };

  function updateTargetRoot() { const t = targets.find((x) => x.id === $('m-root-target').value); if (t) $('m-target-root').value = t.path; }
  async function saveTargetRoot() {
    const id = $('m-root-target').value, p = $('m-target-root').value.trim();
    if (!p) { toast('请填写目标路径'); return; }
    try {
      const nextTargets = targets.map((t) => t.id === id ? Object.assign({}, t, { path: p }) : t);
      await api('/api/settings', { method: 'PUT', body: { targets: nextTargets } });
      targets = await api('/api/targets');
      for (const sid of ['m-target', 'm-root-target']) {
        const sel = $(sid), cur = sel.value; clear(sel);
        for (const t of targets) sel.appendChild(el('option', { value: t.id, text: t.name }));
        sel.value = cur || sel.options[0]?.value || '';
      }
      syncTargetSelects(id); updateTargetRoot(); toast('目标路径已保存');
    } catch (e) { toast(e.message, true); }
  }
  $('m-target-root-browse').onclick = () => {
    const t = targets.find((x) => x.id === $('m-root-target').value);
    if (!t) return;
    window.RMPathPicker.open({
      root: $('m-target-root').value.trim() || '/media',
      useDirsAPI: true,
      mode: 'root',
      title: '选择整理目标根目录',
      onChoose: (absPath) => { $('m-target-root').value = absPath; saveTargetRoot(); },
    });
  };
  $('m-target-root-save').onclick = saveTargetRoot;

  init().catch((e) => toast(e.message, true));
})();
