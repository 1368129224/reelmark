/* Simplified PWA (/m): clean file-list home, on-demand player sheet and tools sheet. */
(() => {
  'use strict';
  const RM = window.RM;
  if (!RM || !document.getElementById('m-open-tools')) return;
  const $ = (id) => document.getElementById(id);
  const { api, el, clear, toast, fmtSize, fmtTime, starsNode } = RM;
  const base = document.body.dataset.base || '';

  let cfg = null, sources = [], targets = [], items = [], dirs = [], current = null, active = null;
  let source = localStorage.getItem('rm.m.source') || '';
  let dir = '', filter = '', query = '', searchTimer = null, orgMetaTimer = null, listSeq = 0;

  function deriveTitle(name) {
    const stem = (name || '').replace(/\.[^.]+$/, '').trim();
    const stripped = stem.replace(/^-?\d+_\d+_(?:\d+_?)?/, '').trim();
    const short = stripped.replace(/\s*\(\d+\)$/, '').trim();
    return short || stripped || stem || '未命名';
  }
  function defaultTag(rel) { const parts = (rel || '').split('/'); return parts.length > 1 ? parts[parts.length - 2] : '未分类'; }
  function subdirMap() { try { return JSON.parse(localStorage.getItem('rm.m.subdirs') || '{}') || {}; } catch { return {}; } }

  async function init() {
    const [settingsData, srcList, tgtList] = await Promise.all([api('/api/settings'), api('/api/sources'), api('/api/targets')]);
    cfg = settingsData.config || settingsData;
    sources = srcList; targets = tgtList;
    const sel = $('m-source');
    clear(sel);
    for (const s of sources.filter((x) => x.enabled)) sel.appendChild(el('option', { value: s.id, text: s.name }));
    if (!sources.some((s) => s.id === source && s.enabled)) source = sources.length ? (sources.find((x) => x.enabled) || {}).id || '' : '';
    sel.value = source;

    for (const targetSel of [$('m-target'), $('m-root-target')]) {
      clear(targetSel);
      for (const t of targets) targetSel.appendChild(el('option', { value: t.id, text: t.name }));
      const savedT = localStorage.getItem('rm.m.target');
      if (savedT && targets.some((t) => t.id === savedT)) targetSel.value = savedT; else targetSel.value = targets.length ? targets[0].id : '';
    }
    updateTargetRoot(); restoreSubdir(); renderStars(); updatePreview(); loadList();
  }

  // Source, search, filter chips
  $('m-source').onchange = () => { source = $('m-source').value; dir = ''; localStorage.setItem('rm.m.source', source); loadList(); };
  $('m-search').addEventListener('input', () => { clearTimeout(searchTimer); searchTimer = setTimeout(() => { query = $('m-search').value.trim(); loadList(); }, 200); });
  for (const chip of document.querySelectorAll('.m-chip')) {
    chip.addEventListener('click', () => {
      for (const c of document.querySelectorAll('.m-chip')) c.classList.toggle('active', c === chip);
      filter = chip.dataset.filter || '';
      loadList();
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

  async function loadList() {
    const seq = ++listSeq;
    const params = new URLSearchParams({ source, path: dir, q: query, filter, page_size: '500' });
    const data = await api(`/api/browse?${params.toString()}`);
    if (seq !== listSeq) return;
    items = (data.items || []).filter((it) => it.status !== 'missing');
    dirs = data.dirs || [];
    renderBreadcrumb(); renderList();
    $('m-summary').textContent = `${data.total || items.length} 个`;
  }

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
  function goDir(d) { dir = d; loadList().catch((e) => toast(e.message, true)); }

  function renderList() {
    const box = clear($('m-list'));
    for (const d of dirs) {
      box.appendChild(el('button', { type: 'button', class: 'm-dir-row', onclick: () => goDir(d) }, [
        el('span', { text: `📁 ${d.split('/').pop()}` }), el('span', { class: 'muted', text: '›' }),
      ]));
    }
    for (const it of items) {
      let badgeCls = 'm-badge', badgeText = '未看';
      if (it.watched) { badgeCls += ' ok'; badgeText = '已看'; } else if (it.position > 0) { badgeCls += ' warn'; badgeText = '在看'; }
      const meta = el('div', { class: 'm-item-meta' }, [
        el('span', { class: badgeCls, text: badgeText }),
        el('span', { text: fmtSize(it.size) }),
      ]);
      if (it.duration) meta.appendChild(el('span', { text: fmtTime(it.duration) }));
      const sub = el('div', { class: 'm-item-sub' }, [
        meta,
        it.rating ? el('span', { class: 'm-stars-label', text: `★${it.rating}` }) : el('span', { class: 'muted', text: '未评分' }),
      ]);
      const isCur = !!current && current.id === it.id;
      box.appendChild(el('button', {
        type: 'button', class: `m-item${isCur ? ' active' : ''}`, 'data-id': it.id,
        onclick: () => { if (isCur) toggleMobilePlay(); else select(it, true); },
      }, [
        el('div', { class: 'm-item-main' }, [el('div', { class: 'm-item-title', text: it.name }), sub]),
        el('span', { class: 'm-chev muted', text: isCur ? '▶' : '›' }),
      ]));
    }
    if (!dirs.length && !items.length) box.appendChild(el('div', { class: 'm-empty', text: query || filter ? '没有匹配的文件' : '这里暂时没有文件' }));
  }

  // Player sheet
  function relDirOf(rel) { const s = rel || '', i = s.lastIndexOf('/'); return i >= 0 ? s.slice(0, i) : ''; }

  function select(it, autoplay = true) {
    if (it.kind !== 'video' && it.kind !== 'audio') { toast('此格式不能内嵌播放'); return; }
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
    active.src = `${base}/api/media/${it.id}/stream`;
    active.load();
    if (wantPlay) startMobilePlay();
    active.ontimeupdate = () => { const now = Date.now(); if (now - (it._last || 0) > 5000) { it._last = now; sendProg(false, true).catch(() => {}); } };
    active.onplaying = () => sendProg(false, true).catch(() => {});
    active.onpause = () => sendProg(false, false).catch(() => {});
    active.onended = () => sendProg(true, false).catch(() => {});
    active.onloadedmetadata = () => {
      api(`/api/media/${it.id}/duration`, { method: 'POST', body: { duration: active.duration || 0, width: active.videoWidth || 0, height: active.videoHeight || 0 } }).catch(() => {});
      if (it.position > 0 && it.position < active.duration - 5) active.currentTime = it.position;
      else if (!wantPlay && active === $('m-video') && active.currentTime === 0) active.currentTime = 0.05; // paused preview: decode the first frame
      fitMobileVideo(); updateMobilePlayState();
      if (wantPlay && active.paused) startMobilePlay(); // retry after the resume seek so play() is not aborted
    };
    $('m-video').style.width = ''; $('m-video').style.height = '';
    active.onerror = () => { $('m-play-error').hidden = false; $('m-download').href = `${base}/api/media/${it.id}/stream?download=1`; };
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
    $('m-download').href = `${base}/api/media/${it.id}/stream?download=1`;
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
  // Fit mobile video inside sheet width & height cap while preserving original aspect ratio.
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

  async function switchMobileQuality(profile) {
    if (!current || current.kind !== 'video' || !active) return;
    const mediaID = current.id;
    const resumeTime = Number.isFinite(active.currentTime) && active.currentTime > 1 ? active.currentTime : 0;
    destroyMobileHls(true);
    $('m-play-error').hidden = true;
    if (!profile || profile === 'orig') {
      active.src = `${base}/api/media/${mediaID}/stream`;
      active.load();
      if (resumeTime > 0) {
        active.addEventListener('loadedmetadata', () => { try { active.currentTime = resumeTime; } catch { /* ignore */ } }, { once: true });
      }
      startMobilePlay();
      return;
    }
    const hlsUrl = `${base}/api/media/${mediaID}/hls/${encodeURIComponent(profile)}/index.m3u8`;
    try {
      const probeResp = await fetch(hlsUrl, { credentials: 'same-origin' });
      if (!probeResp.ok) {
        let msg = `实时转码启动失败 (${probeResp.status})`;
        try { const j = await probeResp.json(); if (j && j.error) msg = j.error; } catch { /* ignore */ }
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
        });
        mobileHls = hls;
        hls.attachMedia(active);
        hls.on(window.Hls.Events.MEDIA_ATTACHED, () => hls.loadSource(hlsUrl));
        hls.on(window.Hls.Events.MANIFEST_PARSED, () => {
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
          active.addEventListener('loadedmetadata', () => { try { active.currentTime = resumeTime; } catch { /* ignore */ } }, { once: true });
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

  function closePlayer() {
    clearTimeout(orgMetaTimer);
    if (current) flushOrgMeta(current);
    destroyMobileHls(true);
    $('m-video').pause(); $('m-audio').pause();
    current = null;
    $('m-player-modal').hidden = true;
    updateMobilePlayState();
    $('m-seen').disabled = true; $('m-delete').disabled = true; $('m-organize').disabled = true;
    renderStars(); renderList();
    loadList().catch(() => {});
  }
  $('m-close-player').onclick = closePlayer;
  $('m-big-play').onclick = () => { if (current) startMobilePlay(); };
  for (const ev of ['play', 'pause', 'ended']) for (const id of ['m-video', 'm-audio']) $(id).addEventListener(ev, updateMobilePlayState);
  $('m-player-modal').addEventListener('pointerdown', (e) => { if (e.target === $('m-player-modal')) closePlayer(); });
  document.addEventListener('keydown', (e) => { if (e.key === 'Escape' && !$('m-player-modal').hidden) closePlayer(); });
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
    const r = await api(`/api/media/${current.id}/progress`, { method: 'POST', body: { position: active.currentTime || 0, duration: active.duration || 0, ended: !!ended, playing: !!playing } });
    current.watched = r.watched; current.position = r.position;
    updateSeenBtn(); renderList();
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
    const next = !current.watched, old = current.watched;
    current.watched = next; if (!next) current.position = 0; updateSeenBtn(); renderList();
    try { await api(`/api/media/${current.id}/watched`, { method: 'POST', body: { watched: next } }); }
    catch (e) { current.watched = old; updateSeenBtn(); renderList(); toast(e.message, true); }
  };

  // Organise meta & single-item actions (shared server fields with desktop)
  function updatePreview() {
    const n = current && current.rating >= 1 ? current.rating : 4;
    const tag = $('m-tag').value.trim() || '未分类', name = $('m-name-input').value.trim() || '未命名';
    const ext = current ? current.ext : '.mp4';
    $('m-preview').textContent = `${n}星-${tag}-${name}${ext}`;
    updateDstPreview();
  }
  // Server-side destination preview: target root + sub-directory template + extra sub-directory.
  let dstPreviewTimer = null;
  function updateDstPreview() {
    const box = $('m-dst-preview'); if (!box) return;
    const n = current && current.rating >= 1 ? current.rating : 4;
    const tag = $('m-tag').value.trim() || '未分类', name = $('m-name-input').value.trim() || '未命名';
    const ext = current ? String(current.ext || '.mp4') : '.mp4';
    const targetId = $('m-target').value, subdir = $('m-subdir').value.trim();
    clearTimeout(dstPreviewTimer);
    dstPreviewTimer = setTimeout(async () => {
      try {
        const r = await api('/api/settings/preview-name', { method: 'POST', body: { target_id: targetId, subdir, stars: n, tag, name, ext: ext.replace(/^\./, '') } });
        box.textContent = r.abs || r.path;
        const warn = $('m-dst-warn');
        if (warn) {
          const first = subdir.split('/').filter(Boolean)[0] || '';
          const tplSegs = String(r.subdir || '').split('/').filter(Boolean);
          warn.textContent = first && (first === tag || tplSegs.includes(first)) ? `⚠ 额外子目录「${first}」与分类目录重复，建议清空` : '';
        }
      } catch (e) { box.textContent = `（预览失败：${e.message}）`; }
    }, 250);
  }
  function flushOrgMeta(item) {
    clearTimeout(orgMetaTimer);
    return api(`/api/media/${item.id}/org-meta`, { method: 'POST', body: { tag: $('m-tag').value.trim() || defaultTag(item.rel_path), name: $('m-name-input').value.trim() || deriveTitle(item.name), suffix: false } })
      .then((r) => { item.org_tag = r.org_tag; item.title = r.title; return r; })
      .catch((e) => { toast(e.message, true); return null; });
  }
  function saveOrgMetaNow(rated) {
    const item = current;
    if (!item) { toast('请先选择视频'); return; }
    const btn = $('m-org-meta-save');
    flushOrgMeta(item).then(async (r) => {
      if (!r) return;
      const wasWatched = item.watched;
      if (!item.watched) {
        try {
          await api(`/api/media/${item.id}/watched`, { method: 'POST', body: { watched: true } });
          item.watched = true; updateSeenBtn(); renderList();
        } catch (e) { toast(`已保存分类和名字，但自动标已看失败：${e.message}`, true); return; }
      }
      const stars = typeof rated === 'number' ? rated : 0;
      toast(stars ? `已评 ${stars} 星，并自动保存分类和名字，标记为已看` : (wasWatched ? '已保存分类和名字（已看 ✓）' : '已保存分类和名字，并自动标记为已看'));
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
    if (!$('m-target').value) { toast('请先选择目标目录'); return; }
    window.RMPathPicker.open({ targetId: $('m-target').value, mode: 'subdir', initialRel: $('m-subdir').value, title: '选择或新建目标子目录', onChoose: (rel) => { $('m-subdir').value = rel; saveSubdir(); toast(rel ? `已选子目录：${rel}` : '已选目标根目录'); } });
  };

  async function runOrganize(payload, label) {
    let r;
    try { r = await api('/api/organize/run', { method: 'POST', body: payload }); }
    catch (e) {
      if (!e.data || !e.data.need_confirm) throw e;
      const ok = await RM.confirmModal(label, label, '开始整理');
      if (!ok) return null;
      payload.confirm = true;
      r = await api('/api/organize/run', { method: 'POST', body: payload });
    }
    return r;
  }
  async function pollBatch(id) {
    for (let i = 0; i < 120; i++) {
      await new Promise((res) => setTimeout(res, 800));
      const d = await api(`/api/organize/batches/${id}`);
      if (d.batch.status !== 'running') return d.batch;
      $('m-org-status').textContent = `整理中… 成功 ${d.batch.ok_count} / 失败 ${d.batch.fail_count}`;
    }
    return null;
  }

  $('m-organize').onclick = async () => {
    if (!current) return;
    if (!$('m-target').value) { toast('请先选择目标目录'); return; }
    flushOrgMeta(current);
    const item = current, targetId = $('m-target').value, subdir = $('m-subdir').value.trim();
    const payload = {
      target_id: targetId, ids: [item.id], subdir, confirm: false,
      tag: $('m-tag').value.trim() || defaultTag(item.rel_path),
      name: $('m-name-input').value.trim() || deriveTitle(item.name),
      stars: item.rating >= 1 ? item.rating : 4, suffix: false,
    };
    try {
      const r = await runOrganize(payload, `整理当前视频到目标目录（${subdir || '根目录'}）？`);
      if (!r) return;
      $('m-organize').disabled = true;
      const b = await pollBatch(r.batch_id);
      let msg = '整理失败';
      if (b && b.ok_count) msg = '整理完成'; else if (b) msg = `整理结束：${b.fail_count} 个失败`;
      toast(msg);
      closePlayer();
    } catch (e) { toast(e.message, true); } finally { if (current) $('m-organize').disabled = false; }
  };

  $('m-delete').onclick = async () => {
    if (!current) return;
    try {
      try { await api(`/api/media/${current.id}`, { method: 'DELETE' }); }
      catch (e) {
        if (!e.data || !e.data.need_confirm) throw e;
        if (!await RM.confirmModal('确认彻底删除', `永久删除「${current.name}」？此操作不可恢复。`, '删除')) return;
        await api(`/api/media/${current.id}?confirm=1`, { method: 'DELETE' });
      }
      toast('已删除'); closePlayer();
    } catch (e) { toast(e.message, true); }
  };

  // Management sheet
  $('m-open-tools').onclick = () => { $('m-tools-modal').hidden = false; updateTargetRoot(); };
  $('m-close-tools').onclick = () => { $('m-tools-modal').hidden = true; };
  $('m-tools-modal').addEventListener('pointerdown', (e) => { if (e.target === $('m-tools-modal')) $('m-tools-modal').hidden = true; });
  $('m-logout').onclick = async () => { try { await api('/api/auth/logout', { method: 'POST' }); } catch {} location.pathname = `${base}/login`; };

  $('m-organize-watched').onclick = async () => {
    if (!$('m-target').value) { toast('请先选择目标目录'); return; }
    const minStars = (cfg.organize && cfg.organize.min_stars) || 1;
    const payload = { target_id: $('m-target').value, source, dir, min_stars: minStars, only_watched: true, subdir: $('m-subdir').value.trim(), confirm: false };
    try {
      const r = await runOrganize(payload, `把当前目录已看且 ≥${minStars} 星的视频整理到目标目录？`);
      if (!r) return;
      $('m-org-status').textContent = `批次 #${r.batch_id} 已开始`;
      toast('整理已开始');
      const b = await pollBatch(r.batch_id);
      if (b) { $('m-org-status').textContent = `完成：${b.ok_count} 成功，${b.fail_count} 失败`; toast('整理完成'); }
      loadList().catch(() => {});
    } catch (e) { toast(e.message, true); }
  };
  $('m-scan').onclick = async () => {
    try { await api('/api/scan', { method: 'POST', body: { source } }); toast('扫描已开始'); $('m-org-status').textContent = '正在扫描当前源…'; setTimeout(() => { loadList().catch(() => {}); $('m-org-status').textContent = ''; }, 2000); }
    catch (e) { toast(e.message, true); }
  };

  function updateTargetRoot() { const t = targets.find((x) => x.id === $('m-root-target').value); if (t) $('m-target-root').value = t.path; }
  async function saveTargetRoot() {
    const id = $('m-root-target').value, p = $('m-target-root').value.trim();
    if (!p) { toast('请填写目标路径'); return; }
    try {
      const nextTargets = targets.map((t) => t.id === id ? Object.assign({}, t, { path: p }) : t);
      await api('/api/settings', { method: 'PUT', body: { targets: nextTargets } });
      targets = await api('/api/targets');
      const labels = { 'm-target': 0, 'm-root-target': 0 };
      for (const sid of Object.keys(labels)) {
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
    // Browse root container path directly with inline picker via browseDirs/mkdir.
    pickRootPath($('m-target-root').value.trim(), (absPath) => { $('m-target-root').value = absPath; saveTargetRoot(); });
  };
  $('m-target-root-save').onclick = saveTargetRoot;

  // Lightweight directory picker for a free root path (used for changing target root).
  function pickRootPath(rootPath, onChoose) {
    const RMu = { api, el, clear, toast };
    let root = rootPath, sub = '';
    const list = el('div', { class: 'dir-list' });
    const crumb = el('div', { class: 'pathpicker-current muted' });
    const newName = el('input', { type: 'text', placeholder: '新文件夹名称', class: 'grow' });
    async function load() {
      try {
        const d = await RMu.api('/api/dirs/browse', { method: 'POST', body: { root, sub } });
        root = d.root; crumb.textContent = `当前：${d.host_path || d.abs_path}`;
        clear(list);
        if (d.parent || sub) list.appendChild(el('button', { type: 'button', class: 'dir-name-btn', text: '↰ 上一级', onclick: () => { sub = d.parent; load(); } }));
        for (const dirItem of d.dirs || []) {
          const row = el('div', { class: 'dir-item' }, [
            el('button', { type: 'button', class: 'dir-name-btn', text: `📁 ${dirItem.name}`, onclick: () => { sub = dirItem.path; load(); } }),
            el('button', { type: 'button', class: 'small', text: '选择', onclick: () => { close(); onChoose(dirItem.abs_path); } }),
          ]);
          list.appendChild(row);
        }
        chooseCur.onclick = () => { close(); onChoose(d.abs_path); };
      } catch (e) { crumb.textContent = e.message; }
    }
    const chooseCur = el('button', { type: 'button', text: '选择当前目录' });
    let close = () => {};
    const wrap = el('div', { class: 'modal-backdrop', onclick: (e) => { if (e.target === wrap) close(); } }, [
      el('div', { class: 'modal pathpicker-modal' }, [
        el('h2', { text: '选择目标路径' }), crumb,
        el('div', { class: 'toolbar pathpicker-create' }, [
          newName,
          el('button', { type: 'button', class: 'small', text: '新建', onclick: async () => {
            const name = newName.value.trim(); if (!name) return;
            try { await RMu.api('/api/dirs/mkdir', { method: 'POST', body: { root, sub, name } }); newName.value = ''; load(); } catch (e) { toast(e.message, true); }
          } }),
        ]),
        list,
        el('div', { class: 'modal-actions' }, [
          el('button', { type: 'button', class: 'ghost', text: '取消', onclick: () => close() }),
          chooseCur,
        ]),
      ]),
    ]);
    close = () => wrap.remove();
    document.body.appendChild(wrap);
    load();
  }

  init().catch((e) => toast(e.message, true));
})();
