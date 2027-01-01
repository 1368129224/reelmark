(() => {
  'use strict';
  const RM = window.RM;
  if (!RM || !document.getElementById('o-preview')) return;
  const $ = id => document.getElementById(id);
  const { api, el, clear, toast, fmtSize } = RM;

  let plan = null;
  let planStale = false;
  let cachedTargets = [];
  let running = false;
  let histPage = 1;
  const histPageSize = 20;
  let livePreviewTimer = null;

  const TEMPLATE_VARS = [
    ['+ 星级', '{{ .Stars }}星'],
    ['+ 分类', '{{ .Tag }}'],
    ['+ 标题', '{{ .Name }}'],
    ['+ 日期', '{{ .Date }}'],
    ['+ 序号', '{{ pad 2 .Index }}'],
    ['+ 原名', '{{ .Original }}'],
  ];
  const SUBDIR_PRESETS = [
    ['按分类建目录', '{{ .Tag }}'],
    ['按星级/分类', '{{ .Stars }}星/{{ .Tag }}'],
    ['按日期/分类', '{{ .Date }}/{{ .Tag }}'],
    ['平铺根目录', ''],
  ];

  function targetNameOf(id) {
    const t = cachedTargets.find(x => x.id === id);
    return t ? (t.name || t.id) : id;
  }

  function insertAtCursor(input, text) {
    const start = input.selectionStart ?? input.value.length;
    const end = input.selectionEnd ?? input.value.length;
    const before = input.value.slice(0, start);
    const after = input.value.slice(end);
    const sep = before && !before.endsWith('-') && !before.endsWith('/') && !before.endsWith(' ') ? '-' : '';
    input.value = `${before}${sep}${text}${after}`;
    const pos = before.length + sep.length + text.length;
    input.focus();
    try { input.setSelectionRange(pos, pos); } catch {}
    input.dispatchEvent(new Event('input', { bubbles: true }));
  }

  function initTemplateChips() {
    const tplBox = $('o-tpl-chips');
    if (tplBox) {
      clear(tplBox);
      for (const [label, token] of TEMPLATE_VARS) {
        tplBox.append(el('button', {
          type: 'button', class: 'cfg-chip', text: label, title: `插入 ${token}`,
          onclick: () => insertAtCursor($('o-template'), token),
        }));
      }
    }
    const subBox = $('o-sub-chips');
    if (subBox) {
      clear(subBox);
      for (const [label, preset] of SUBDIR_PRESETS) {
        subBox.append(el('button', {
          type: 'button', class: 'cfg-chip', text: label, 'data-preset': preset,
          onclick: () => {
            $('o-subdir-template').value = preset;
            syncSubChipHighlight();
            markPlanStale();
            scheduleLivePreview();
          },
        }));
      }
    }
  }

  function syncSubChipHighlight() {
    const cur = $('o-subdir-template').value;
    for (const btn of document.querySelectorAll('#o-sub-chips .cfg-chip')) {
      btn.classList.toggle('active', (btn.dataset.preset || '') === cur);
    }
  }

  function scheduleLivePreview() {
    clearTimeout(livePreviewTimer);
    livePreviewTimer = setTimeout(async () => {
      const code = $('o-live-preview'), errBox = $('o-live-preview-err');
      if (!code) return;
      try {
        const r = await api('/api/settings/preview-name', {
          method: 'POST',
          body: {
            target_id: $('o-target').value,
            template: $('o-template').value,
            subdir_template: $('o-subdir-template').value,
            stars: Math.max(1, Number($('o-min-stars').value) || 4),
            tag: '精选',
            name: '示例标题',
            ext: 'mp4',
          },
        });
        code.textContent = r.abs || r.path;
        if (errBox) errBox.hidden = true;
      } catch (e) {
        if (errBox) { errBox.textContent = `模板错误：${e.message}`; errBox.hidden = false; }
      }
    }, 200);
  }

  function markPlanStale() {
    if (plan) {
      planStale = true;
      if ($('o-stale-warn')) $('o-stale-warn').hidden = false;
    }
  }

  function applyTargetPreset() {
    const t = cachedTargets.find(x => x.id === $('o-target').value) || cachedTargets[0];
    if (!t) return;
    $('o-mode').value = t.mode;
    $('o-conflict').value = t.on_conflict;
    $('o-template').value = t.template;
    $('o-subdir-template').value = t.subdir_template || '';
    syncSubChipHighlight();
    markPlanStale();
    scheduleLivePreview();
  }

  async function initOptions() {
    const [sources, targets, settings] = await Promise.all([
      api('/api/sources'),
      api('/api/targets'),
      api('/api/settings').catch(() => null),
    ]);
    const qs = new URLSearchParams(location.search);
    const srcSel = $('o-source');
    clear(srcSel);
    srcSel.append(el('option', { value: '', text: '全部启用源' }));
    for (const s of (sources || []).filter(x => x.enabled)) {
      srcSel.append(el('option', { value: s.id, text: `${s.name || s.id} (${s.total})` }));
    }
    if (qs.get('source')) srcSel.value = qs.get('source');
    if (qs.get('dir')) $('o-dir').value = qs.get('dir');

    cachedTargets = targets || [];
    const tgtSel = $('o-target');
    clear(tgtSel);
    for (const t of cachedTargets) {
      tgtSel.append(el('option', { value: t.id, text: t.name || t.id }));
    }
    const cfg = settings && (settings.config || settings);
    if (cfg && cfg.organize) {
      if (cfg.organize.default_target && cachedTargets.some(t => t.id === cfg.organize.default_target)) {
        tgtSel.value = cfg.organize.default_target;
      }
      if (typeof cfg.organize.min_stars === 'number') {
        $('o-min-stars').value = String(cfg.organize.min_stars);
      }
      $('o-only-watched').checked = !!cfg.organize.require_watched;
    }
    applyTargetPreset();
  }

  function params() {
    return {
      target_id: $('o-target').value,
      source: $('o-source').value,
      dir: $('o-dir').value.trim(),
      min_stars: Number($('o-min-stars').value),
      only_watched: $('o-only-watched').checked,
      mode: $('o-mode').value,
      on_conflict: $('o-conflict').value,
      template: $('o-template').value,
      subdir_template: $('o-subdir-template').value,
    };
  }

  function conflictNote(conflict) {
    if (conflict === 'none') return '';
    if (conflict === 'exists') return '⚠ 同名已存在，将覆盖';
    if (conflict === 'rename') return '⚠ 同名避让，自动加序号 (n)';
    if (conflict === 'suffix') return '⚠ 同名避让，追加随机后缀';
    return '⚠ 冲突避让';
  }

  function syncPlanSelectionSummary() {
    if (!plan) return;
    const boxes = [...document.querySelectorAll('.plan-check')];
    const checkedBoxes = boxes.filter(c => c.checked);
    const allBox = $('o-all-plan');
    if (allBox) {
      allBox.checked = boxes.length > 0 && checkedBoxes.length === boxes.length;
      allBox.indeterminate = checkedBoxes.length > 0 && checkedBoxes.length < boxes.length;
    }
    const selSet = new Set(checkedBoxes.map(c => Number(c.dataset.id)));
    let selSize = 0;
    for (const it of plan.items) if (selSet.has(it.media_id)) selSize += (it.size || 0);
    const skippedSuffix = plan.skipped.length ? `；跳过 ${plan.skipped.length}` : '';
    $('o-summary').textContent = `已选 ${checkedBoxes.length}/${plan.count} 项，共 ${fmtSize(selSize)}${skippedSuffix}`;
  }

  function renderPlan() {
    const box = clear($('o-plan-box'));
    if (!plan) {
      $('o-summary').textContent = '';
      return;
    }
    if (!plan.items.length) {
      $('o-summary').textContent = `匹配 0 项${plan.skipped.length ? `；跳过 ${plan.skipped.length}` : ''}`;
      box.append(el('p', { class: 'muted', style: 'padding:.6rem 0', text: '当前筛选条件下没有需要整理的媒体项。' }));
    } else {
      const table = el('table');
      const thead = el('thead');
      const hr = el('tr');
      for (const h of ['选', '源文件', '目标落点', '冲突提示']) hr.append(el('th', { text: h }));
      thead.append(hr);
      table.append(thead);
      const tbody = el('tbody');
      for (const it of plan.items) {
        const cb = el('input', {
          type: 'checkbox', checked: true, class: 'plan-check', 'data-id': it.media_id,
          onchange: syncPlanSelectionSummary,
        });
        const note = conflictNote(it.conflict);
        tbody.append(el('tr', {}, [
          el('td', {}, cb),
          el('td', { text: it.src }),
          el('td', { text: it.resolved_dst || it.dst }),
          el('td', { text: note, class: note ? 'warn-text' : 'muted' }),
        ]));
      }
      table.append(tbody);
      box.append(table);
      syncPlanSelectionSummary();
    }
    if (plan.skipped && plan.skipped.length) {
      const details = el('details', { style: 'margin-top:.6rem' }, [
        el('summary', { class: 'muted', style: 'cursor:pointer;font-size:.84rem', text: `查看被跳过的 ${plan.skipped.length} 项` }),
        ...plan.skipped.map(s => el('div', { class: 'muted', style: 'padding:.18rem .4rem;font-size:.8rem', text: `跳过：${s.path}（${s.reason}）` })),
      ]);
      box.append(details);
    }
  }

  async function preview() {
    planStale = false;
    if ($('o-stale-warn')) $('o-stale-warn').hidden = true;
    if ($('o-job-failures')) $('o-job-failures').hidden = true;
    plan = await api('/api/organize/preview', { method: 'POST', body: params() });
    $('o-all-plan').checked = true;
    $('o-all-plan').indeterminate = false;
    renderPlan();
    return plan;
  }

  function setBusy(busy) {
    running = busy;
    $('o-run').disabled = busy;
    $('o-preview').disabled = busy;
  }

  function showProgress(text, pct) {
    const wrap = $('o-job-progress'), txt = $('o-job-text'), fill = $('o-job-fill');
    if (!wrap) return;
    if (!text) { wrap.hidden = true; return; }
    wrap.hidden = false;
    txt.textContent = text;
    fill.style.width = `${Math.min(100, Math.max(0, Math.round(pct || 0)))}%`;
  }

  async function showBatchFailures(batchId) {
    const box = $('o-job-failures');
    if (!box) return;
    try {
      const d = await api(`/api/organize/batches/${batchId}`);
      const errs = (d.items || []).filter(x => x.error);
      if (!errs.length) { box.hidden = true; return; }
      clear(box);
      box.append(el('strong', { text: `批次 #${batchId} 有 ${errs.length} 项执行失败：` }));
      for (const e of errs) {
        box.append(el('div', { text: `✗ ${e.src_path} → ${e.error}` }));
      }
      box.hidden = false;
    } catch { /* ignore */ }
  }

  function watchBatch(id) {
    let settled = false;
    const finish = async (b) => {
      if (settled) return;
      settled = true;
      clearInterval(timer);
      setBusy(false);
      showProgress('', 0);
      toast(`整理完成：${b.ok_count} 成功，${b.fail_count} 失败`, b.fail_count > 0);
      plan = null;
      planStale = false;
      renderPlan();
      await loadHistory();
      if (b.fail_count > 0) await showBatchFailures(id);
      if (b.status === 'done') preview().catch(() => {});
    };

    if (RM.onSSE) {
      RM.onSSE('organize', (ev) => {
        if (settled || Number(ev.batch_id) !== Number(id)) return;
        const total = Number(ev.total) || 1;
        const done = Number(ev.done || ((ev.ok || 0) + (ev.fail || 0)));
        if (ev.status === 'running') {
          showProgress(`批次 #${id} 执行中：${done}/${total}（成功 ${ev.ok || 0} / 失败 ${ev.fail || 0}）`, (done / total) * 100);
        } else {
          finish({ status: ev.status, ok_count: ev.ok || 0, fail_count: ev.fail || 0 });
        }
      });
    }

    const timer = setInterval(async () => {
      if (settled) { clearInterval(timer); return; }
      try {
        const d = await api(`/api/organize/batches/${id}`);
        const b = d.batch;
        const total = b.total || 1;
        const done = (b.ok_count || 0) + (b.fail_count || 0);
        if (b.status === 'running') {
          showProgress(`批次 #${id} 执行中：${done}/${total}（成功 ${b.ok_count} / 失败 ${b.fail_count}）`, (done / total) * 100);
          return;
        }
        await finish(b);
      } catch {
        clearInterval(timer);
        setBusy(false);
        showProgress('', 0);
      }
    }, 800);
  }

  function formatBatchItem(x) {
    const prefix = x.error ? `✗ ${x.error} | ` : '✓ ';
    const undone = x.undone_at ? '（已撤销）' : '';
    return `${prefix}${x.src_path} → ${x.dst_path}${undone}`;
  }

  async function loadHistory() {
    const box = clear($('o-history'));
    const d = await api(`/api/organize/batches?page=${histPage}&page_size=${histPageSize}`);
    const items = d.items || [];
    const total = d.total || 0;
    const totalPages = Math.max(1, Math.ceil(total / histPageSize));
    const pager = $('o-history-pager');
    if (pager) {
      pager.hidden = total <= histPageSize;
      $('o-hist-prev').disabled = histPage <= 1;
      $('o-hist-next').disabled = histPage >= totalPages;
      $('o-hist-page').textContent = `第 ${histPage} / ${totalPages} 页（共 ${total} 批）`;
    }
    if (!items.length) {
      box.append(el('p', { class: 'muted', text: '还没有整理批次记录' }));
      return;
    }
    const table = el('table');
    const thead = el('thead');
    const hr = el('tr');
    for (const h of ['批次', '时间', '整理目标', '方式', '结果', '状态', '操作']) hr.append(el('th', { text: h }));
    thead.append(hr);
    table.append(thead);
    const tb = el('tbody');
    const statusLabels = {
      done: ['已完成', 'ok'],
      running: ['执行中', 'pending'],
      undone: ['已撤销', 'pending'],
      undo_partial: ['部分撤销', 'fail'],
      failed: ['执行失败', 'fail'],
    };
    for (const b of items) {
      const detailBtn = el('button', { type: 'button', class: 'ghost small', text: '明细' });
      const canUndo = b.status !== 'running' && b.status !== 'undone' && b.ok_count > 0;
      const undoBtn = el('button', { type: 'button', class: 'ghost small', text: '撤销', disabled: !canUndo });
      const [stText, stCls] = statusLabels[b.status] || [b.status, 'pending'];
      const tr = el('tr', {}, [
        el('td', { text: `#${b.id}` }),
        el('td', { text: new Date(b.created_at * 1000).toLocaleString() }),
        el('td', { text: targetNameOf(b.target_id), title: b.target_id }),
        el('td', { text: b.mode === 'copy' ? '复制' : '移动' }),
        el('td', { text: `${b.ok_count} 成功 / ${b.fail_count} 失败` }),
        el('td', {}, el('span', { class: `cfg-badge ${stCls}`, text: stText })),
        el('td', {}, [detailBtn, document.createTextNode(' '), undoBtn]),
      ]);
      detailBtn.onclick = async () => {
        const next = tr.nextSibling && tr.nextSibling.classList && tr.nextSibling.classList.contains('detail-row');
        if (next) { tr.nextSibling.remove(); return; }
        detailBtn.disabled = true;
        detailBtn.textContent = '加载中…';
        try {
          const full = await api(`/api/organize/batches/${b.id}`);
          const pre = el('pre', { text: (full.items || []).map(formatBatchItem).join('\n') || '（无明细记录）' });
          tb.insertBefore(el('tr', { class: 'detail-row' }, [el('td', { colspan: 7 }, pre)]), tr.nextSibling);
        } catch (e) {
          toast(e.message, true);
        } finally {
          detailBtn.disabled = false;
          detailBtn.textContent = '明细';
        }
      };
      undoBtn.onclick = async () => {
        const ok = await RM.confirmModal(`撤销整理批次 #${b.id}`, '将按逆序把成功移动的媒体迁回来源目录、把复制的副本移除；若目标文件已被外部修改或删移则自动跳过并报告。', '确认撤销');
        if (!ok) return;
        undoBtn.disabled = true;
        try {
          const res = await api(`/api/organize/batches/${b.id}/undo`, { method: 'POST' });
          const fails = res.failed || [];
          toast(`已撤销 ${res.restored} 项${fails.length ? `，失败 ${fails.length} 项` : ''}`, fails.length > 0);
          const fbox = $('o-job-failures');
          if (fbox) {
            if (fails.length) {
              clear(fbox);
              fbox.append(el('strong', { text: `批次 #${b.id} 撤销时跳过/失败 ${fails.length} 项：` }));
              for (const f of fails) fbox.append(el('div', { text: `✗ ${f.dst}：${f.error}` }));
              fbox.hidden = false;
            } else {
              fbox.hidden = true;
            }
          }
          await loadHistory();
        } catch (e) {
          toast(e.message, true);
          undoBtn.disabled = false;
        }
      };
      tb.append(tr);
    }
    table.append(tb);
    box.append(table);
  }

  async function runOrganize() {
    if (running) return;
    if (planStale) {
      const okRe = await RM.confirmModal('预览已过期', '你在生成预览后修改了筛选条件或模板，是否先刷新预览再确认执行？', '重新预览');
      if (okRe) await preview();
      return;
    }
    const p = params();
    if (plan) {
      const checked = [...document.querySelectorAll('.plan-check')].filter(c => c.checked).map(c => Number(c.dataset.id));
      if (!checked.length) {
        toast('请至少勾选一个要整理的媒体项', true);
        return;
      }
      p.ids = checked;
    }
    p.confirm = false;
    setBusy(true);
    try {
      let data;
      try {
        data = await api('/api/organize/run', { method: 'POST', body: p });
      } catch (e) {
        if (!e.data || !e.data.need_confirm) throw e;
        const verb = p.mode === 'move' ? '移动' : '复制';
        const ok = await RM.confirmModal('确认开始整理', `将${verb} ${e.data.count || 0} 个媒体项（${fmtSize(e.data.total_size || 0)}）到「${targetNameOf(p.target_id)}」。`, '开始整理');
        if (!ok) { setBusy(false); return; }
        p.confirm = true;
        data = await api('/api/organize/run', { method: 'POST', body: p });
      }
      toast(`整理批次 #${data.batch_id} 已开始`);
      showProgress(`批次 #${data.batch_id} 已入队…`, 5);
      watchBatch(data.batch_id);
    } catch (e) {
      setBusy(false);
      toast(e.message, true);
    }
  }

  // Event wiring
  $('o-target').addEventListener('change', applyTargetPreset);
  for (const id of ['o-source', 'o-dir', 'o-min-stars', 'o-only-watched', 'o-mode', 'o-conflict', 'o-template', 'o-subdir-template']) {
    const node = $(id);
    if (!node) continue;
    node.addEventListener(node.tagName === 'INPUT' && node.type !== 'checkbox' ? 'input' : 'change', () => {
      markPlanStale();
      if (id === 'o-subdir-template') syncSubChipHighlight();
      if (id === 'o-template' || id === 'o-subdir-template' || id === 'o-min-stars') scheduleLivePreview();
    });
  }
  if ($('o-dir-clear')) $('o-dir-clear').onclick = () => { $('o-dir').value = ''; markPlanStale(); };
  $('o-all-plan').onchange = () => {
    for (const c of document.querySelectorAll('.plan-check')) c.checked = $('o-all-plan').checked;
    syncPlanSelectionSummary();
  };
  $('o-preview').onclick = () => preview().catch(e => toast(e.message, true));
  $('o-run').onclick = () => runOrganize();
  $('o-refresh-history').onclick = () => loadHistory().catch(e => toast(e.message, true));
  if ($('o-hist-prev')) $('o-hist-prev').onclick = () => { if (histPage > 1) { histPage--; loadHistory().catch(() => {}); } };
  if ($('o-hist-next')) $('o-hist-next').onclick = () => { histPage++; loadHistory().catch(() => {}); };

  initTemplateChips();
  initOptions().then(() => loadHistory()).catch(e => toast(e.message, true));
})();
