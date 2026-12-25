(() => {
  'use strict';
  const RM = window.RM; if (!RM || !document.getElementById('m-organize')) return;
  const $ = id => document.getElementById(id), { api, el, clear, toast, fmtSize, starsNode } = RM;
  let cfg = null, sources = [], targets = [], items = [], dirs = [], source = localStorage.getItem('rm.m.source') || '', dir = '', current = null, active = $('m-video');

  function stars(rating, cb) { return starsNode(rating, cb, true); }
  async function init() {
    [cfg, sources, targets] = await Promise.all([api('/api/settings'), api('/api/sources'), api('/api/targets')]);
    const sel = $('m-source'); clear(sel);
    for (const s of sources.filter(x => x.enabled)) sel.appendChild(el('option', { value: s.id, text: s.name }));
    if (!sources.some(s => s.id === source && s.enabled)) source = sources.length ? sources.find(x => x.enabled)?.id || '' : '';
    sel.value = source;
    const ts = $('m-target'); clear(ts);
    for (const t of targets) ts.appendChild(el('option', { value: t.id, text: t.name }));
    const savedT = localStorage.getItem('rm.m.target'); if (savedT && targets.some(t => t.id === savedT)) ts.value = savedT;
    updateTargetRoot(); restoreSubdir(); loadList();
  }
  $('m-source').onchange = () => { source = $('m-source').value; dir = ''; localStorage.setItem('rm.m.source', source); loadList(); };
  $('m-target').onchange = () => { localStorage.setItem('rm.m.target', $('m-target').value); updateTargetRoot(); restoreSubdir(); };
  function subdirMap() { try { return JSON.parse(localStorage.getItem('rm.m.subdirs') || '{}') || {}; } catch { return {}; } }
  function saveSubdir() { const id = $('m-target').value, v = $('m-subdir').value; localStorage.setItem('rm.m.subdir', v); const m = subdirMap(); m[id] = v; localStorage.setItem('rm.m.subdirs', JSON.stringify(m)); }
  function restoreSubdir() { const m = subdirMap(), id = $('m-target').value; $('m-subdir').value = Object.prototype.hasOwnProperty.call(m, id) ? m[id] : (localStorage.getItem('rm.m.subdir') || ''); }
  $('m-subdir').addEventListener('input', saveSubdir);
  function updateTargetRoot() { const t = targets.find(x => x.id === $('m-target').value); if (t) $('m-target-root').value = t.path; }
  $('m-target-settings-toggle').onclick = () => { $('m-target-settings').hidden = !$('m-target-settings').hidden; };

  async function loadList() {
    const d = await api('/api/browse?source=' + encodeURIComponent(source) + '&path=' + encodeURIComponent(dir) + '&page_size=500');
    items = (d.items || []).filter(i => !i.organized && i.status !== 'missing');
    dirs = d.dirs || [];
    renderBreadcrumb(); renderList();
    $('m-summary').textContent = items.length + ' 个文件';
  }
  function renderBreadcrumb() {
    const b = clear($('m-breadcrumb'));
    b.appendChild(el('button', { text: '根目录', onclick: () => goDir('') }));
    let cur = '';
    for (const part of dir ? dir.split('/') : []) { cur = cur ? cur + '/' + part : part; const full = cur; b.appendChild(el('span', { text: ' / ' })); b.appendChild(el('button', { text: part, onclick: () => goDir(full) })); }
  }
  function goDir(d) { dir = d; clearStage(); loadList(); }
  function renderList() {
    const box = clear($('m-list'));
    for (const d of dirs) box.appendChild(el('div', { class: 'm-item', onclick: () => goDir(d) }, [el('span', { text: '📁 ' + d.split('/').pop() }), el('span', { text: '›', class: 'muted' })]));
    for (const it of items) {
      const st = it.watched ? '已看' : (it.position > 0 ? '在看' : '未看');
      box.appendChild(el('div', { class: 'm-item' + (current && current.id === it.id ? ' active' : ''), onclick: () => select(it) }, [
        el('div', { style: 'min-width:0' }, [el('div', { text: it.name, style: 'overflow:hidden;text-overflow:ellipsis;max-width:58vw;white-space:nowrap' }), el('small', { class: 'muted', text: fmtSize(it.size) + ' · ' + st })]),
        el('span', { style: 'color:var(--star)', text: it.rating ? '★'.repeat(it.rating) : '未评' }),
      ]));
    }
  }

  function select(it) {
    if (it.kind !== 'video' && it.kind !== 'audio') { toast('此格式不能内嵌播放'); return; }
    current = it;
    active = it.kind === 'audio' ? $('m-audio') : $('m-video');
    if (active === $('m-video')) { $('m-audio').pause(); $('m-audio').hidden = true; } else { $('m-video').pause(); $('m-video').hidden = true; }
    $('m-empty').hidden = true; active.hidden = false;
    active.src = RMBase() + '/api/media/' + it.id + '/stream'; active.load();
    active.ontimeupdate = () => { const now = Date.now(); if (now - (it._last || 0) > 5000) { it._last = now; sendProg(false); } };
    active.onplaying = () => sendProg(false, true);
    active.onended = () => sendProg(true, false);
    active.onloadedmetadata = () => { api('/api/media/' + it.id + '/duration', { method: 'POST', body: { duration: active.duration || 0, width: active.videoWidth || 0, height: active.videoHeight || 0 } }).catch(() => {}); if (it.position > 0 && it.position < active.duration - 5) active.currentTime = it.position; };
    active.onerror = () => toast('浏览器无法解码该文件，可尝试转码或下载', true);
    active.play().catch(() => {});
    $('m-name').textContent = it.name;
    $('m-seen').disabled = false; $('m-delete').disabled = false;
    renderStars(); renderList();
  }
  function RMBase() { return document.body.dataset.base || ''; }
  async function sendProg(ended, playing) {
    if (!current) return;
    try { const r = await api('/api/media/' + current.id + '/progress', { method: 'POST', body: { position: active.currentTime || 0, duration: active.duration || 0, ended, playing } }); current.watched = r.watched; current.position = r.position; renderList(); } catch { /* ignore transient progress error */ }
  }
  function renderStars() { $('m-stars').replaceChildren(...stars(current ? current.rating : 0, async (s) => { if (!current) { toast('请先选择视频'); return; } try { await api('/api/media/' + current.id + '/rating', { method: 'POST', body: { stars: s } }); current.rating = s; renderStars(); renderList(); } catch (e) { toast(e.message, true); } }).childNodes); }
  $('m-seen').onclick = async () => { if (!current) return; try { await api('/api/media/' + current.id + '/watched', { method: 'POST', body: { watched: true } }); current.watched = true; $('m-seen').textContent = '已看 ✓'; renderList(); toast('已标记为已看'); } catch (e) { toast(e.message, true); } };
  $('m-delete').onclick = async () => {
    if (!current) return;
    try {
      try { await api('/api/media/' + current.id, { method: 'DELETE' }); } catch (e) { if (!e.data || !e.data.need_confirm) throw e; if (!await RM.confirmModal('确认彻底删除', '永久删除「' + current.name + '」？此操作不可恢复。', '删除')) return; await api('/api/media/' + current.id + '?confirm=1', { method: 'DELETE' }); }
      toast('已删除'); clearStage(); loadList();
    } catch (e) { toast(e.message, true); }
  };
  function clearStage() { current = null; $('m-video').pause(); $('m-audio').pause(); $('m-video').hidden = true; $('m-audio').hidden = true; $('m-empty').hidden = false; $('m-name').textContent = '未选择'; $('m-seen').disabled = true; $('m-delete').disabled = true; $('m-seen').textContent = '已看'; renderStars(); }

  $('m-organize').onclick = async () => {
    const p = { target_id: $('m-target').value, source, dir, min_stars: cfg.organize.min_stars, only_watched: true, subdir: $('m-subdir').value.trim(), confirm: false };
    try {
      let r;
      try { r = await api('/api/organize/run', { method: 'POST', body: p }); }
      catch (e) {
        if (!e.data || !e.data.need_confirm) throw e;
        if (!await RM.confirmModal('整理已观看视频', '把当前目录下已看且评分 ≥ ' + p.min_stars + ' 星的 ' + (e.data.count || 0) + ' 个视频整理到所选目标。', '开始整理')) return;
        p.confirm = true; r = await api('/api/organize/run', { method: 'POST', body: p });
      }
      clearStage(); toast('整理已开始 #' + r.batch_id);
      const t = setInterval(async () => {
        try { const d = await api('/api/organize/batches/' + r.batch_id); if (d.batch.status !== 'running') { clearInterval(t); toast('整理完成：' + d.batch.ok_count + ' 成功，' + d.batch.fail_count + ' 失败'); loadList(); } } catch { clearInterval(t); }
      }, 800);
    } catch (e) { toast(e.message, true); }
  };
  $('m-newdir').onclick = () => {
    window.RMPathPicker.open({ targetId: $('m-target').value, mode: 'subdir', initialRel: $('m-subdir').value, title: '选择或新建目标子目录', onChoose: (rel) => { $('m-subdir').value = rel; saveSubdir(); toast(rel ? '已选子目录：' + rel : '已选目标根目录'); } });
  };
  async function saveTargetRoot() {
    const id = $('m-target').value, p = $('m-target-root').value.trim(); if (!p) return;
    try { const cur = await api('/api/settings'); const t = cur.targets.find(x => x.id === id); if (t) t.path = p; await api('/api/settings', { method: 'PUT', body: { targets: cur.targets } }); targets = await api('/api/targets'); updateTargetRoot(); toast('目标路径已保存'); } catch (e) { toast(e.message, true); }
  }
  $('m-target-root-browse').onclick = () => {
    window.RMPathPicker.open({ targetId: $('m-target').value, mode: 'root', initialRel: '', title: '选择目标路径', onChoose: (absP) => { $('m-target-root').value = absP; saveTargetRoot(); } });
  };
  $('m-target-root-save').onclick = saveTargetRoot;
  $('m-scan').onclick = async () => { try { await api('/api/scan', { method: 'POST', body: { source } }); toast('扫描中…'); setTimeout(() => loadList().catch(() => {}), 1500); } catch (e) { toast(e.message, true); } };

  init().catch(e => toast(e.message, true));
})();
