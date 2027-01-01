/* Reusable directory picker supporting both target-scoped subdirs and arbitrary container roots. */
(() => {
  'use strict';

  function parentAbsPath(p) {
    const clean = String(p || '').replace(/\/+$/, '');
    if (!clean || clean === '/') return '';
    const idx = clean.lastIndexOf('/');
    if (idx <= 0) return '/';
    return clean.slice(0, idx);
  }

  function open(opts) {
    const RM = window.RM;
    const { api, el, clear } = RM;
    const mode = opts.mode || 'subdir'; // subdir: returns relative path; root: returns absolute path
    const useDirsAPI = Boolean(opts.useDirsAPI || (!opts.targetId && opts.root));
    let currentRoot = String(opts.root || '').trim().replace(/\/+$/, '') || '/';
    let rel = (opts.initialRel || '').replace(/^\/+|\/+$/g, '');
    let closed = false;

    const listBox = el('div', { class: 'dir-list' });
    const crumbBox = el('div', { class: 'breadcrumb' });
    const curPath = el('p', { class: 'muted pathpicker-current' });
    const hostPath = el('p', { class: 'muted host-path-hint' });
    const errBox = el('div', { class: 'fail-text pathpicker-error' });
    const newInput = el('input', { type: 'text', placeholder: '输入新文件夹名称…', class: 'grow', 'aria-label': '新文件夹名称' });
    const upBtn = el('button', { type: 'button', class: 'ghost small', text: '↑ 上一级' });
    const chooseCurBtn = el('button', { type: 'button', class: 'small', text: '选择当前目录' });
    const createBtn = el('button', { type: 'button', class: 'small', text: '新建并选中' });

    const modal = el('div', { class: 'modal pathpicker-modal', role: 'dialog', 'aria-modal': 'true' }, [
      el('div', { class: 'section-title' }, [
        el('h2', { text: opts.title || '选择目录' }),
        el('button', { type: 'button', class: 'ghost small', text: '✕', title: '关闭 (Esc)', onclick: () => close() }),
      ]),
      crumbBox,
      curPath,
      hostPath,
      errBox,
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
    const backdrop = el('div', {
      class: 'modal-backdrop pathpicker-backdrop',
      onclick: (e) => { if (e.target === backdrop) close(); },
    }, modal);
    document.body.append(backdrop);

    function close() {
      if (closed) return;
      closed = true;
      backdrop.remove();
      document.removeEventListener('keydown', onKey);
    }
    function onKey(e) {
      if (e.key === 'Escape') {
        e.stopPropagation();
        close();
      }
    }
    document.addEventListener('keydown', onKey);

    function resultFor(p, absP) {
      close();
      if (typeof opts.onChoose === 'function') opts.onChoose(mode === 'root' ? absP : p);
    }

    function renderCrumbs(data) {
      const c = clear(crumbBox);
      if (useDirsAPI) {
        const segs = String(data.abs_path || currentRoot).split('/').filter(Boolean);
        c.append(el('button', { type: 'button', text: '/', onclick: () => { currentRoot = '/'; rel = ''; load(); } }));
        let acc = '';
        for (const seg of segs) {
          acc = `${acc}/${seg}`;
          const targetAbs = acc;
          c.append(el('span', { text: ' / ' }));
          c.append(el('button', { type: 'button', text: seg, onclick: () => { currentRoot = targetAbs; rel = ''; load(); } }));
        }
      } else {
        c.append(el('button', { type: 'button', text: '目标根目录', onclick: () => { rel = ''; load(); } }));
        let acc = '';
        for (const seg of (rel ? rel.split('/') : [])) {
          acc = acc ? `${acc}/${seg}` : seg;
          const targetRel = acc;
          c.append(el('span', { text: ' / ' }));
          c.append(el('button', { type: 'button', text: seg, onclick: () => { rel = targetRel; load(); } }));
        }
      }
      curPath.textContent = `容器路径：${data.abs_path}`;
      hostPath.textContent = data.host_path ? `宿主机：${data.host_path}` : '';
      hostPath.hidden = !data.host_path;

      if (useDirsAPI) {
        const parent = parentAbsPath(data.abs_path);
        upBtn.disabled = !parent;
        upBtn.onclick = () => { if (parent) { currentRoot = parent; rel = ''; load(); } };
      } else {
        upBtn.disabled = !rel;
        upBtn.onclick = () => { rel = data.parent || ''; load(); };
      }
      chooseCurBtn.disabled = false;
      chooseCurBtn.onclick = () => resultFor(data.path, data.abs_path);
    }

    function renderList(data) {
      const box = clear(listBox);
      const dirs = data.dirs || [];
      if (!dirs.length) {
        box.append(el('p', { class: 'muted', style: 'padding:.6rem', text: '当前目录下没有子文件夹，可直接点「选择当前目录」或在上方新建。' }));
      }
      for (const d of dirs) {
        const enter = () => {
          if (useDirsAPI) { currentRoot = d.abs_path; rel = ''; }
          else rel = d.path;
          load();
        };
        box.append(el('div', { class: 'dir-item' }, [
          el('button', {
            type: 'button',
            class: 'dir-name-btn',
            text: `📁 ${d.name}`,
            title: d.host_path ? `点击进入子目录 · 宿主机：${d.host_path}` : `点击进入 ${d.name}`,
            onclick: enter,
          }),
          el('div', { style: 'display:flex;gap:.35rem' }, [
            el('button', { type: 'button', class: 'ghost small', text: '进入 ›', onclick: enter }),
            el('button', { type: 'button', class: 'small', text: '选择', onclick: () => resultFor(d.path, d.abs_path) }),
          ]),
        ]));
      }
    }

    async function load() {
      errBox.textContent = '';
      try {
        const data = useDirsAPI
          ? await api('/api/dirs/browse', { method: 'POST', body: { root: currentRoot, sub: rel } })
          : await api(`/api/targets/${encodeURIComponent(opts.targetId)}/subdirs?path=${encodeURIComponent(rel)}`);
        renderCrumbs(data);
        renderList(data);
      } catch (e) {
        clear(listBox);
        clear(crumbBox);
        curPath.textContent = useDirsAPI ? `容器路径：${currentRoot}` : '';
        hostPath.hidden = true;
        chooseCurBtn.disabled = true;
        errBox.textContent = e.message;
        const actions = el('div', { class: 'toolbar', style: 'padding:.4rem' });
        if (useDirsAPI) {
          const parent = parentAbsPath(currentRoot);
          upBtn.disabled = !parent;
          upBtn.onclick = () => { if (parent) { currentRoot = parent; rel = ''; load(); } };
          if (parent) {
            actions.append(el('button', { type: 'button', class: 'ghost small', text: `↑ 返回上级 (${parent})`, onclick: () => { currentRoot = parent; rel = ''; load(); } }));
          }
          actions.append(el('button', {
            type: 'button',
            class: 'small',
            text: '立即创建该目录',
            onclick: async () => {
              const p = parentAbsPath(currentRoot);
              const leaf = currentRoot.split('/').filter(Boolean).pop() || '';
              if (!p || !leaf) return;
              try {
                await api('/api/dirs/mkdir', { method: 'POST', body: { root: p, sub: '', name: leaf } });
                await load();
              } catch (err) { errBox.textContent = err.message; }
            },
          }));
        } else {
          upBtn.disabled = !rel;
          actions.append(el('button', {
            type: 'button',
            class: 'small',
            text: '立即创建该目录',
            onclick: async () => {
              try {
                await api(`/api/targets/${encodeURIComponent(opts.targetId)}/mkdir`, { method: 'POST', body: { subdir: rel } });
                await load();
              } catch (err) { errBox.textContent = err.message; }
            },
          }));
        }
        listBox.append(actions);
      }
    }

    createBtn.onclick = async () => {
      const name = newInput.value.trim();
      if (!name) { errBox.textContent = '请输入新文件夹名称'; newInput.focus(); return; }
      if (name.includes('/') || name.includes('\\') || name === '.' || name === '..') {
        errBox.textContent = '名称里不能包含 / 或 \\';
        return;
      }
      errBox.textContent = '';
      try {
        const r = useDirsAPI
          ? await api('/api/dirs/mkdir', { method: 'POST', body: { root: currentRoot, sub: rel, name } })
          : await api(`/api/targets/${encodeURIComponent(opts.targetId)}/mkdir`, { method: 'POST', body: { subdir: rel ? `${rel}/${name}` : name } });
        resultFor(r.path, r.abs_path);
      } catch (e) { errBox.textContent = e.message; }
    };
    newInput.addEventListener('keydown', e => { if (e.key === 'Enter') { e.preventDefault(); createBtn.click(); } });

    load();
    // Avoid popping up mobile virtual keyboard automatically over the folder list on touch devices.
    if (window.matchMedia && window.matchMedia('(pointer: fine)').matches) {
      setTimeout(() => chooseCurBtn.focus(), 30);
    }
  }

  window.RMPathPicker = { open };
})();
