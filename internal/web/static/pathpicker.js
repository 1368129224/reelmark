/* Reusable target subdirectory picker with create-folder support. */
(() => {
  'use strict';
  function open(opts) {
    const RM = window.RM;
    const api = RM.api, el = RM.el, clear = RM.clear;
    const mode = opts.mode || 'subdir'; // subdir: returns relative path; root: returns absolute path
    let rel = (opts.initialRel || '').replace(/^\/+|\/+$/g, '');
    let closed = false;

    const listBox = el('div', { class: 'dir-list' });
    const crumbBox = el('div', { class: 'breadcrumb' });
    const curPath = el('p', { class: 'muted pathpicker-current' });
    const hostPath = el('p', { class: 'muted host-path-hint' });
    const errBox = el('div', { class: 'fail-text pathpicker-error' });
    const newInput = el('input', { type: 'text', placeholder: '新文件夹名称', class: 'grow', 'aria-label': '新文件夹名称' });
    const upBtn = el('button', { type: 'button', class: 'ghost small', text: '上一级' });
    const chooseCurBtn = el('button', { type: 'button', class: 'small', text: '选择当前目录' });
    const createBtn = el('button', { type: 'button', class: 'small', text: '新建并选中' });

    const modal = el('div', { class: 'modal pathpicker-modal', role: 'dialog', 'aria-modal': 'true' }, [
      el('div', { class: 'section-title' }, [el('h2', { text: opts.title || '选择子目录' }), el('button', { type: 'button', class: 'ghost small', text: '✕', title: '关闭', onclick: () => close() })]),
      crumbBox, curPath, hostPath, errBox,
      el('div', { class: 'toolbar pathpicker-create' }, [newInput, createBtn]),
      el('div', { class: 'toolbar', style: 'justify-content:space-between' }, [
        upBtn,
        el('div', { style: 'display:flex;gap:.45rem' }, [
          el('button', { type: 'button', class: 'ghost', text: '取消', onclick: () => close() }),
          chooseCurBtn,
        ]),
      ]),
      listBox,
    ]);
    const backdrop = el('div', { class: 'modal-backdrop pathpicker-backdrop', onclick: (e) => { if (e.target === backdrop) close(); } }, modal);
    document.body.appendChild(backdrop);

    function close() {
      if (closed) return;
      closed = true;
      backdrop.remove();
      document.removeEventListener('keydown', onKey);
    }
    function onKey(e) { if (e.key === 'Escape') close(); }
    document.addEventListener('keydown', onKey);

    function resultFor(p, absP) {
      close();
      if (typeof opts.onChoose === 'function') opts.onChoose(mode === 'root' ? absP : p);
    }

    function renderCrumbs(data) {
      const c = clear(crumbBox);
      c.appendChild(el('button', { type: 'button', text: '目标根目录', onclick: () => { rel = ''; load(); } }));
      let acc = '';
      for (const seg of (rel ? rel.split('/') : [])) {
        acc = acc ? acc + '/' + seg : seg;
        const targetRel = acc;
        c.appendChild(el('span', { text: ' / ' }));
        c.appendChild(el('button', { type: 'button', text: seg, onclick: () => { rel = targetRel; load(); } }));
      }
      curPath.textContent = data.abs_path;
      hostPath.textContent = data.host_path ? '宿主机：' + data.host_path : '';
      hostPath.hidden = !data.host_path;
      upBtn.disabled = !rel;
      upBtn.onclick = () => { rel = data.parent || ''; load(); };
      chooseCurBtn.onclick = () => resultFor(data.path, data.abs_path);
    }

    function renderList(data) {
      const box = clear(listBox);
      if (!(data.dirs || []).length) box.appendChild(el('p', { class: 'muted', text: '当前目录下没有子文件夹，可在上方新建。' }));
      for (const d of data.dirs) {
        box.appendChild(el('div', { class: 'dir-item' }, [
          el('button', { type: 'button', class: 'dir-name-btn', text: '📁 ' + d.name, title: d.host_path ? '宿主机：' + d.host_path : '进入 ' + d.name, onclick: () => { rel = d.path; load(); } }),
          el('div', { style: 'display:flex;gap:.35rem' }, [
            el('button', { type: 'button', class: 'ghost small', text: '进入', onclick: () => { rel = d.path; load(); } }),
            el('button', { type: 'button', class: 'small', text: '选择', onclick: () => resultFor(d.path, d.abs_path) }),
          ]),
        ]));
      }
    }

    async function load() {
      errBox.textContent = '';
      try {
        const data = await api('/api/targets/' + encodeURIComponent(opts.targetId) + '/subdirs?path=' + encodeURIComponent(rel));
        renderCrumbs(data); renderList(data);
      } catch (e) {
        clear(listBox); clear(crumbBox); curPath.textContent = ''; hostPath.hidden = true;
        errBox.textContent = e.message;
        // Offer one-click creation of the missing target root/subdir.
        const createRoot = el('button', { type: 'button', class: 'small', text: '创建该目录', onclick: async () => {
          try { await api('/api/targets/' + encodeURIComponent(opts.targetId) + '/mkdir', { method: 'POST', body: { subdir: rel } }); await load(); }
          catch (err) { errBox.textContent = err.message; }
        } });
        listBox.appendChild(createRoot);
      }
    }

    createBtn.onclick = async () => {
      const name = newInput.value.trim();
      if (!name) { errBox.textContent = '请输入新文件夹名称'; newInput.focus(); return; }
      if (name.includes('/') || name.includes('\\') || name === '.' || name === '..') { errBox.textContent = '名称里不能包含 / 或 \\'; return; }
      const fullRel = rel ? rel + '/' + name : name;
      errBox.textContent = '';
      try {
        const r = await api('/api/targets/' + encodeURIComponent(opts.targetId) + '/mkdir', { method: 'POST', body: { subdir: fullRel } });
        resultFor(r.path, r.abs_path);
      } catch (e) { errBox.textContent = e.message; }
    };
    newInput.addEventListener('keydown', e => { if (e.key === 'Enter') { e.preventDefault(); createBtn.click(); } });

    load();
    setTimeout(() => newInput.focus(), 30);
  }

  window.RMPathPicker = { open };
})();
