(() => {
  'use strict';
  const RM = window.RM;
  if (!RM || !document.getElementById('save-settings-btn')) return;
  const $ = id => document.getElementById(id);
  const { api, el, clear, toast } = RM;

  let cfg = null;
  const previewTimers = {};
  let hostPaths = {};
  let pathChecks = {};

  const CONFLICT_LABELS = [
    ['rename', '重命名 (1)'],
    ['suffix', '随机后缀'],
    ['skip', '跳过已存在'],
    ['overwrite', '覆盖已存在（谨慎）'],
  ];

  const TEMPLATE_VARS = [
    ['+ 星级', '{{ .Stars }}星'],
    ['+ 分类', '{{ .Tag }}'],
    ['+ 名字', '{{ .Name }}'],
    ['+ 日期', '{{ .Date }}'],
    ['+ 原名', '{{ .Original }}'],
  ];

  const SUBDIR_PRESETS = [
    ['按分类建目录（推荐）', '{{ .Tag }}'],
    ['按日期/分类', '{{ .Date }}/{{ .Tag }}'],
    ['平铺根目录', ''],
  ];

  function markDirty() {
    $('dirty-status').textContent = '● 有未保存的修改（点击右侧保存生效）';
  }

  function inputField(labelText, value, oninput, opts = {}) {
    const input = el('input', Object.assign({ value: value === undefined || value === null ? '' : value }, opts));
    input.addEventListener(opts.type === 'checkbox' ? 'change' : 'input', () => {
      oninput(opts.type === 'checkbox' ? input.checked : input.value);
      markDirty();
    });
    return el('label', {}, [labelText, input]);
  }

  function selectField(labelText, value, options, onchange) {
    const sel = el('select', { onchange: (e) => { onchange(e.target.value); markDirty(); } });
    for (const [v, label] of options) {
      sel.append(el('option', { value: v, text: label, selected: String(v) === String(value) }));
    }
    return el('label', {}, [labelText, sel]);
  }

  function checkField(labelText, value, onchange) {
    const cb = el('input', { type: 'checkbox', checked: Boolean(value), onchange: (e) => { onchange(e.target.checked); markDirty(); } });
    return el('label', { style: 'display:flex;flex-direction:row;align-items:center;gap:.5rem;align-self:end' }, [cb, labelText]);
  }

  function statusBadge(key) {
    const res = pathChecks[key];
    if (!res) return el('span', { class: 'cfg-badge pending', text: '未检测' });
    let label = '✗ 路径异常';
    if (res.ok) label = res.kind === 'target' ? '✓ 可写' : '✓ 可读';
    return el('span', {
      class: `cfg-badge ${res.ok ? 'ok' : 'fail'}`,
      text: label,
      title: res.message || '',
    });
  }

  function hostPathHintFor(containerVal, key) {
    const info = hostPaths[key];
    const val = String(containerVal || '').trim();
    if (info && val && val.startsWith(info.container)) {
      return `宿主机：${info.host}${val.slice(info.container.length)}`;
    }
    // Fall back to any known mount prefix in hostPaths so newly added entries also display host mapping.
    for (const entry of Object.values(hostPaths)) {
      if (entry && entry.container && entry.host && (val === entry.container || val.startsWith(`${entry.container}/`))) {
        return `宿主机：${entry.host}${val.slice(entry.container.length)}`;
      }
    }
    return '';
  }

  function buildPathField({ value, key, placeholder, title, browseClass, onChange }) {
    const wrap = el('div', { class: 'path-display cfg-path-field' });
    const row = el('div', { class: 'cfg-path-row' });
    const host = el('div', { class: 'path-dropdown-host cfg-path-input-host' });
    const input = el('input', {
      type: 'text',
      value: value || '',
      placeholder: placeholder || '/media/source1',
      spellcheck: 'false',
    });
    const hint = el('div', { class: 'muted host-path-hint' });
    const updateHint = (v) => {
      const txt = hostPathHintFor(v, key);
      hint.textContent = txt;
      hint.hidden = !txt;
    };

    input.addEventListener('input', () => {
      markDirty();
      updateHint(input.value);
      onChange(input.value);
    });

    host.append(input);
    window.RMPathDropdown.attach(input, { host });

    const browseBtn = el('button', {
      type: 'button',
      class: `ghost small ${browseClass || ''}`.trim(),
      text: '📁 浏览 / 新建',
      title: '打开目录浏览器选择或新建文件夹',
      onclick: () => {
        const root = input.value.trim() || '/media';
        window.RMPathPicker.open({
          root,
          useDirsAPI: true,
          mode: 'root',
          title: title || '选择目录',
          onChoose: (absP) => {
            input.value = absP;
            markDirty();
            updateHint(absP);
            onChange(absP);
            toast(`已选择目录：${absP}（别忘了点击底部保存设置）`);
          },
        });
      },
    });

    row.append(host, browseBtn);
    wrap.append(row, hint);
    updateHint(value);
    return { wrap, input };
  }

  function renderSources() {
    const box = clear($('sources-list'));
    if (!cfg.sources.length) {
      box.append(el('p', { class: 'muted', text: '还没有源路径，点击右上角「+ 添加源」开始配置。' }));
      return;
    }
    cfg.sources.forEach((s, i) => {
      const key = `source:${s.id}`;
      const card = el('div', { class: `cfg-card${s.enabled ? '' : ' is-disabled'}`, 'data-kind': 'source', 'data-index': String(i) });

      const enabledCb = el('input', {
        type: 'checkbox',
        checked: Boolean(s.enabled),
        onchange: (e) => {
          s.enabled = e.target.checked;
          markDirty();
          renderSources();
        },
      });
      const nameInput = el('input', {
        class: 'cfg-name-input',
        value: s.name || '',
        placeholder: '显示名称（如 下载库）',
        oninput: (e) => { s.name = e.target.value; markDirty(); },
      });
      const idInput = el('input', {
        class: 'cfg-id-input',
        value: s.id || '',
        placeholder: 'id',
        title: '唯一标识（仅字母/数字/-/_）',
        oninput: (e) => { s.id = e.target.value; markDirty(); },
      });

      const head = el('div', { class: 'cfg-card-head' }, [
        el('div', { class: 'cfg-card-title' }, [
          el('label', { class: 'cfg-toggle', title: '启用或停用此源' }, [
            enabledCb,
            el('span', { class: `cfg-state-dot ${s.enabled ? 'on' : 'off'}`, text: s.enabled ? '启用' : '停用' }),
          ]),
          nameInput,
          statusBadge(key),
        ]),
        el('div', { class: 'cfg-card-meta' }, [
          el('label', { class: 'cfg-inline-field' }, [el('span', { class: 'muted', text: 'ID' }), idInput]),
          el('button', {
            type: 'button',
            class: 'danger small',
            text: '移除',
            onclick: () => { cfg.sources.splice(i, 1); markDirty(); renderSources(); },
          }),
        ]),
      ]);

      const { wrap: pathWrap } = buildPathField({
        value: s.path,
        key,
        placeholder: '/media/source1',
        title: `选择源目录（${s.name || s.id}）`,
        browseClass: 'source-root-browse',
        onChange: (v) => { s.path = v; },
      });

      const excludeInput = el('input', {
        value: (s.exclude || []).join(', '),
        placeholder: '如 @eaDir, .*（逗号分隔）',
        onchange: (e) => {
          s.exclude = e.target.value.split(',').map(x => x.trim()).filter(Boolean);
          markDirty();
        },
      });

      const body = el('div', { class: 'cfg-card-body' }, [
        el('div', { class: 'cfg-field' }, [
          el('div', { class: 'cfg-field-label', text: '源目录路径（容器内路径）' }),
          pathWrap,
        ]),
        el('div', { class: 'cfg-field cfg-field-compact' }, [
          el('div', { class: 'cfg-field-label', text: '跳过 / 排除规则（可选，逗号分隔）' }),
          excludeInput,
        ]),
      ]);

      const errCheck = pathChecks[key];
      card.append(head, body);
      if (errCheck && !errCheck.ok && errCheck.message) {
        card.append(el('div', { class: 'cfg-card-alert fail-text', text: `⚠ ${errCheck.message}` }));
      }
      box.append(card);
    });
  }

  function renderTargets() {
    const box = clear($('targets-list'));
    if (!cfg.targets.length) {
      box.append(el('p', { class: 'muted', text: '还没有整理目标，点击右上角「+ 添加目标」开始配置。' }));
      return;
    }
    cfg.targets.forEach((t, i) => {
      const key = `target:${t.id}`;
      const card = el('div', { class: 'cfg-card', 'data-kind': 'target', 'data-index': String(i) });

      const previewCode = el('code', { class: 'cfg-preview-path', text: '正在计算预览…' });
      const previewErr = el('div', { class: 'fail-text', hidden: true });
      const updatePreview = () => {
        clearTimeout(previewTimers[i]);
        previewTimers[i] = setTimeout(async () => {
          try {
            const r = await api('/api/settings/preview-name', {
              method: 'POST',
              body: {
                template: t.template,
                subdir_template: t.subdir_template || '',
                stars: 4,
                tag: '走光',
                name: '示例标题',
                ext: 'mp4',
              },
            });
            const rootClean = String(t.path || '').replace(/\/+$/, '');
            previewCode.textContent = rootClean ? `${rootClean}/${r.path}` : r.path;
            previewErr.hidden = true;
          } catch (e) {
            previewErr.textContent = `模板有误：${e.message}`;
            previewErr.hidden = false;
          }
        }, 200);
      };

      const nameInput = el('input', {
        class: 'cfg-name-input',
        value: t.name || '',
        placeholder: '目标名称（如 整理库）',
        oninput: (e) => { t.name = e.target.value; markDirty(); },
      });
      const idInput = el('input', {
        class: 'cfg-id-input',
        value: t.id || '',
        placeholder: 'id',
        title: '唯一标识（仅字母/数字/-/_）',
        oninput: (e) => { t.id = e.target.value; markDirty(); },
      });
      const modeSelect = el('select', {
        class: 'cfg-mode-select',
        onchange: (e) => { t.mode = e.target.value; markDirty(); },
      }, [
        el('option', { value: 'move', text: '移动（移走源文件）', selected: t.mode === 'move' }),
        el('option', { value: 'copy', text: '复制（保留源文件）', selected: t.mode === 'copy' }),
      ]);
      const conflictSelect = el('select', {
        onchange: (e) => { t.on_conflict = e.target.value; markDirty(); },
      }, CONFLICT_LABELS.map(([v, label]) => el('option', { value: v, text: label, selected: t.on_conflict === v })));

      const head = el('div', { class: 'cfg-card-head' }, [
        el('div', { class: 'cfg-card-title' }, [
          nameInput,
          statusBadge(key),
        ]),
        el('div', { class: 'cfg-card-meta' }, [
          el('label', { class: 'cfg-inline-field' }, [el('span', { class: 'muted', text: 'ID' }), idInput]),
          el('button', {
            type: 'button',
            class: 'danger small',
            text: '移除',
            onclick: () => { cfg.targets.splice(i, 1); markDirty(); renderTargets(); renderForms(); },
          }),
        ]),
      ]);

      const { wrap: pathWrap } = buildPathField({
        value: t.path,
        key,
        placeholder: '/media/target1',
        title: `选择整理目标目录（${t.name || t.id}）`,
        browseClass: 'target-root-browse',
        onChange: (v) => { t.path = v; updatePreview(); },
      });

      const tplInput = el('input', {
        value: t.template || '',
        placeholder: '{{ .Stars }}星-{{ .Tag }}-{{ .Name }}',
        spellcheck: 'false',
        oninput: (e) => { t.template = e.target.value; markDirty(); updatePreview(); },
      });
      const tplChips = el('div', { class: 'cfg-chip-row' }, TEMPLATE_VARS.map(([label, token]) =>
        el('button', {
          type: 'button',
          class: 'cfg-chip',
          text: label,
          title: `插入 ${token}`,
          onclick: () => {
            const sep = tplInput.value && !tplInput.value.endsWith('-') && !tplInput.value.endsWith(' ') ? '-' : '';
            tplInput.value = `${tplInput.value}${sep}${token}`;
            t.template = tplInput.value;
            markDirty();
            updatePreview();
            tplInput.focus();
          },
        }),
      ));

      const subInput = el('input', {
        value: t.subdir_template || '',
        placeholder: '如 {{ .Tag }}（按分类建一层子目录）',
        spellcheck: 'false',
        oninput: (e) => { t.subdir_template = e.target.value; markDirty(); updatePreview(); },
      });
      const subChips = el('div', { class: 'cfg-chip-row' }, SUBDIR_PRESETS.map(([label, preset]) =>
        el('button', {
          type: 'button',
          class: `cfg-chip${(t.subdir_template || '') === preset ? ' active' : ''}`,
          text: label,
          onclick: () => {
            subInput.value = preset;
            t.subdir_template = preset;
            markDirty();
            updatePreview();
            for (const btn of subChips.querySelectorAll('.cfg-chip')) {
              btn.classList.toggle('active', btn.textContent === label);
            }
          },
        }),
      ));

      const previewBox = el('div', { class: 'cfg-preview-box' }, [
        el('span', { class: 'cfg-preview-label', text: '📁 最终落盘示例：' }),
        previewCode,
        previewErr,
      ]);

      const body = el('div', { class: 'cfg-card-body' }, [
        el('div', { class: 'cfg-field' }, [
          el('div', { class: 'cfg-field-label', text: '目标根目录（建议只填整理库根路径，由下方子目录模板自动分文件夹）' }),
          pathWrap,
        ]),
        el('div', { class: 'cfg-grid-2' }, [
          el('div', { class: 'cfg-field' }, [el('div', { class: 'cfg-field-label', text: '整理方式' }), modeSelect]),
          el('div', { class: 'cfg-field' }, [el('div', { class: 'cfg-field-label', text: '同名文件冲突处理' }), conflictSelect]),
        ]),
        el('div', { class: 'cfg-grid-2' }, [
          el('div', { class: 'cfg-field' }, [
            el('div', { class: 'cfg-field-label', text: '文件名模板' }),
            tplInput,
            tplChips,
          ]),
          el('div', { class: 'cfg-field' }, [
            el('div', { class: 'cfg-field-label', text: '子目录模板（决定文件夹层级）' }),
            subInput,
            subChips,
          ]),
        ]),
        previewBox,
      ]);

      updatePreview();
      card.append(head, body);
      const errCheck = pathChecks[key];
      if (errCheck && !errCheck.ok && errCheck.message) {
        card.append(el('div', { class: 'cfg-card-alert fail-text', text: `⚠ ${errCheck.message}` }));
      }
      box.append(card);
    });
  }

  function renderForms() {
    const o = clear($('organize-playback-fields'));
    o.append(selectField('默认目标', cfg.organize.default_target, [['', '未选择'], ...cfg.targets.map(t => [t.id, t.name])], v => { cfg.organize.default_target = v; }));
    o.append(inputField('最低评分 (1-5)', cfg.organize.min_stars, v => { cfg.organize.min_stars = Number(v); }, { type: 'number', min: 1, max: 5 }));
    o.append(inputField('已看阈值（% ，0 = 开播即算）', Math.round(cfg.playback.watched_threshold * 100), v => { cfg.playback.watched_threshold = Number(v) / 100; }, { type: 'number', min: 0, max: 100 }));
    o.append(checkField('一键整理要求已看', cfg.organize.require_watched, v => { cfg.organize.require_watched = v; }));
    o.append(checkField('复制整理后保留在列表（加「已整理」标签；移动整理始终移出列表）', cfg.organize.keep_organized_in_list, v => { cfg.organize.keep_organized_in_list = v; }));
    o.append(checkField('整理前二次确认', cfg.organize.confirm_organize, v => { cfg.organize.confirm_organize = v; }));
    o.append(checkField('记录续播进度', cfg.playback.save_progress, v => { cfg.playback.save_progress = v; }));
    o.append(checkField('标为未看时清零进度', cfg.playback.reset_progress_on_unwatch, v => { cfg.playback.reset_progress_on_unwatch = v; }));

    const su = clear($('scan-ui-fields'));
    su.append(checkField('启动时自动扫描', cfg.scan.on_start, v => { cfg.scan.on_start = v; }));
    su.append(inputField('定时扫描间隔（0 或 ≥1m，如 1h）', cfg.scan.interval, v => { cfg.scan.interval = v; }));
    su.append(checkField('删除前二次确认', cfg.ui.confirm_delete, v => { cfg.ui.confirm_delete = v; }));
    su.append(selectField('主题', cfg.ui.theme, [['auto', '跟随系统'], ['light', '浅色'], ['dark', '深色']], v => { cfg.ui.theme = v; localStorage.setItem('rm.theme', v); }));

    const tr = clear($('transcode-fields'));
    tr.append(checkField('启用实时/按需转码', cfg.transcode.enabled, v => { cfg.transcode.enabled = v; }));
    tr.append(selectField('硬件加速模式', cfg.transcode.hwaccel || 'auto', [
      ['auto', '自动检测（优先核显 VAAPI，失败回退 CPU）'],
      ['vaapi', '核显硬解/硬编（VAAPI）'],
      ['none', '仅 CPU 软编（libx264）'],
    ], v => { cfg.transcode.hwaccel = v; }));
    tr.append(inputField('VAAPI 设备路径', cfg.transcode.vaapi_device || '/dev/dri/renderD128', v => { cfg.transcode.vaapi_device = v; }));
    tr.append(inputField('HLS 分片时长（秒，2-10）', cfg.transcode.segment_seconds || 4, v => { cfg.transcode.segment_seconds = Number(v); }, { type: 'number' }));
    tr.append(inputField('ffmpeg 路径', cfg.transcode.ffmpeg, v => { cfg.transcode.ffmpeg = v; }));
    tr.append(inputField('缓存上限 (MB)', cfg.transcode.cache_max_mb, v => { cfg.transcode.cache_max_mb = Number(v); }, { type: 'number' }));
    tr.append(inputField('并发转码数', cfg.transcode.concurrency, v => { cfg.transcode.concurrency = Number(v); }, { type: 'number' }));
    loadTranscodeCaps();

    $('auth-username').value = cfg.auth.username;
    $('auth-username').oninput = () => { cfg.auth.username = $('auth-username').value; markDirty(); };
  }

  async function loadTranscodeCaps() {
    const elStatus = $('transcode-cap-status');
    if (!elStatus) return;
    try {
      const cap = await api('/api/transcode/capabilities');
      const ff = cap.ffmpeg_found && cap.ffprobe_found ? 'ffmpeg/ffprobe 就绪' : '缺少 ffmpeg 或 ffprobe';
      const hw = cap.vaapi_available ? `核显 VAAPI 可用（${cap.vaapi_device}）` : `核显 VAAPI 不可用，将使用 CPU 软编（${cap.vaapi_device}）`;
      elStatus.textContent = `当前环境：${ff} · ${hw}`;
      elStatus.className = cap.vaapi_available ? 'ok-text' : 'muted';
    } catch {
      elStatus.textContent = '';
    }
  }

  async function runPathChecks(showSummary = false) {
    try {
      const r = await api('/api/settings/test-paths', { method: 'POST', body: { sources: cfg.sources, targets: cfg.targets } });
      pathChecks = {};
      for (const x of (r.results || [])) {
        pathChecks[`${x.kind}:${x.id}`] = x;
      }
      renderSources();
      renderTargets();
      if (showSummary) {
        const box = clear($('path-test-result'));
        const okCount = (r.results || []).filter(x => x.ok).length;
        const total = (r.results || []).length;
        box.append(el('div', {
          class: okCount === total ? 'ok-text' : 'fail-text',
          style: 'margin-top:.6rem;font-size:.86rem',
          text: `路径检测完成：${okCount}/${total} 个目录正常（详情已同步显示在每张卡片右上角）`,
        }));
      }
    } catch (e) {
      if (showSummary) toast(e.message, true);
    }
  }

  async function load() {
    const data = await api('/api/settings');
    cfg = data.config || data;
    if (!cfg || !Array.isArray(cfg.sources) || !Array.isArray(cfg.targets) || !cfg.organize || !cfg.playback || !cfg.scan || !cfg.ui || !cfg.transcode) {
      throw new Error('设置数据格式异常，请刷新页面重试（若刚升级过可 Ctrl+F5 强制刷新）');
    }
    hostPaths = data.host_paths || {};
    pathChecks = {};
    clear($('path-test-result'));
    renderSources();
    renderTargets();
    renderForms();
    $('dirty-status').textContent = '配置已加载';
    runPathChecks(false);
  }

  $('add-source-btn').onclick = () => {
    let n = cfg.sources.length + 1;
    while (cfg.sources.some(s => s.id === `src${n}`)) n++;
    cfg.sources.push({ id: `src${n}`, name: '新源目录', path: `/media/source${n}`, enabled: true, exclude: ['@eaDir', '.*'] });
    markDirty();
    renderSources();
  };

  $('add-target-btn').onclick = () => {
    let n = cfg.targets.length + 1;
    while (cfg.targets.some(t => t.id === `dst${n}`)) n++;
    cfg.targets.push({
      id: `dst${n}`,
      name: '新整理目标',
      path: `/media/target${n}`,
      mode: 'move',
      on_conflict: 'rename',
      template: '{{ .Stars }}星-{{ .Tag }}-{{ .Name }}',
      subdir_template: '{{ .Tag }}',
    });
    markDirty();
    renderTargets();
    renderForms();
  };

  $('reload-btn').onclick = () => load().catch(e => toast(e.message, true));
  $('test-paths-btn').onclick = () => runPathChecks(true);

  $('save-settings-btn').onclick = async () => {
    $('settings-errors').hidden = true;
    try {
      const r = await api('/api/settings', { method: 'PUT', body: cfg });
      if (r.ok) {
        toast(r.scan_triggered ? '设置已保存并热生效，正在后台自动扫描新增/变更的源' : '设置已保存并热生效');
        await load();
        $('dirty-status').textContent = '已保存 ✓';
      }
    } catch (e) {
      const errs = (e.data && (e.data.errors || [e.message])) || [e.message];
      const box = $('settings-errors');
      clear(box);
      for (const x of errs) box.append(el('div', { text: x }));
      box.hidden = false;
      toast('保存失败，请检查标出的配置项', true);
    }
  };

  $('change-pass-btn').onclick = async () => {
    try {
      await api('/api/auth/password', { method: 'POST', body: { old: $('old-pass').value, new: $('new-pass').value } });
      $('old-pass').value = '';
      $('new-pass').value = '';
      toast('密码已修改，其它会话已失效');
    } catch (e) { toast(e.message, true); }
  };

  load().catch(e => toast(e.message, true));
})();
