/* Inline dropdown shown under focused settings path inputs for quick subdirectory choice. */
(() => {
  'use strict';
  function attach(input, opts) {
    const RM = window.RM, { api, el, clear } = RM;
    const container = opts.host || el('div', { class: 'path-dropdown-host' });
    if (!opts.host) {
      input.parentNode.insertBefore(container, input);
      container.appendChild(input);
    }

    const panel = el('div', { class: 'path-dropdown', hidden: true });
    const hostHint = el('div', { class: 'muted host-path-hint path-dropdown-hostpath' });
    const crumbs = el('div', { class: 'breadcrumb path-dropdown-crumbs' });
    const errBox = el('div', { class: 'fail-text path-dropdown-error' });
    const list = el('div', { class: 'path-dropdown-list' });
    const newInput = el('input', { type: 'text', placeholder: '新文件夹名称', class: 'grow', 'aria-label': '新文件夹名称' });
    const createBtn = el('button', { type: 'button', class: 'small', text: '新建并选中' });
    const upBtn = el('button', { type: 'button', class: 'ghost small', text: '上一级' });
    const pickBtn = el('button', { type: 'button', class: 'small', text: '选择当前目录' });
    panel.append(crumbs, hostHint, errBox, el('div', { class: 'toolbar pathpicker-create' }, [newInput, createBtn]),
      el('div', { class: 'toolbar path-dropdown-actions' }, [upBtn, pickBtn]), list);
    container.appendChild(panel);

    let sub = '', timer = null, current = null, dirty = false;
    input.addEventListener('input', () => { dirty = true; schedule(); });
    input.addEventListener('focus', () => { dirty = false; schedule(); });
    document.addEventListener('pointerdown', (e) => {
      if (!container.contains(e.target) && !panel.hidden) hide();
    });
    input.addEventListener('keydown', (e) => { if (e.key === 'Escape') hide(); });
    input.addEventListener('blur', () => {
      setTimeout(() => { if (!container.contains(document.activeElement)) hide(); }, 120);
    });

    function hide() {
      panel.hidden = true;
      if (opts && typeof opts.hide === 'function') opts.hide();
    }
    function schedule() {
      clearTimeout(timer);
      timer = setTimeout(load, 180);
    }
    function rootFromInput() {
      const v = input.value.trim();
      if (!v) return '';
      // If currently browsing a child, keep the root captured when browsing started.
      if (sub && dirty && current && current.abs_path && v.startsWith(current.abs_path)) return current.root;
      return v;
    }
    async function load() {
      const root = rootFromInput();
      if (!root) { hide(); return; }
      errBox.textContent = '';
      try {
        const data = await api('/api/dirs/browse', { method: 'POST', body: { root, sub } });
        current = data;
        hostHint.textContent = data.host_path ? '宿主机：' + data.host_path : '';
        hostHint.hidden = !data.host_path;
        render(data);
        panel.hidden = false;
      } catch (e) {
        current = null;
        clear(list); clear(crumbs);
        errBox.textContent = e.message;
        createBtn.onclick = async () => {
          try {
            const name = newInput.value.trim();
            if (!name) { errBox.textContent = '请输入新文件夹名称'; return; }
            const r = await api('/api/dirs/mkdir', { method: 'POST', body: { root, sub: '', name } });
            choose(r.abs_path);
          } catch (err) { errBox.textContent = err.message; }
        };
        list.appendChild(el('div', { class: 'muted', text: '目录不存在，可点「新建并选中」创建它。' }));
        panel.hidden = false;
      }
    }
    function render(data) {
      clear(crumbs);
      crumbs.appendChild(el('button', { type: 'button', text: '根目录', onclick: () => { sub = ''; load(); } }));
      let acc = '';
      for (const seg of (sub ? sub.split('/') : [])) {
        acc = acc ? acc + '/' + seg : seg;
        const t = acc;
        crumbs.appendChild(el('span', { text: ' / ' }));
        crumbs.appendChild(el('button', { type: 'button', text: seg, onclick: () => { sub = t; load(); } }));
      }
      upBtn.disabled = !data.parent;
      upBtn.onclick = () => { sub = data.parent; load(); };
      pickBtn.onclick = () => choose(data.abs_path);
      createBtn.onclick = async () => {
        const name = newInput.value.trim();
        if (!name) { errBox.textContent = '请输入新文件夹名称'; newInput.focus(); return; }
        try {
          const r = await api('/api/dirs/mkdir', { method: 'POST', body: { root: data.root, sub, name } });
          choose(r.abs_path);
        } catch (e) { errBox.textContent = e.message; }
      };
      newInput.onkeydown = (e) => { if (e.key === 'Enter') { e.preventDefault(); createBtn.click(); } };
      clear(list);
      const dirs = data.dirs || [];
      if (!dirs.length) list.appendChild(el('div', { class: 'muted', text: '当前目录下没有子文件夹，可在上方新建。' }));
      for (const d of dirs) {
        list.appendChild(el('div', { class: 'dir-item' }, [
          el('button', { type: 'button', class: 'dir-name-btn', text: '📁 ' + d.name, title: d.host_path ? '宿主机：' + d.host_path : d.abs_path, onclick: () => choose(d.abs_path) }),
          el('div', { style: 'display:flex;gap:.35rem' }, [
            el('button', { type: 'button', class: 'ghost small', text: '进入', onclick: () => { sub = d.path; load(); } }),
            el('button', { type: 'button', class: 'small', text: '选择', onclick: () => choose(d.abs_path) }),
          ]),
        ]));
      }
    }
    function choose(absPath) {
      input.value = absPath;
      dirty = false;
      sub = '';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      hide();
      if (opts && typeof opts.onChoose === 'function') opts.onChoose(absPath);
    }
    return { hide, load };
  }
  window.RMPathDropdown = { attach };
})();
