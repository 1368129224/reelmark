(() => {
  'use strict';

  const PAGE_SUFFIXES = ['/login', '/files', '/organize', '/settings', '/m', '/login.html', '/files.html', '/organize.html', '/settings.html', '/mobile.html', '/index.html'];
  const MAX_TIMEOUT_RETRIES = 3;
  const DEFAULT_TIMEOUT_MS = 20000;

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

  function sleep(ms) {
    return new Promise(resolve => setTimeout(resolve, ms));
  }

  async function fetchWithTimeout(url, opts, timeoutMs) {
    if (typeof AbortController === 'undefined' || opts.signal) {
      return fetch(url, opts);
    }
    const ctrl = new AbortController();
    const timer = setTimeout(() => ctrl.abort(), timeoutMs);
    try {
      return await fetch(url, Object.assign({}, opts, { signal: ctrl.signal }));
    } finally {
      clearTimeout(timer);
    }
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

    const method = String(o.method || 'GET').toUpperCase();
    const canRetry = opts.retry !== false && (method === 'GET' || method === 'HEAD' || opts.retry === true);
    const maxRetries = canRetry ? (Number.isInteger(opts.maxRetries) ? opts.maxRetries : MAX_TIMEOUT_RETRIES) : 0;
    const timeoutMs = Number(opts.timeoutMs) > 0 ? Number(opts.timeoutMs) : DEFAULT_TIMEOUT_MS;

    let r;
    let lastErr = null;
    for (let attempt = 0; attempt <= maxRetries; attempt++) {
      try {
        r = await fetchWithTimeout(urlFor(path), o, timeoutMs);
        if ((r.status === 408 || r.status === 502 || r.status === 503 || r.status === 504) && attempt < maxRetries) {
          await sleep(Math.min(2000, 200 * (attempt + 1)));
          continue;
        }
        lastErr = null;
        break;
      } catch (err) {
        lastErr = err;
        if (attempt >= maxRetries) break;
        await sleep(Math.min(2000, 200 * (attempt + 1)));
      }
    }
    if (lastErr) {
      throw new Error(lastErr.name === 'AbortError' ? '请求超时，请检查网络连接' : (lastErr.message || '网络请求失败'));
    }

    const text = await r.text().catch(() => '');
    let data = null;
    let parsed = false;
    try { data = JSON.parse(text); parsed = data !== null && typeof data === 'object'; } catch { parsed = false; }

    if (r.status === 401 && parsed && data.error === 'unauthorized') {
      setToken('');
      if (!location.pathname.endsWith('/login') && !location.pathname.endsWith('/login.html')) {
        location.pathname = pageURL('/login');
      }
      throw new Error('请先登录');
    }
    if (!r.ok) {
      const msg = parsed && (data.error || (Array.isArray(data.errors) && data.errors.join('；')))
        ? (data.error || data.errors.join('；'))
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

  function withTokenParam(url) {
    const tok = getToken();
    if (!tok) return url;
    return `${url}${url.includes('?') ? '&' : '?'}token=${encodeURIComponent(tok)}`;
  }

  function streamURL(id, query = '') {
    const suffix = query ? (query.startsWith('?') ? query : `?${query}`) : '';
    return withTokenParam(urlFor(`/api/media/${id}/stream${suffix}`));
  }

  function thumbURL(id, mtime) {
    const v = mtime ? `?v=${encodeURIComponent(String(mtime))}` : '';
    return withTokenParam(urlFor(`/api/media/${id}/thumb${v}`));
  }

  function openEvents(handlers = {}) {
    if (typeof EventSource === 'undefined') return null;
    const src = new EventSource(withTokenParam(urlFor('/api/events')), { withCredentials: true });
    for (const [evName, fn] of Object.entries(handlers)) {
      if (typeof fn !== 'function') continue;
      src.addEventListener(evName, (ev) => {
        try { fn(JSON.parse(ev.data)); } catch { fn(ev.data); }
      });
    }
    return src;
  }

  window.RMAPI = {
    appBase,
    apiBase,
    base: apiBase,
    maxTimeoutRetries: MAX_TIMEOUT_RETRIES,
    urlFor,
    pageURL,
    streamURL,
    thumbURL,
    openEvents,
    request,
    login,
    logout,
    getToken,
    setToken,
    isMobileUA,
    safeNextURL,
  };
})();
