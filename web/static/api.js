(() => {
  'use strict';

  const PAGE_SUFFIXES = ['/login', '/files', '/organize', '/settings', '/m', '/login.html', '/files.html', '/organize.html', '/settings.html', '/mobile.html', '/index.html'];

  function detectAppBase() {
    const bodyBase = document.body && document.body.dataset ? document.body.dataset.base : '';
    if (bodyBase) return bodyBase.replace(/\/+$/, '');
    const p = (location.pathname || '').replace(/\/+$/, '');
    for (const s of PAGE_SUFFIXES) {
      if (p === s) return '';
      if (p.endsWith(s)) return p.slice(0, -s.length);
    }
    return '';
  }

  function detectAPIBase(appBase) {
    const override = (window.REELMARK_API_BASE || localStorage.getItem('rm.apiBase') || '').trim();
    if (override) return override.replace(/\/+$/, '');
    return appBase;
  }

  const appBase = detectAppBase();
  const apiBase = detectAPIBase(appBase);

  function getToken() {
    try { return localStorage.getItem('rm.token') || ''; } catch { return ''; }
  }

  function setToken(tok) {
    try {
      if (tok) localStorage.setItem('rm.token', tok);
      else localStorage.removeItem('rm.token');
    } catch {}
  }

  function isCrossOrigin() {
    if (!/^https?:\/\//i.test(apiBase)) return false;
    try { return new URL(apiBase).origin !== location.origin; } catch { return false; }
  }

  function urlFor(path) {
    return `${apiBase}${path}`;
  }

  function pageURL(path) {
    return `${appBase}${path}`;
  }

  function isMobileUA() {
    const ua = (navigator.userAgent || '').toLowerCase();
    return ua.includes('mobi') || ua.includes('iphone') || ua.includes('android');
  }

  function safeNextURL(raw) {
    const allowed = ['/m', '/files', '/settings', '/organize'];
    const v = String(raw || '').trim();
    if (allowed.includes(v)) return pageURL(v);
    if (v === '/') return pageURL(isMobileUA() ? '/m' : '/files');
    return pageURL(isMobileUA() ? '/m' : '/files');
  }

  async function request(path, opts = {}) {
    const cross = isCrossOrigin();
    const o = Object.assign({ credentials: cross ? 'include' : 'same-origin' }, opts);
    const headers = Object.assign({ Accept: 'application/json' }, opts && opts.headers ? opts.headers : {});
    const tok = getToken();
    if (tok && !headers.Authorization) headers.Authorization = `Bearer ${tok}`;
    if (o.body && typeof o.body !== 'string') {
      headers['Content-Type'] = 'application/json';
      o.body = JSON.stringify(o.body);
    }
    o.headers = headers;

    const r = await fetch(urlFor(path), o);
    const text = await r.text().catch(() => '');
    let data = null;
    let parsed = false;
    try { data = JSON.parse(text); parsed = data !== null && typeof data === 'object'; } catch { parsed = false; }

    // Reelmark's own auth guard returns JSON {error:"unauthorized"}; anything else (HTML login
    // page, gateway redirect, proxy error page) must not be mistaken for a successful payload.
    if (r.status === 401 && parsed && data.error === 'unauthorized') {
      setToken('');
      if (!location.pathname.endsWith('/login') && !location.pathname.endsWith('/login.html')) {
        location.pathname = pageURL('/login');
      }
      throw new Error('请先登录');
    }
    if (!r.ok) {
      const msg = parsed && data.error
        ? data.error
        : (r.status === 401 || r.redirected ? '网关登录已过期，请刷新页面重新登录' : `HTTP ${r.status}`);
      const err = new Error(msg);
      err.data = parsed ? data : {};
      err.status = r.status;
      throw err;
    }
    if (r.redirected || !parsed) {
      throw new Error('接口返回了非 JSON 内容（可能网关会话已过期），请刷新页面重试');
    }
    return data;
  }

  async function login(username, password, ttlDays) {
    const body = { username, password };
    if (ttlDays) body.ttl_days = ttlDays;
    const data = await request('/api/auth/login', { method: 'POST', body });
    if (data && data.token && isCrossOrigin()) setToken(data.token);
    return data;
  }

  async function logout() {
    try { await request('/api/auth/logout', { method: 'POST' }); } finally { setToken(''); }
  }

  function streamURL(id, query = '') {
    const suffix = query ? (query.startsWith('?') ? query : `?${query}`) : '';
    return urlFor(`/api/media/${id}/stream${suffix}`);
  }

  window.RMAPI = {
    appBase,
    apiBase,
    base: apiBase,
    urlFor,
    pageURL,
    streamURL,
    request,
    login,
    logout,
    getToken,
    setToken,
    isMobileUA,
    safeNextURL,
  };
})();
