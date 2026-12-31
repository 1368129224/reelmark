/* Inline dropdown shown under focused settings path inputs for quick subdirectory choice. */
(() => {
  'use strict';

  function parentAbsPath(p) {
    const clean = String(p || '').replace(/\/+$/, '');
    if (!clean || clean === '/') return '';
    const idx = clean.lastIndexOf('/');
    if (idx <= 0) return '/';
    return clean.slice(0, idx);
  }

  function attach(input, opts) {
    const RM = window.RM;
    const { api, el, clear } = RM;
    const container = opts.host || el('div', { class: 'path-dropdown-host' });
    if (!opts.host) {
      input.parentNode.insertBefore(container, input);
      container.append(input);
    }

    const panel = el('div', { class: 'path-dropdown', hidden: true });
    // Prevent clicking buttons inside the dropdown from blurring the input before click fires.
    panel.addEventListener('mousedown', (e) => {
      if (e.target.tagName !== 'INPUT') e.preventDefault();
    });

    const hostHint = el('div', { class: 'muted host-path-hint path-dropdown-hostpath' });
    const crumbs = el('div', { class: 'breadcrumb path-dropdown-crumbs' });
    const errBox = el('div', { class: 'fail-text path-dropdown-error' });
    const list = el('div', { class: 'path-dropdown-list' });
    const newInput = el('input', { type: 'text', placeholder: '新文件夹名称', class: 'grow', 'aria-label': '新文件夹名称' });
    const createBtn = el('button', { type: 'button', class: 'small', text: '新建并选中' });
    const upBtn = el('button', { type: 'button', class: 'ghost small', text: '↑ 上一级' });
    const pickBtn = el('button', { type: 'button', class: 'small', text: '选择当前目录' });
    const closeBtn = el('button', { type: 'button', class: 'ghost small', text: '收起', onclick: () => hide() });

    panel.append(
      crumbs,
      hostHint,
      errBox,
      el('div', { class: 'toolbar pathpicker-create' }, [newInput, createBtn]),
      el('div', { class: 'toolbar path-dropdown-actions' }, [upBtn, pickBtn, closeBtn]),
      list,
    );
    container.append(panel);

    let browseRoot = '';
    let sub = '';
    let timer = null;

    input.addEventListener('input', () => { browseRoot = ''; sub = ''; schedule(); });
    input.addEventListener('focus', () => { browseRoot = ''; sub = ''; schedule(); });
    document.addEventListener('pointerdown', (e) => {
      if (!container.contains(e.target) && !panel.hidden) hide();
    });
    input.addEventListener('keydown', (e) => { if (e.key === 'Escape') hide(); });
    input.addEventListener('blur', () => {
      setTimeout(() => { if (!container.contains(document.activeElement)) hide(); }, 150);
    });

    function hide() {
      panel.hidden = true;
      if (opts && typeof opts.hide === 'function') opts.hide();
    }
    function schedule() {
      clearTimeout(timer);
      timer = setTimeout(load, 160);
    }
    function activeRoot() {
      return (browseRoot || input.value).trim();
    }

    async function load() {
      const root = activeRoot();
      if (!root) { hide(); return; }
      errBox.textContent = '';
      try {
        const data = await api('/api/dirs/browse', { method: 'POST', body: { root, sub } });
        hostHint.textContent = data.host_path ? `宿主机：${data.host_path}` : '';
        hostHint.hidden = !data.host_path;
        render(data);
        panel.hidden = false;
      } catch (e) {
        clear(list);
        clear(crumbs);
        hostHint.hidden = true;
        errBox.textContent = e.message;
        createBtn.onclick = async () => {
          const name = newInput.value.trim();
          if (!name) { errBox.textContent = '请输入新文件夹名称'; return; }
          try {
            const r = await api('/api/dirs/mkdir', { method: 'POST', body: { root, sub: '', name } });
            choose(r.abs_path);
          } catch (err) { errBox.textContent = err.message; }
        };
        list.append(el('div', { class: 'muted', text: '目录不存在，可在上方输入名称点「新建并选中」创建。' }));
        panel.hidden = false;
      }
    }

    function render(data) {
      clear(crumbs);
      const segs = String(data.abs_path || '').split('/').filter(Boolean);
      crumbs.append(el('button', { type: 'button', text: '/', onclick: () => { browseRoot = '/'; sub = ''; load(); } }));
      let acc = '';
      for (const seg of segs) {
        acc = `${acc}/${seg}`;
        const targetAbs = acc;
        crumbs.append(el('span', { text: ' / ' }));
        crumbs.append(el('button', { type: 'button', text: seg, onclick: () => { browseRoot = targetAbs; sub = ''; load(); } }));
      }

      const parent = parentAbsPath(data.abs_path);
      upBtn.disabled = !parent;
      upBtn.onclick = () => { if (parent) { browseRoot = parent; sub = ''; load(); } };
      pickBtn.onclick = () => choose(data.abs_path);
      createBtn.onclick = async () => {
        const name = newInput.value.trim();
        if (!name) { errBox.textContent = '请输入新文件夹名称'; newInput.focus(); return; }
        try {
          const r = await api('/api/dirs/mkdir', { method: 'POST', body: { root: data.root, sub, name } });
          newInput.value = '';
          choose(r.abs_path);
        } catch (e) { errBox.textContent = e.message; }
      };
      newInput.onkeydown = (e) => { if (e.key === 'Enter') { e.preventDefault(); createBtn.click(); } };

      clear(list);
      const dirs = data.dirs || [];
      if (!dirs.length) list.append(el('div', { class: 'muted', text: '当前目录下没有子文件夹，可在上方新建或点「选择当前目录」。' }));
      for (const d of dirs) {
        list.append(el('div', { class: 'dir-item' }, [
          el('button', {
            type: 'button',
            class: 'dir-name-btn',
            text: `📁 ${d.name}`,
            title: d.host_path ? `宿主机：${d.host_path}` : d.abs_path,
            onclick: () => choose(d.abs_path),
          }),
          el('div', { style: 'display:flex;gap:.35rem' }, [
            el('button', { type: 'button', class: 'ghost small', text: '进入', onclick: () => { browseRoot = d.abs_path; sub = ''; load(); } }),
            el('button', { type: 'button', class: 'small', text: '选择', onclick: () => choose(d.abs_path) }),
          ]),
        ]));
      }
    }

    function choose(absPath) {
      input.value = absPath;
      browseRoot = '';
      sub = '';
      input.dispatchEvent(new Event('input', { bubbles: true }));
      hide();
      if (opts && typeof opts.onChoose === 'function') opts.onChoose(absPath);
    }

    return { hide, load };
  }

  window.RMPathDropdown = { attach };
})();
