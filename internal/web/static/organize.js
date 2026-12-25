(() => {
  'use strict';
  const RM = window.RM; if (!RM || !document.getElementById('o-preview')) return;
  const $ = id => document.getElementById(id), { api, el, clear, toast, fmtSize } = RM;
  let plan = null;

  function applyTargetPreset() {
    api('/api/targets').then(list => {
      const t = list.find(x => x.id === $('o-target').value) || list[0];
      if (t) { $('o-mode').value = t.mode; $('o-conflict').value = t.on_conflict; $('o-template').value = t.template; $('o-subdir-template').value = t.subdir_template || ''; }
    }).catch(() => {});
  }
  $('o-target').addEventListener('change', applyTargetPreset);

  function params() {
    return { target_id: $('o-target').value, source: $('o-source').value, dir: $('o-dir').value.trim(), min_stars: Number($('o-min-stars').value), only_watched: $('o-only-watched').checked, mode: $('o-mode').value, on_conflict: $('o-conflict').value, template: $('o-template').value, subdir_template: $('o-subdir-template').value };
  }

  async function preview() {
    plan = await api('/api/organize/preview', { method: 'POST', body: params() });
    $('o-all-plan').checked = true;
    renderPlan();
    return plan;
  }
  function renderPlan() {
    const box = clear($('o-plan-box'));
    if (!plan) return;
    $('o-summary').textContent = plan.count + ' 个文件，共 ' + fmtSize(plan.total_size) + (plan.skipped.length ? '；跳过 ' + plan.skipped.length : '');
    const table = el('table'), thead = el('thead'), hr = el('tr');
    ['选', '源文件', '目标文件', '提示'].forEach(h => hr.appendChild(el('th', { text: h })));
    thead.appendChild(hr); table.appendChild(thead);
    const tbody = el('tbody');
    for (const it of plan.items) {
      const cb = el('input', { type: 'checkbox', checked: true, class: 'plan-check', 'data-id': it.media_id });
      const note = it.conflict !== 'none' ? (it.conflict === 'exists' ? '⚠ 已存在，将覆盖' : '⚠ 已存在，将避让') : '';
      tbody.appendChild(el('tr', {}, [el('td', {}, cb), el('td', { text: it.src }), el('td', { text: it.dst }), el('td', { text: note, class: note ? 'warn-text' : 'muted' })]));
    }
    table.appendChild(tbody); box.appendChild(table);
    for (const s of plan.skipped) {
      box.appendChild(el('div', { class: 'muted', style: 'padding:.2rem .4rem;font-size:.8rem', text: '跳过：' + s.path + '（' + s.reason + '）' }));
    }
  }
  $('o-all-plan').onchange = () => document.querySelectorAll('.plan-check').forEach(c => c.checked = $('o-all-plan').checked);

  async function pollBatch(id) {
    const t = setInterval(async () => {
      try {
        const d = await api('/api/organize/batches/' + id);
        const b = d.batch;
        if (b.status === 'running') $('o-summary').textContent = '执行中 ' + b.ok_count + ' 成功 / ' + b.fail_count + ' 失败…';
        else { clearInterval(t); toast('整理完成：' + b.ok_count + ' 成功，' + b.fail_count + ' 失败'); plan = null; renderPlan(); loadHistory(); if (b.status === 'done') preview().catch(() => {}); }
      } catch { clearInterval(t); }
    }, 700);
  }

  async function loadHistory() {
    const box = clear($('o-history'));
    const d = await api('/api/organize/batches');
    if (!d.items || !d.items.length) { box.appendChild(el('p', { class: 'muted', text: '还没有整理记录' })); return; }
    const table = el('table'), thead = el('thead'), hr = el('tr');
    ['批次', '时间', '目标', '方式', '结果', '状态', '操作'].forEach(h => hr.appendChild(el('th', { text: h })));
    thead.appendChild(hr); table.appendChild(thead); const tb = el('tbody');
    for (const b of d.items) {
      const detailBtn = el('button', { class: 'ghost small', text: '明细' });
      const undoBtn = el('button', { class: 'ghost small', text: '撤销', disabled: b.status === 'running' });
      const tr = el('tr', {}, [el('td', { text: '#' + b.id }), el('td', { text: new Date(b.created_at * 1000).toLocaleString() }), el('td', { text: b.target_id }), el('td', { text: b.mode === 'copy' ? '复制' : '移动' }), el('td', { text: b.ok_count + ' 成功 / ' + b.fail_count + ' 失败' }), el('td', { text: b.status }), el('td', {}, [detailBtn, document.createTextNode(' '), undoBtn])]);
      detailBtn.onclick = async () => {
        const next = tr.nextSibling && tr.nextSibling.classList && tr.nextSibling.classList.contains('detail-row');
        if (next) { tr.nextSibling.remove(); return; }
        const full = await api('/api/organize/batches/' + b.id);
        const pre = el('pre', { text: (full.items || []).map(x => (x.error ? '✗ ' + x.error : '✓ ') + x.src_path + ' → ' + x.dst_path + (x.undone_at ? '（已撤销）' : '')).join('\n') });
        tb.insertBefore(el('tr', { class: 'detail-row' }, [el('td', { colspan: 7 }, pre)]), tr.nextSibling);
      };
      undoBtn.onclick = async () => {
        const ok = await RM.confirmModal('撤销整理批次 #' + b.id, '将把成功移动的文件移回原位、复制的文件从目标位置移除；原文件已被外部改动时会跳过并报告。', '撤销');
        if (!ok) return;
        try { const res = await api('/api/organize/batches/' + b.id + '/undo', { method: 'POST' }); toast('已撤销 ' + res.restored + ' 项' + ((res.failed || []).length ? '，失败 ' + res.failed.length + ' 项' : '')); loadHistory(); } catch (e) { toast(e.message, true); }
      };
      tb.appendChild(tr);
    }
    box.appendChild(table);
  }

  $('o-preview').onclick = () => preview().catch(e => toast(e.message, true));
  $('o-run').onclick = () => runFixed().catch(e => toast(e.message, true));
  async function runFixed() {
    const p = params();
    const checked = [...document.querySelectorAll('.plan-check')].filter(c => c.checked).map(c => Number(c.dataset.id));
    if (plan && checked.length) { p.ids = checked; }
    p.confirm = false;
    let data;
    try { data = await api('/api/organize/run', { method: 'POST', body: p }); }
    catch (e) {
      if (!e.data || !e.data.need_confirm) throw e;
      const verb = p.mode === 'move' ? '移动' : '复制';
      const ok = await RM.confirmModal('确认开始整理', verb + ' ' + (e.data.count || 0) + ' 个文件（' + fmtSize(e.data.total_size || 0) + '）到选定目标。', '开始整理');
      if (!ok) return;
      p.confirm = true; data = await api('/api/organize/run', { method: 'POST', body: p });
    }
    toast('整理任务已开始 #' + data.batch_id); pollBatch(data.batch_id);
  }
  $('o-refresh-history').onclick = () => loadHistory().catch(e => toast(e.message, true));
  applyTargetPreset(); loadHistory().catch(e => toast(e.message, true));
})();
