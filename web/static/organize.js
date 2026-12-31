(() => {
  'use strict';
  const RM = window.RM;
  if (!RM || !document.getElementById('o-preview')) return;
  const $ = id => document.getElementById(id);
  const { api, el, clear, toast, fmtSize } = RM;
  let plan = null;
  let cachedTargets = [];

  function applyTargetPreset() {
    const apply = list => {
      const t = list.find(x => x.id === $('o-target').value) || list[0];
      if (!t) return;
      $('o-mode').value = t.mode;
      $('o-conflict').value = t.on_conflict;
      $('o-template').value = t.template;
      $('o-subdir-template').value = t.subdir_template || '';
    };
    if (cachedTargets.length) { apply(cachedTargets); return; }
    api('/api/targets').then(list => { cachedTargets = list || []; apply(cachedTargets); }).catch(() => {});
  }
  $('o-target').addEventListener('change', applyTargetPreset);

  async function initOptions() {
    const [sources, targets] = await Promise.all([api('/api/sources'), api('/api/targets')]);
    const srcSel = $('o-source');
    const prevSrc = srcSel.value;
    clear(srcSel);
    srcSel.append(el('option', { value: '', text: '全部源' }));
    for (const s of (sources || [])) {
      srcSel.append(el('option', { value: s.id, text: s.name || s.id }));
    }
    if (prevSrc) srcSel.value = prevSrc;

    cachedTargets = targets || [];
    const tgtSel = $('o-target');
    const prevTgt = tgtSel.value;
    clear(tgtSel);
    for (const t of cachedTargets) {
      tgtSel.append(el('option', { value: t.id, text: t.name || t.id }));
    }
    if (prevTgt) tgtSel.value = prevTgt;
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

  async function preview() {
    plan = await api('/api/organize/preview', { method: 'POST', body: params() });
    $('o-all-plan').checked = true;
    renderPlan();
    return plan;
  }

  function conflictNote(conflict) {
    if (conflict === 'none') return '';
    return conflict === 'exists' ? '⚠ 已存在，将覆盖' : '⚠ 已存在，将避让';
  }

  function renderPlan() {
    const box = clear($('o-plan-box'));
    if (!plan) return;
    const skippedSuffix = plan.skipped.length ? `；跳过 ${plan.skipped.length}` : '';
    $('o-summary').textContent = `${plan.count} 个文件，共 ${fmtSize(plan.total_size)}${skippedSuffix}`;
    const table = el('table');
    const thead = el('thead');
    const hr = el('tr');
    for (const h of ['选', '源文件', '目标文件', '提示']) {
      hr.append(el('th', { text: h }));
    }
    thead.append(hr);
    table.append(thead);
    const tbody = el('tbody');
    for (const it of plan.items) {
      const cb = el('input', { type: 'checkbox', checked: true, class: 'plan-check', 'data-id': it.media_id });
      const note = conflictNote(it.conflict);
      tbody.append(el('tr', {}, [
        el('td', {}, cb),
        el('td', { text: it.src }),
        el('td', { text: it.dst }),
        el('td', { text: note, class: note ? 'warn-text' : 'muted' }),
      ]));
    }
    table.append(tbody);
    box.append(table);
    for (const s of plan.skipped) {
      box.append(el('div', { class: 'muted', style: 'padding:.2rem .4rem;font-size:.8rem', text: `跳过：${s.path}（${s.reason}）` }));
    }
  }

  $('o-all-plan').onchange = () => {
    for (const c of document.querySelectorAll('.plan-check')) {
      c.checked = $('o-all-plan').checked;
    }
  };

  function pollBatch(id) {
    const timer = setInterval(async () => {
      try {
        const d = await api(`/api/organize/batches/${id}`);
        const b = d.batch;
        if (b.status === 'running') {
          $('o-summary').textContent = `执行中 ${b.ok_count} 成功 / ${b.fail_count} 失败…`;
          return;
        }
        clearInterval(timer);
        toast(`整理完成：${b.ok_count} 成功，${b.fail_count} 失败`);
        plan = null;
        renderPlan();
        loadHistory();
        if (b.status === 'done') preview().catch(() => {});
      } catch {
        clearInterval(timer);
      }
    }, 700);
  }

  function formatBatchItem(x) {
    const prefix = x.error ? `✗ ${x.error}` : '✓ ';
    const undone = x.undone_at ? '（已撤销）' : '';
    return `${prefix}${x.src_path} → ${x.dst_path}${undone}`;
  }

  async function loadHistory() {
    const box = clear($('o-history'));
    const d = await api('/api/organize/batches');
    if (!d.items || !d.items.length) {
      box.append(el('p', { class: 'muted', text: '还没有整理记录' }));
      return;
    }
    const table = el('table');
    const thead = el('thead');
    const hr = el('tr');
    for (const h of ['批次', '时间', '目标', '方式', '结果', '状态', '操作']) {
      hr.append(el('th', { text: h }));
    }
    thead.append(hr);
    table.append(thead);
    const tb = el('tbody');
    const statusLabels = { done: ['已完成', 'ok'], running: ['执行中', 'pending'], undone: ['已撤销', 'pending'], failed: ['有失败', 'fail'] };
    for (const b of d.items) {
      const detailBtn = el('button', { class: 'ghost small', text: '明细' });
      const undoBtn = el('button', { class: 'ghost small', text: '撤销', disabled: b.status === 'running' });
      const [stText, stCls] = statusLabels[b.status] || [b.status, 'pending'];
      const tr = el('tr', {}, [
        el('td', { text: `#${b.id}` }),
        el('td', { text: new Date(b.created_at * 1000).toLocaleString() }),
        el('td', { text: b.target_id }),
        el('td', { text: b.mode === 'copy' ? '复制' : '移动' }),
        el('td', { text: `${b.ok_count} 成功 / ${b.fail_count} 失败` }),
        el('td', {}, el('span', { class: `cfg-badge ${stCls}`, text: stText })),
        el('td', {}, [detailBtn, document.createTextNode(' '), undoBtn]),
      ]);
      detailBtn.onclick = async () => {
        const next = tr.nextSibling && tr.nextSibling.classList && tr.nextSibling.classList.contains('detail-row');
        if (next) { tr.nextSibling.remove(); return; }
        const full = await api(`/api/organize/batches/${b.id}`);
        const pre = el('pre', { text: (full.items || []).map(formatBatchItem).join('\n') });
        tb.insertBefore(el('tr', { class: 'detail-row' }, [el('td', { colspan: 7 }, pre)]), tr.nextSibling);
      };
      undoBtn.onclick = async () => {
        const ok = await RM.confirmModal(`撤销整理批次 #${b.id}`, '将把成功移动的文件移回原位、复制的文件从目标位置移除；原文件已被外部改动时会跳过并报告。', '撤销');
        if (!ok) return;
        try {
          const res = await api(`/api/organize/batches/${b.id}/undo`, { method: 'POST' });
          const failMsg = (res.failed || []).length ? `，失败 ${res.failed.length} 项` : '';
          toast(`已撤销 ${res.restored} 项${failMsg}`);
          loadHistory();
        } catch (e) {
          toast(e.message, true);
        }
      };
      tb.append(tr);
    }
    table.append(tb);
    box.append(table);
  }

  $('o-preview').onclick = () => preview().catch(e => toast(e.message, true));
  $('o-run').onclick = () => runFixed().catch(e => toast(e.message, true));

  async function runFixed() {
    const p = params();
    const checked = [...document.querySelectorAll('.plan-check')].filter(c => c.checked).map(c => Number(c.dataset.id));
    if (plan && checked.length) p.ids = checked;
    p.confirm = false;
    let data;
    try {
      data = await api('/api/organize/run', { method: 'POST', body: p });
    } catch (e) {
      if (!e.data || !e.data.need_confirm) throw e;
      const verb = p.mode === 'move' ? '移动' : '复制';
      const ok = await RM.confirmModal('确认开始整理', `${verb} ${e.data.count || 0} 个文件（${fmtSize(e.data.total_size || 0)}）到选定目标。`, '开始整理');
      if (!ok) return;
      p.confirm = true;
      data = await api('/api/organize/run', { method: 'POST', body: p });
    }
    toast(`整理任务已开始 #${data.batch_id}`);
    pollBatch(data.batch_id);
  }

  $('o-refresh-history').onclick = () => loadHistory().catch(e => toast(e.message, true));
  initOptions().catch(e => toast(e.message, true));
  loadHistory().catch(e => toast(e.message, true));
})();
