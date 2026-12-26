(() => {
  'use strict';
  const RM = window.RM; if (!RM || !document.getElementById('save-settings-btn')) return;
  const $ = id => document.getElementById(id), { api, el, clear, toast } = RM;
  let cfg = null, previewTimers = {}, hostPaths = {};

  function inputField(labelText, value, oninput, opts = {}) {
    const input = el('input', Object.assign({ value: value === undefined || value === null ? '' : value }, opts));
    input.addEventListener(opts.type === 'checkbox' ? 'change' : 'input', () => {
      oninput(opts.type === 'checkbox' ? input.checked : input.value);
      $('dirty-status').textContent = '● 有未保存的修改';
    });
    return el('label', {}, [labelText, input]);
  }
  function selectField(labelText, value, options, onchange) {
    const sel = el('select', { onchange: (e) => { onchange(e.target.value); $('dirty-status').textContent = '● 有未保存的修改'; } });
    for (const [v, label] of options) sel.appendChild(el('option', { value: v, text: label, selected: String(v) === String(value) }));
    return el('label', {}, [labelText, sel]);
  }
  function checkField(labelText, value, onchange) {
    const cb = el('input', { type: 'checkbox', checked: !!value, onchange: (e) => { onchange(e.target.checked); $('dirty-status').textContent = '● 有未保存的修改'; } });
    return el('label', { style: 'display:flex;flex-direction:row;align-items:center;gap:.5rem;align-self:end' }, [cb, labelText]);
  }
  function removeBtn(onclick) { return el('button', { type: 'button', class: 'danger small', text: '移除', onclick }); }

  function pathCell(containerPath, key) {
    const wrap = el('div', { class: 'path-display' });
    const hint = el('div', { class: 'muted host-path-hint' });
    const updateHint = (containerVal) => {
      const info = hostPaths[key];
      const val = containerVal.trim();
      if (info && val && val.startsWith(info.container)) {
        hint.textContent = `宿主机：${info.host + val.slice(info.container.length)}`;
        hint.hidden = false;
      } else {
        hint.hidden = true;
      }
    };
    const { host, input } = makePathInput(containerPath, updateHint);
    // RMPathDropdown.attach creates and mounts its own dropdown panel inside host.
    wrap.append(host, hint);
    updateHint(containerPath);
    return { wrap, input, updateHint };
  }
  function makePathInput(value, onInput) {
    const host = el('div', { class: 'path-dropdown-host' });
    const input = el('input', { value, oninput: () => { markDirty(); if (onInput) onInput(input.value); }, style: 'width:100%;min-width:190px' });
    host.appendChild(input);
    return { host, input };
  }
  function sourcePathInput(s, key) {
    const { wrap, updateHint } = pathCell(s.path, key);
    const input = wrap.querySelector('input');
    window.RMPathDropdown.attach(input, { host: wrap.querySelector('.path-dropdown-host'), hide: () => {} });
    input.addEventListener('input', () => { s.path = input.value; updateHint(input.value); });
    return wrap;
  }

  function renderSources() {
    const box = clear($('sources-list'));
    if (!cfg.sources.length) { box.appendChild(el('p', { class: 'muted', text: '还没有源，点击右上角「添加源」。' })); return; }
    const table = el('table'), trh = el('tr');
    for (const h of ['id', '名称', '路径', '启用', '排除规则（逗号分隔）', '']) trh.appendChild(el('th', { text: h }));
    table.appendChild(el('thead', {}, trh)); const tb = el('tbody');
    cfg.sources.forEach((s, i) => {
      tb.appendChild(el('tr', {}, [
        el('td', {}, el('input', { value: s.id, oninput: e => { s.id = e.target.value; markDirty(); }, style: 'width:100px' })),
        el('td', {}, el('input', { value: s.name, oninput: e => { s.name = e.target.value; markDirty(); }, style: 'width:110px' })),
        el('td', {}, sourcePathInput(s, `source:${s.id}`)),
        el('td', {}, el('input', { type: 'checkbox', checked: s.enabled, onchange: e => { s.enabled = e.target.checked; markDirty(); } })),
        el('td', {}, el('input', { value: (s.exclude || []).join(', '), onchange: e => { s.exclude = e.target.value.split(',').map(x => x.trim()).filter(Boolean); markDirty(); }, style: 'width:150px' })),
        el('td', {}, removeBtn(() => { cfg.sources.splice(i, 1); markDirty(); renderSources(); })),
      ]));
    });
    table.appendChild(tb); box.appendChild(table);
  }

  function renderTargets() {
    const box = clear($('targets-list'));
    if (!cfg.targets.length) { box.appendChild(el('p', { class: 'muted', text: '还没有整理目标，点击右上角「添加目标」。' })); return; }
    const table = el('table'), trh = el('tr');
    for (const h of ['id', '名称', '目标根目录', '方式', '冲突', '命名模板 / 实时预览', '子目录模板（按分类建目录，如 {{ .Tag }}）', '']) trh.appendChild(el('th', { text: h }));
    table.appendChild(el('thead', {}, trh)); const tb = el('tbody');
    cfg.targets.forEach((t, i) => {
      const preview = el('div', { class: 'muted', style: 'font-size:.76rem;margin-top:.25rem' });
      const previewIt = () => {
        clearTimeout(previewTimers[i]);
        previewTimers[i] = setTimeout(async () => {
          try { const r = await api('/api/settings/preview-name', { method: 'POST', body: { template: t.template, subdir_template: t.subdir_template, stars: 4, tag: '走光', name: '示例标题', ext: 'mp4' } }); preview.textContent = `预览：${r.path}`; preview.style.color = ''; }
          catch (e) { preview.textContent = e.message; preview.style.color = 'var(--danger)'; }
        }, 250);
      };
      const mkMode = el('select', { onchange: e => { t.mode = e.target.value; markDirty(); } }, [el('option', { value: 'move', text: '移动', selected: t.mode === 'move' }), el('option', { value: 'copy', text: '复制', selected: t.mode === 'copy' })]);
      const mkConflict = el('select', { onchange: e => { t.on_conflict = e.target.value; markDirty(); } }, ['rename', 'suffix', 'skip', 'overwrite'].map(v => el('option', { value: v, text: v, selected: t.on_conflict === v })));
      previewIt();
      const { wrap: pathCellEl, updateHint } = pathCell(t.path, `target:${t.id}`);
      const pathInput = pathCellEl.querySelector('input');
      pathInput.addEventListener('input', () => { t.path = pathInput.value; updateHint(pathInput.value); });
      const browseBtn = el('button', { type: 'button', class: 'ghost small target-root-browse', 'data-id': t.id, text: '📁 选/建', title: '从弹窗选择或新建目标目录', onclick: async () => {
        try {
          const existing = await api('/api/targets');
          if (!existing.some(x => x.id === t.id)) { toast('请先在底部点击「保存设置」保存该目标，再选择子目录', true); return; }
          window.RMPathPicker.open({ targetId: t.id, mode: 'root', initialRel: '', title: `选择目标目录（${t.name}）`, onChoose: (absP) => {
            t.path = absP; pathInput.value = absP; markDirty(); toast(`已选择目标路径：${absP}（点击底部保存生效）`);
          } });
        } catch (e) { toast(e.message, true); }
      } });
      const pathHost = pathCellEl.querySelector('.path-dropdown-host');
      window.RMPathDropdown.attach(pathInput, { host: pathHost });
      pathHost.appendChild(browseBtn);
      tb.appendChild(el('tr', {}, [
        el('td', {}, el('input', { value: t.id, oninput: e => { t.id = e.target.value; markDirty(); }, style: 'width:90px' })),
        el('td', {}, el('input', { value: t.name, oninput: e => { t.name = e.target.value; markDirty(); }, style: 'width:100px' })),
        el('td', {}, pathCellEl),
        el('td', {}, mkMode), el('td', {}, mkConflict),
        el('td', {}, [el('input', { value: t.template, oninput: e => { t.template = e.target.value; markDirty(); previewIt(); }, style: 'width:100%;min-width:240px' }), preview]),
        el('td', {}, el('input', { value: t.subdir_template || '', oninput: e => { t.subdir_template = e.target.value; markDirty(); previewIt(); }, style: 'min-width:140px' })),
        el('td', {}, removeBtn(() => { cfg.targets.splice(i, 1); markDirty(); renderTargets(); })),
      ]));
    });
    table.appendChild(tb); box.appendChild(table);
  }

  function renderForms() {
    const o = clear($('organize-playback-fields'));
    o.appendChild(selectField('默认目标', cfg.organize.default_target, [['', '未选择'], ...cfg.targets.map(t => [t.id, t.name])], v => cfg.organize.default_target = v));
    o.appendChild(inputField('最低评分 (1-5)', cfg.organize.min_stars, v => cfg.organize.min_stars = Number(v), { type: 'number', min: 1, max: 5 }));
    o.appendChild(inputField('已看阈值（% ，0 = 开播即算）', Math.round(cfg.playback.watched_threshold * 100), v => cfg.playback.watched_threshold = Number(v) / 100, { type: 'number', min: 0, max: 100 }));
    o.appendChild(checkField('一键整理要求已看', cfg.organize.require_watched, v => cfg.organize.require_watched = v));
    o.appendChild(checkField('复制整理后保留在列表（加「已整理」标签；移动整理始终移出列表）', cfg.organize.keep_organized_in_list, v => cfg.organize.keep_organized_in_list = v));
    o.appendChild(checkField('整理前二次确认', cfg.organize.confirm_organize, v => cfg.organize.confirm_organize = v));
    o.appendChild(checkField('记录续播进度', cfg.playback.save_progress, v => cfg.playback.save_progress = v));
    o.appendChild(checkField('标为未看时清零进度', cfg.playback.reset_progress_on_unwatch, v => cfg.playback.reset_progress_on_unwatch = v));

    const su = clear($('scan-ui-fields'));
    su.appendChild(checkField('启动时自动扫描', cfg.scan.on_start, v => cfg.scan.on_start = v));
    su.appendChild(inputField('定时扫描间隔（0 或 ≥1m，如 1h）', cfg.scan.interval, v => cfg.scan.interval = v));
    su.appendChild(checkField('删除前二次确认', cfg.ui.confirm_delete, v => cfg.ui.confirm_delete = v));
    su.appendChild(selectField('主题', cfg.ui.theme, [['auto', '跟随系统'], ['light', '浅色'], ['dark', '深色']], v => { cfg.ui.theme = v; localStorage.setItem('rm.theme', v); }));

    const tr = clear($('transcode-fields'));
    tr.appendChild(checkField('启用按需转码（M4）', cfg.transcode.enabled, v => cfg.transcode.enabled = v));
    tr.appendChild(inputField('ffmpeg 路径', cfg.transcode.ffmpeg, v => cfg.transcode.ffmpeg = v));
    tr.appendChild(inputField('缓存上限 (MB)', cfg.transcode.cache_max_mb, v => cfg.transcode.cache_max_mb = Number(v), { type: 'number' }));
    tr.appendChild(inputField('并发转码数', cfg.transcode.concurrency, v => cfg.transcode.concurrency = Number(v), { type: 'number' }));

    $('auth-username').value = cfg.auth.username;
    $('auth-username').oninput = () => { cfg.auth.username = $('auth-username').value; markDirty(); };
  }
  function markDirty() { $('dirty-status').textContent = '● 有未保存的修改'; }

  async function load() {
    const data = await api('/api/settings');
    cfg = data.config || data;
    if (!cfg || !Array.isArray(cfg.sources) || !Array.isArray(cfg.targets) || !cfg.organize || !cfg.playback || !cfg.scan || !cfg.ui || !cfg.transcode) {
      throw new Error('设置数据格式异常，请刷新页面重试（若刚升级过可 Ctrl+F5 强制刷新）');
    }
    hostPaths = data.host_paths || {};
    renderSources(); renderTargets(); renderForms();
    $('dirty-status').textContent = '配置已加载';
  }
  $('add-source-btn').onclick = () => { let n = cfg.sources.length + 1; while (cfg.sources.some(s => s.id === `src${n}`)) n++; cfg.sources.push({ id: `src${n}`, name: '新源', path: `/media/source${n}`, enabled: true, exclude: ['@eaDir', '.*'] }); markDirty(); renderSources(); };
  $('add-target-btn').onclick = () => { let n = cfg.targets.length + 1; while (cfg.targets.some(t => t.id === `dst${n}`)) n++; cfg.targets.push({ id: `dst${n}`, name: '新目标', path: `/media/target${n}`, mode: 'move', on_conflict: 'rename', template: '{{ .Stars }}星-{{ .Tag }}-{{ .Name }}', subdir_template: '' }); markDirty(); renderTargets(); renderForms(); };
  $('reload-btn').onclick = () => load().catch(e => toast(e.message, true));
  $('test-paths-btn').onclick = async () => {
    try {
      const r = await api('/api/settings/test-paths', { method: 'POST', body: { sources: cfg.sources, targets: cfg.targets } });
      const box = clear($('path-test-result'));
      box.appendChild(el('ul', {}, r.results.map(x => el('li', { text: (x.ok ? '✓ ' : '✗ ') + x.kind + ' [' + x.id + '] ' + x.path + '：' + x.message, style: 'color:' + (x.ok ? 'var(--ok)' : 'var(--danger)') }))));
    } catch (e) { toast(e.message, true); }
  };
  $('save-settings-btn').onclick = async () => {
    $('settings-errors').hidden = true;
    try {
      const r = await api('/api/settings', { method: 'PUT', body: cfg });
      if (r.ok) { toast('设置已保存并热生效'); await load(); $('dirty-status').textContent = '已保存 ✓'; }
    } catch (e) {
      const errs = (e.data && (e.data.errors || [e.message])) || [e.message];
      const box = $('settings-errors'); clear(box); for (const x of errs) box.appendChild(el('div', { text: x })); box.hidden = false;
      toast('保存失败，请检查标出的配置项', true);
    }
  };
  $('change-pass-btn').onclick = async () => {
    try { await api('/api/auth/password', { method: 'POST', body: { old: $('old-pass').value, new: $('new-pass').value } }); $('old-pass').value = ''; $('new-pass').value = ''; toast('密码已修改，其它会话已失效'); }
    catch (e) { toast(e.message, true); }
  };
  load().catch(e => toast(e.message, true));
})();
