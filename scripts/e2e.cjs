#!/usr/bin/env node
// Optional browser E2E for reelmark. Run with:
//   PLAYWRIGHT_PATH=/path/to/playwright REELMARK_BIN=/path/to/reelmark node scripts/e2e.cjs
// Requires google-chrome and ffmpeg in PATH (or override CHROME_BIN).
'use strict';
const fs = require('fs');
const os = require('os');
const path = require('path');
const http = require('http');
const net = require('net');
const { spawn, execFileSync } = require('child_process');

const pwPath = process.env.PLAYWRIGHT_PATH || 'playwright';
const { chromium } = require(pwPath);
const bin = process.env.REELMARK_BIN || path.resolve('bin/reelmark');

function freePort() {
  return new Promise(resolve => {
    const s = net.createServer();
    s.listen(0, '127.0.0.1', () => { const p = s.address().port; s.close(() => resolve(p)); });
  });
}
function sleep(ms) { return new Promise(r => setTimeout(r, ms)); }
function assert(cond, msg) { if (!cond) throw new Error('ASSERT: ' + msg); }

(async () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'reelmark-e2e-'));
  const src = path.join(root, 'src');
  const target = path.join(root, 'target');
  const data = path.join(root, 'data');
  const cfgDir = path.join(root, 'config');
  for (const d of [src, target, data, cfgDir]) fs.mkdirSync(d, { recursive: true });
  fs.mkdirSync(path.join(src, '精选目录'), { recursive: true });
  // Two tiny VP9 webm files play natively in Chromium without H264 licensing.
  for (const [rel, color] of [['-1_2_10_原片A.webm', 'red'], ['精选目录/原片B.webm', 'blue'], ['原片C.webm', 'green']]) {
    execFileSync('ffmpeg', ['-hide_banner', '-loglevel', 'error', '-y', '-f', 'lavfi', '-i', `color=c=${color}:s=320x180:d=2`, '-c:v', 'libvpx-vp9', '-b:v', '200k', path.join(src, rel)]);
  }
  const port = await freePort();
  const cfgPath = path.join(cfgDir, 'config.toml');
  fs.writeFileSync(cfgPath, `# reelmark E2E\n[server]\nlisten = "127.0.0.1:${port}"\n\n[auth]\nusername = "admin"\npassword_hash = ""\n\n[[sources]]\nid = "main"\nname = "测试源"\npath = ${JSON.stringify(src)}\nenabled = true\nexclude = [".*"]\n\n[[targets]]\nid = "lib"\nname = "整理库"\npath = ${JSON.stringify(target)}\nmode = "move"\non_conflict = "rename"\ntemplate = "{{ .Stars }}星-{{ .Tag }}-{{ .Name }}"\nsubdir_template = ""\n\n[organize]\ndefault_target = "lib"\nrequire_watched = true\nmin_stars = 1\nkeep_organized_in_list = true\nconfirm_organize = true\n\n[playback]\nwatched_threshold = 0.9\nsave_progress = true\nreset_progress_on_unwatch = true\n\n[scan]\non_start = false\ninterval = "0"\n\n[ui]\nconfirm_delete = true\ntheme = "light"\n\n[transcode]\nenabled = ${process.env.E2E_TRANSCODE === '1'}\n`);
  execFileSync(bin, ['-config', cfgPath, '-data', data, '-set-password', 'password123'], { stdio: 'pipe' });
  const srv = spawn(bin, ['-config', cfgPath, '-data', data], { stdio: ['ignore', 'pipe', 'pipe'] });
  let stderr = '';
  srv.stderr.on('data', d => { stderr += d.toString(); });
  const base = `http://127.0.0.1:${port}`;
  try {
    for (let i = 0; i < 100; i++) {
      const ok = await new Promise(r => http.get(base + '/healthz', res => { res.resume(); r(res.statusCode === 200); }).on('error', () => r(false)));
      if (ok) break;
      await sleep(100);
    }
    const browser = await chromium.launch({ executablePath: process.env.CHROME_BIN || '/usr/bin/google-chrome', headless: true, args: ['--no-sandbox', '--disable-dev-shm-usage'] });
    try {
      const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
      const page = await ctx.newPage();
      const pageErrors = [];
      page.on('pageerror', e => pageErrors.push(e.message));
      await page.goto(base + '/files');
      await page.waitForSelector('#login-btn');
      await page.fill('#password', 'password123');
      await page.click('#login-btn');
      await page.waitForURL('**/files');
      await page.click('#scan-btn');
      await page.waitForSelector('.file-row[data-id]', { timeout: 15000 });
      await page.waitForTimeout(300);
      await page.waitForFunction(() => document.getElementById('org-target').options.length > 0);

      // Path picker: create & select a subdirectory in modal.
      await page.click('#org-subdir-browse');
      await page.waitForSelector('.pathpicker-modal');
      await page.fill('.pathpicker-create input', '记忆子目录');
      await page.locator('.pathpicker-modal button', { hasText: '新建并选中' }).last().click();
      await page.waitForFunction(() => document.getElementById('org-subdir').value === '记忆子目录');
      assert(fs.existsSync(path.join(target, '记忆子目录')), 'picker-created folder missing on disk');

      // Target + subdir remembered in browser; tag/name/stars persisted per file on server.
      await page.selectOption('#org-target', 'lib');
      await page.click('.file-row[data-id]:has-text("原片A")');
      await page.waitForSelector('#video-player:not([hidden])');
      // Single click switches to the video and playback starts automatically.
      await page.waitForFunction(() => !document.getElementById('video-player').paused, null, { timeout: 8000 });
      await page.waitForFunction(() => document.getElementById('big-play').hidden, null, { timeout: 5000 });
      await page.waitForFunction(() => { const r = document.querySelector('.file-row.active'); return !!r && r.classList.contains('playing') && !!r.querySelector('.play-ind'); }, null, { timeout: 5000 });
      // Clicking the current row pauses, clicking again resumes.
      await page.waitForTimeout(700);
      await page.click('.file-row[data-id]:has-text("原片A")');
      await page.waitForFunction(() => document.getElementById('video-player').paused, null, { timeout: 5000 });
      await page.waitForTimeout(700);
      await page.click('.file-row[data-id]:has-text("原片A")');
      await page.waitForFunction(() => !document.getElementById('video-player').paused, null, { timeout: 5000 });
      // The row play button plays another file directly.
      await page.waitForTimeout(700);
      await page.locator('.file-row.file-item').nth(1).locator('.play-ind').click();
      await page.waitForFunction(() => !document.getElementById('video-player').paused && RM.state.current.name !== '原片A.mp4', null, { timeout: 8000 });
      await page.evaluate(() => document.getElementById('video-player').pause());
      await page.click('.file-row[data-id]:has-text("原片A")');
      await page.waitForFunction(() => RM.state.current.name.includes('原片A'), null, { timeout: 5000 });
      await page.fill('#org-tag', '服务端分类');
      await page.fill('#org-name', '服务端名称');
      assert(await page.evaluate(() => document.querySelectorAll('#player-stars').length === 0 && document.querySelectorAll('.organize-strip .stars').length === 1 && document.querySelectorAll('.player-tools .stars').length === 0), 'duplicate star widgets in workspace');
      await page.locator('#org-stars .star-btn').nth(3).click();
      // Enter in tag input saves immediately without manual button click.
      await page.fill('#org-tag', '回车分类');
      await page.locator('#org-tag').press('Enter');
      await page.waitForFunction(async () => { const b = await (await fetch('/api/browse?source=main')).json(); const it = b.items.find(i => i.name.includes('原片A')); return it.org_tag === '回车分类' && it.watched === true; }, null, { timeout: 4000 });
      // Save button persists both tag and name and auto-marks watched (without needing watched-toggle).
      await page.fill('#org-tag', '服务端分类');
      await page.fill('#org-name', '服务端名称');
      await page.click('#org-meta-save');
      await page.waitForFunction(() => document.getElementById('org-meta-save').textContent.includes('已保存'));
      await page.waitForFunction(() => document.getElementById('watched-toggle').textContent.includes('已看'));
      // Multi-select anti-misclick: hidden by default, opt-in mode shows checkboxes & bar, exit restores clean list.
      const defaultClean = await page.evaluate(() => {
        const cbs = [...document.querySelectorAll('.file-row input[type=checkbox]')];
        return document.getElementById('batch-bar').hidden && cbs.length > 0 && cbs.every(c => getComputedStyle(c).opacity === '0');
      });
      assert(defaultClean, 'checkboxes and batch bar must be hidden by default');
      await page.click('#select-mode-btn');
      await page.waitForSelector('#batch-bar:not([hidden])');
      assert(await page.evaluate(() => document.querySelectorAll('.file-row input[type=checkbox]').length > 0 && document.getElementById('batch-delete').disabled), 'select mode should show checkboxes and disable actions when 0 selected');
      await page.locator('.file-row input[type=checkbox]').first().check();
      await page.waitForFunction(() => !document.getElementById('batch-delete').disabled && document.getElementById('batch-count').textContent.includes('1'));
      // In select mode clicking a row toggles selection instead of switching/playing.
      const curBefore = await page.evaluate(() => RM.state.current && RM.state.current.name);
      await page.locator('.file-row.file-item').nth(1).locator('.file-title').click();
      await page.waitForFunction(() => document.getElementById('batch-count').textContent.includes('2'));
      assert(await page.evaluate((n) => RM.state.current && RM.state.current.name === n, curBefore), 'row click in select mode must not change current file');
      // Keyboard cursor: ↑↓ move a focus ring without switching the playing file, Space toggles.
      await page.click('#batch-clear');
      await page.locator('.file-row.file-item').first().locator('.file-title').click();
      await page.keyboard.press('ArrowDown');
      await page.waitForFunction(() => {
        const rows = [...document.querySelectorAll('#file-list .file-row.file-item')];
        return rows.length > 1 && rows[1].classList.contains('kbd-focus');
      }, null, { timeout: 5000 });
      await page.click('#batch-clear'); // keep the cursor, drop the selection
      await page.keyboard.press(' ');
      await page.waitForFunction(() => document.getElementById('batch-count').textContent.includes('1'));
      assert(await page.evaluate((n) => RM.state.current && RM.state.current.name === n, curBefore), 'arrow keys in select mode must not switch the playing file');
      // Invert selects every row on the current page.
      await page.click('#batch-clear');
      await page.click('#batch-invert');
      const pageCount = await page.evaluate(() => RM.state.items.length);
      await page.waitForFunction((n) => document.getElementById('batch-count').textContent.includes(String(n)), pageCount);
      // Shift+click selects a contiguous range.
      await page.click('#batch-clear');
      await page.locator('.file-row input[type=checkbox]').nth(0).check();
      await page.locator('.file-row.file-item').nth(1).locator('.file-title').click({ modifiers: ['Shift'] });
      await page.waitForFunction(() => document.getElementById('batch-count').textContent.includes('2'));
      await page.click('#batch-clear');
      // Batch tag and batch name (with {n} sequence) on first two rows without leaving select mode.
      await page.locator('.file-row input[type=checkbox]').nth(0).check();
      await page.locator('.file-row input[type=checkbox]').nth(1).check();
      await page.fill('#batch-tag-input', '批量专区');
      await page.locator('#batch-tag-input').press('Enter');
      await page.waitForFunction(() => document.querySelectorAll('.file-row .tag.cat-tag').length >= 2);
      await page.fill('#batch-name-input', '系列{n}号');
      await page.locator('#batch-name-input').press('Enter');
      await page.waitForFunction(async () => {
        const b = await (await fetch('/api/browse?source=main')).json();
        const a = b.items.filter(i => i.org_tag === '批量专区');
        return a.length === 2 && a.some(i => i.title === '系列1号') && a.some(i => i.title === '系列2号') && a.every(i => i.org_tag === '批量专区');
      }, null, { timeout: 5000 });
      assert(await page.evaluate(() => [...document.querySelectorAll('.file-row .tag.saved-name-tag')].some(x => x.textContent === '名称：系列1号')), 'list row must show saved custom title chip');
      await page.keyboard.press('Escape'); // blurs batch name input
      await page.keyboard.press('Escape'); // exits multi-select mode
      await page.waitForFunction(() => {
        const cbs = [...document.querySelectorAll('.file-row input[type=checkbox]')];
        return document.getElementById('batch-bar').hidden && cbs.every(c => getComputedStyle(c).opacity === '0');
      });
      // Restore a clean tag for 原片A's later organize assertion below (keep 批量专区 or overwrite via input).
      await page.click('.file-row[data-id]:has-text("原片A")');
      await page.fill('#org-tag', '服务端分类');
      await page.fill('#org-name', '服务端名称');
      await page.click('#org-meta-save');
      await page.waitForFunction(() => document.getElementById('org-meta-save').textContent.includes('已保存'));
      let srv;
      for (let i = 0; i < 40; i++) {
        srv = await page.evaluate(async () => {
          const b = await (await fetch('/api/browse?source=main')).json();
          const it = b.items.find(i => i.name.includes('原片A'));
          return [it.watched, it.org_tag, it.title, it.rating];
        });
        if (JSON.stringify(srv) === JSON.stringify([true, '服务端分类', '服务端名称', 4])) break;
        await sleep(200);
      }
      assert(JSON.stringify(srv) === JSON.stringify([true, '服务端分类', '服务端名称', 4]), 'org meta not persisted on server: ' + JSON.stringify(srv));
      await page.reload();
      await page.waitForSelector('.file-row[data-id]');
      await page.waitForFunction(() => document.getElementById('org-target').options.length > 0);
      let mem = await page.evaluate(() => [document.getElementById('org-target').value, document.getElementById('org-subdir').value]);
      assert(JSON.stringify(mem) === JSON.stringify(['lib', '记忆子目录']), 'target/subdir memory mismatch after reload: ' + JSON.stringify(mem));
      await page.click('.file-row[data-id]:has-text("原片A")');
      await page.waitForSelector('#video-player:not([hidden])');
      await page.waitForTimeout(250);
      let shown = await page.evaluate(() => [document.getElementById('org-tag').value, document.getElementById('org-name').value, document.getElementById('name-preview').textContent]);
      assert(shown[0] === '服务端分类' && shown[1] === '服务端名称' && shown[2].includes('4星-服务端分类-服务端名称'), 'org meta not restored after reload: ' + JSON.stringify(shown));
      await page.fill('#org-subdir', ''); // clear test subdir for root organise assertion below
      // Clear the second item's saved org_tag via API so inheritance test sees an unsaved target.
      await page.evaluate(async () => {
        const b = await (await fetch('/api/browse?source=main')).json();
        for (const it of b.items.filter(i => i.org_tag === '批量专区')) {
          await fetch('/api/media/' + it.id + '/org-meta', { method: 'POST', headers: {'Content-Type':'application/json'}, body: JSON.stringify({ tag: '', name: '' }) });
        }
      });
      await page.reload();
      await page.waitForSelector('.file-row[data-id]');
      await page.waitForFunction(() => document.getElementById('org-target').options.length > 0);
      await page.click('.file-row[data-id]:has-text("原片A")');
      // Same-directory inheritance of tag/name to next video (unsaved inputs inherited + flushed on switch).
      await page.click('.file-row[data-id]:has-text("原片A")');
      await page.waitForSelector('#video-player:not([hidden])');
      await page.fill('#org-tag', '继承分类');
      await page.fill('#org-name', '继承名字');
      await page.click('#next-btn');
      await page.waitForFunction(() => document.getElementById('org-name').value === '继承名字');
      const inheritState = await page.evaluate(() => [document.getElementById('org-tag').value, document.getElementById('org-name').value, document.getElementById('name-preview').textContent, RM.state.current.name]);
      assert(inheritState[0] === '继承分类' && inheritState[1] === '继承名字' && inheritState[2].includes('继承分类-继承名字') && inheritState[3].includes('原片C'), 'next video in same dir should inherit tag and name: ' + JSON.stringify(inheritState));
      await page.waitForFunction(async () => { const b = await (await fetch('/api/browse?source=main')).json(); return b.items.find(i => i.name.includes('原片A')).org_tag === '继承分类'; }, null, { timeout: 4000 });
      // Different directory must NOT inherit tag/name.
      await page.click('.file-row.dir-row:has-text("精选目录")');
      await page.waitForSelector('.file-row[data-id]');
      await page.click('.file-row[data-id]:has-text("原片B")');
      await page.waitForTimeout(300);
      const subDirMeta = await page.evaluate(() => [document.getElementById('org-tag').value, document.getElementById('org-name').value]);
      assert(subDirMeta[0] === '精选目录' && subDirMeta[1] !== '继承名字', 'different directory should not inherit: ' + JSON.stringify(subDirMeta));
      await page.click('#breadcrumb button');

      // Open root file A.
      await page.click('.file-row[data-id]:has-text("原片A")');
      await page.waitForSelector('#video-player:not([hidden])');
      await page.waitForTimeout(400);
      await page.locator('#org-stars .star-btn').nth(4).click();
      let rating = 0;
      for (let i = 0; i < 20; i++) {
        rating = await page.evaluate(async () => { const b = await (await fetch('/api/browse?source=main')).json(); return b.items.find(i => i.name.includes('原片A')).rating; });
        if (rating === 5) break;
        await sleep(150);
      }
      assert(rating === 5, 'PC star rating did not persist: ' + rating);
      // Native aspect-ratio fit and resolution info left of speed control.
      await page.waitForFunction(() => { const t = document.getElementById('res-info').textContent; return t.includes('原始：320×180') && t.includes('当前：320×180'); }, null, { timeout: 5000 });
      const fitInfo = await page.evaluate(() => {
        const vr = document.getElementById('video-player').getBoundingClientRect(), br = document.getElementById('player-box').getBoundingClientRect();
        const rEl = document.getElementById('res-info').getBoundingClientRect(), sp = document.getElementById('speed-select').getBoundingClientRect();
        return { vratio: vr.width / vr.height, fills: Math.abs(vr.width - br.width) < 4 || Math.abs(vr.height - br.height) < 4, leftOfSpeed: rEl.right <= sp.left + 1, labelPos: document.getElementById('res-info').parentElement.className };
      });
      assert(Math.abs(fitInfo.vratio - (320 / 180)) < 0.03 && fitInfo.fills, 'video element must preserve native ratio at max fit: ' + JSON.stringify(fitInfo));
      assert(fitInfo.leftOfSpeed && fitInfo.labelPos === 'player-tools', 'resolution info must sit left of speed control: ' + JSON.stringify(fitInfo));
      assert((await page.textContent('#name-preview')).startsWith('5星-'), 'single star widget must also drive filename preview');

      // Rating a non-current row auto-stamps category/name + watched (then restore the row for later assertions).
      const rowInfo = await page.evaluate(() => {
        const rows = [...document.querySelectorAll('.file-row.file-item')];
        const r = rows.find(x => !x.classList.contains('active')) || rows[rows.length - 1];
        const it = RM.state.items.find(i => String(i.id) === r.dataset.id);
        return { id: it.id, org_tag: it.org_tag || '', title: it.title || '', watched: !!it.watched, rating: it.rating || 0 };
      });
      const starIdx = rowInfo.rating === 4 ? 2 : 3;
      await page.locator(`.file-row.file-item[data-id="${rowInfo.id}"] .star-btn`).nth(starIdx).click();
      await page.waitForFunction(async ({ id, stars }) => {
        const b = await (await fetch('/api/browse?source=main')).json();
        const it = b.items.find(i => String(i.id) === String(id));
        return !!it && it.watched === true && !!it.org_tag && !!it.title && it.rating === stars;
      }, { id: rowInfo.id, stars: starIdx + 1 }, { timeout: 6000 });
      await page.evaluate(async (r) => {
        const h = { 'Content-Type': 'application/json' };
        await fetch('/api/media/' + r.id + '/org-meta', { method: 'POST', headers: h, body: JSON.stringify({ tag: r.org_tag, name: r.title }) });
        await fetch('/api/media/' + r.id + '/watched', { method: 'POST', headers: h, body: JSON.stringify({ watched: r.watched }) });
        await fetch('/api/media/' + r.id + '/rating', { method: 'POST', headers: h, body: JSON.stringify({ stars: r.rating }) });
      }, rowInfo);

      if (process.env.E2E_TRANSCODE === '1') {
        await page.click('#transcode-btn');
        await page.waitForFunction(() => document.getElementById('video-player').src.includes('variant=720p'), null, { timeout: 45000 });
      }

      // Organise A via strip (triggers modal then confirm).
      await page.fill('#org-tag', '精选');
      await page.fill('#org-name', '网页标题A');
      await page.locator('#org-stars .star-btn').nth(3).click();
      await page.click('#organize-btn');
      await page.waitForSelector('.modal');
      await page.locator('.modal button').last().click();
      for (let i = 0; i < 50; i++) {
        if (fs.existsSync(path.join(target, '4星-精选-网页标题A.webm'))) break;
        await sleep(100);
      }
      assert(fs.existsSync(path.join(target, '4星-精选-网页标题A.webm')), 'organised target file not created');
      await page.waitForFunction(() => ![...document.querySelectorAll('.file-row .file-title')].some(n => n.textContent.includes('原片A')), null, { timeout: 6000 });

      // Stash-inspired Poster Grid/Wall View, Zoom 0..3, Theater Mode, Thumbnails & Tag Suggestions!
      await page.click('#view-grid-btn');
      await page.waitForSelector('#file-list.grid-view .media-card');
      await page.click('#zoom-in-btn');
      assert(await page.evaluate(() => document.getElementById('file-list').dataset.zoom === '2'), 'grid zoom-in should increment data-zoom to 2');
      const thumbCheck = await page.evaluate(async () => {
        const id = RM.state.items[0].id;
        const r = await fetch(`/api/media/${id}/thumb`);
        const b = await r.blob();
        return { status: r.status, type: r.headers.get('content-type') || '', size: b.size };
      });
      assert(thumbCheck.status === 200 && thumbCheck.type.includes('image/jpeg') && thumbCheck.size > 100, 'on-demand thumbnail endpoint must return JPEG: ' + JSON.stringify(thumbCheck));
      await page.click('#theater-btn');
      assert(await page.evaluate(() => document.getElementById('workspace').classList.contains('theater-mode')), 'theater button should toggle theater-mode');
      await page.click('#theater-btn');
      await page.click('#view-list-btn');
      await page.waitForSelector('#file-list:not(.grid-view) .file-row[data-id]');

      // Keyboard shortcut help modal (?) & Escape dismiss; Escape clears search input.
      await page.keyboard.press('?');
      await page.waitForSelector('.shortcut-table');
      await page.keyboard.press('Escape');
      await page.waitForFunction(() => !document.querySelector('.shortcut-table'));
      await page.fill('#search-input', '原片A');
      await page.waitForTimeout(300);
      await page.locator('#search-input').press('Escape');
      assert((await page.inputValue('#search-input')) === '', 'Escape in search-input must clear query');
      await page.waitForTimeout(300);

      // Organize center safety guard: unchecking all preview rows must block run instead of organizing everything.
      const tagsRes = await page.evaluate(async () => (await fetch('/api/tags?source=main')).json());
      assert(tagsRes && Array.isArray(tagsRes.items), '/api/tags must return items array');

      // Organise center preview must use server-saved tag/name.
      await page.evaluate(async () => {
        const b = await (await fetch('/api/browse?source=main')).json();
        const c = b.items.find(i => i.name.includes('原片C'));
        await fetch('/api/media/' + c.id + '/org-meta', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ tag: '中心分类', name: '中心名字' }) });
        await fetch('/api/media/' + c.id + '/rating', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ stars: 4 }) });
        await fetch('/api/media/' + c.id + '/watched', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ watched: true }) });
      });
      await page.goto(base + '/organize');
      await page.selectOption('#o-source', 'main');
      await page.fill('#o-template', '{{ .Stars }}星-{{ .Tag }}-{{ .Name }}');
      await page.click('#o-preview');
      await page.waitForSelector('.plan-check');
      const planCells = await page.evaluate(() => [...document.querySelectorAll('#o-plan-box tbody tr')].map(tr => tr.children[2].textContent));
      assert(planCells.some(dst => dst.includes('4星-中心分类-中心名字.webm')), 'organise center preview must use saved tag/name: ' + JSON.stringify(planCells));
      // Uncheck all items -> clicking Run must NOT open confirm modal or move files.
      await page.uncheck('#o-all-plan');
      await page.click('#o-run');
      await page.waitForTimeout(300);
      assert(await page.evaluate(() => !document.querySelector('.modal')), 'unchecking all preview items must refuse to organize');
      await page.goto(base + '/files');
      await page.waitForSelector('.file-row[data-id]');

      // Navigate to subfolder and delete B with confirmation.
      await page.click('.file-row.dir-row:has-text("精选目录")');
      await page.waitForSelector('.file-row[data-id]');
      await page.click('.file-row[data-id]');
      await page.waitForTimeout(200);
      await page.click('#delete-btn');
      await page.waitForSelector('.modal');
      await page.locator('.modal button').last().click();
      await page.waitForTimeout(500);
      assert(!fs.existsSync(path.join(src, '精选目录', '原片B.webm')), 'delete button did not remove file');
      assert(pageErrors.length === 0, 'browser JS errors: ' + pageErrors.join('; '));

      // 「整理已观看」sits right of 整理所选 and organises every watched file of the current directory.
      fs.mkdirSync(path.join(src, '已看目录'), { recursive: true });
      for (const [rel, color] of [['已看目录/已看片1.webm', 'red'], ['已看目录/已看片2.webm', 'blue']]) {
        execFileSync('ffmpeg', ['-hide_banner', '-loglevel', 'error', '-y', '-f', 'lavfi', '-i', `color=c=${color}:s=320x180:d=2`, '-c:v', 'libvpx-vp9', '-b:v', '200k', path.join(src, rel)]);
      }
      await page.evaluate(async () => { await fetch('/api/scan', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ source: 'main' }) }); });
      for (let i = 0; i < 40; i++) {
        if (!(await page.evaluate(async () => (await (await fetch('/api/scan/status')).json()).running))) break;
        await sleep(200);
      }
      await page.goto(base + '/files');
      await page.waitForSelector('.file-row.dir-row:has-text("已看目录")');
      await page.click('.file-row.dir-row:has-text("已看目录")');
      await page.waitForSelector('.file-row[data-id]');
      await page.evaluate(async () => {
        const b = await (await fetch('/api/browse?source=main&path=' + encodeURIComponent('已看目录'))).json();
        for (const it of b.items) await fetch('/api/media/' + it.id + '/watched', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ watched: true }) });
      });
      await page.reload();
      await page.waitForSelector('.file-row.dir-row:has-text("已看目录")');
      await page.click('.file-row.dir-row:has-text("已看目录")');
      await page.waitForSelector('.file-row[data-id]');
      await page.click('#select-mode-btn');
      await page.waitForSelector('#batch-bar:not([hidden])');
      const watchedBtn = await page.evaluate(() => {
        const a = document.getElementById('batch-organize').getBoundingClientRect(), b = document.getElementById('batch-organize-watched').getBoundingClientRect();
        return { rightOf: b.left >= a.right - 1, sameRow: Math.abs(a.top - b.top) < 12, enabled: !document.getElementById('batch-organize-watched').disabled, organizeDisabled: document.getElementById('batch-organize').disabled };
      });
      assert(watchedBtn.rightOf && watchedBtn.sameRow && watchedBtn.enabled && watchedBtn.organizeDisabled, '整理已观看 must sit right of 整理所选 and stay enabled without a selection: ' + JSON.stringify(watchedBtn));
      await page.click('#batch-organize-watched');
      await page.waitForSelector('.modal');
      await page.locator('.modal button').last().click();
      await page.waitForFunction(() => ![...document.querySelectorAll('.file-row .file-title')].some(n => n.textContent.includes('已看片')), null, { timeout: 20000 });
      const walk = (d) => fs.readdirSync(d, { withFileTypes: true }).flatMap(e => (e.isDirectory() ? walk(path.join(d, e.name)) : [path.join(d, e.name)]));
      const movedNames = walk(target).map(f => path.basename(f));
      assert(movedNames.some(n => n.includes('已看片1')) && movedNames.some(n => n.includes('已看片2')), '整理已观看 must move watched files into the target: ' + JSON.stringify(movedNames));
      await page.keyboard.press('Escape');
      assert(pageErrors.length === 0, 'browser JS errors after 整理已观看: ' + pageErrors.join('; '));

      // Settings page renders and saves.
      await page.goto(base + '/settings');
      await page.waitForSelector('#save-settings-btn');
      await page.waitForSelector('#sources-list input');
      // Focus-triggered inline dropdown on source and target path inputs.
      const srcInput = page.locator('#sources-list .cfg-card').first().locator('.path-dropdown-host > input');
      await srcInput.focus();
      await page.waitForSelector('.path-dropdown:not([hidden])');
      await page.waitForFunction(() => document.querySelectorAll('.path-dropdown .dir-item').length > 0);
      assert((await page.locator('.path-dropdown .dir-name-btn').count()) > 0, 'source focus dropdown should list subdirectories');
      const hostHint = await page.locator('.path-display > .host-path-hint:not([hidden])').first().textContent().catch(() => '');
      assert(!hostHint || hostHint.includes('宿主机：'), 'host path hint should be present: ' + hostHint);
      assert(await page.evaluate(() => [...document.querySelectorAll('.path-dropdown-host')].every(h => h.querySelectorAll(':scope > .path-dropdown').length === 1)), 'each path input must have exactly one dropdown panel');
      const staticCC = await page.evaluate(async () => (await fetch('/static/settings.js')).headers.get('cache-control'));
      assert((staticCC || '').includes('no-cache'), 'static assets must be served with no-cache: ' + staticCC);
      const swCode = await page.evaluate(async () => (await fetch('/sw.js')).text());
      assert(swCode.includes('reelmark-static-v5') && !swCode.includes('reelmark-shell-v1'), 'service worker must use new network-first cache');
      const v1Info = await page.evaluate(async () => (await fetch('/api/v1/info')).json());
      assert(v1Info && v1Info.api_version === 'v1' && Array.isArray(v1Info.auth) && v1Info.auth.includes('bearer'), 'v1 info endpoint must advertise bearer auth');
      await srcInput.evaluate(el => el.blur());
      await page.waitForSelector('.path-dropdown[hidden]', { state: 'attached' });
      const tgtInput = page.locator('#targets-list .cfg-card').first().locator('.path-dropdown-host > input');
      await tgtInput.focus();
      await page.waitForSelector('.path-dropdown:not([hidden])');
      await tgtInput.fill('.path-dropdown-create-does-not-exist');
      await page.waitForSelector('.path-dropdown .fail-text:not(:empty)');
      await tgtInput.fill(target);
      await page.waitForFunction(() => document.querySelectorAll('.path-dropdown:not([hidden]) .dir-item').length > 0);
      await page.locator('#targets-list .path-dropdown:not([hidden]) .pathpicker-create input').fill('下拉新建目录');
      await page.locator('#targets-list .path-dropdown:not([hidden]) .pathpicker-create button', { hasText: '新建并选中' }).click();
      await page.waitForFunction(() => document.querySelector('#targets-list .path-dropdown-host > input').value.includes('下拉新建目录'));
      assert(fs.existsSync(path.join(target, '下拉新建目录')), 'dropdown inline mkdir should create folder under current target dir');
      await tgtInput.evaluate(el => el.blur());

      // Settings page target path picker: navigate up from the just-chosen subfolder, then create a child directory.
      await page.locator('.target-root-browse').first().click();
      await page.waitForSelector('.pathpicker-modal');
      await page.locator('.pathpicker-modal button', { hasText: '上一级' }).click();
      await page.waitForFunction((t) => document.querySelector('.pathpicker-current').textContent.endsWith(t), target);
      await page.fill('.pathpicker-modal .pathpicker-create input', '设置页子目录');
      await page.locator('.pathpicker-modal button', { hasText: '新建并选中' }).last().click();
      await page.waitForFunction(() => document.querySelector('#targets-list .path-dropdown-host > input').value.includes('设置页子目录'));
      assert(fs.existsSync(path.join(target, '设置页子目录')), 'settings picker folder missing');
      // Reload without saving so settings test keeps original target root, then save normally.
      await page.reload();
      await page.waitForSelector('#sources-list input');
      await page.click('#save-settings-btn');
      await page.waitForFunction(() => document.getElementById('dirty-status').textContent.includes('已保存'), null, { timeout: 5000 });
      assert(fs.readFileSync(cfgPath, 'utf8').includes('# reelmark E2E'), 'settings save dropped top comment');

      // Mobile PWA: clean home screen, on-demand player sheet and management sheet.
      await page.setViewportSize({ width: 390, height: 844 });
      execFileSync('ffmpeg', ['-hide_banner', '-loglevel', 'error', '-y', '-f', 'lavfi', '-i', 'color=c=green:s=320x180:d=2', '-c:v', 'libvpx-vp9', '-b:v', '200k', path.join(src, '手机测试片.webm')]);
      await page.evaluate(async (s) => { await fetch('/api/scan', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ source: s }) }); }, 'main');
      for (let i = 0; i < 30; i++) {
        const st = await page.evaluate(async () => (await (await fetch('/api/scan/status')).json()).running);
        if (!st) break;
        await sleep(200);
      }
      await page.goto(base + '/m');
      await page.waitForSelector('.m-item');
      const homeClean = await page.evaluate(() => ({
        playerHidden: document.getElementById('m-player-modal').hidden,
        toolsHidden: document.getElementById('m-tools-modal').hidden,
        rootPathVisible: !!document.getElementById('m-target-root').offsetParent,
        subdirVisible: !!document.getElementById('m-subdir').offsetParent,
        chips: document.querySelectorAll('.m-chip').length,
      }));
      assert(homeClean.playerHidden && homeClean.toolsHidden && !homeClean.rootPathVisible && !homeClean.subdirVisible && homeClean.chips === 6, 'PWA home screen must only show list essentials: ' + JSON.stringify(homeClean));
      // Filter chip works
      await page.click('.m-chip[data-filter="watched"]');
      await page.waitForTimeout(400);
      await page.click('.m-chip[data-filter=""]');
      await page.waitForSelector('.m-item:has-text("手机测试片")');
      await page.click('.m-item:has-text("手机测试片")');
      await page.waitForSelector('#m-player-modal:not([hidden]) #m-video:not([hidden])');
      // Mobile: switching to a video opens the sheet and starts playback automatically.
      await page.waitForFunction(() => !document.getElementById('m-video').paused, null, { timeout: 8000 });
      await page.waitForFunction(() => document.getElementById('m-big-play').hidden, null, { timeout: 5000 });
      await page.evaluate(() => document.getElementById('m-video').pause());
      await page.locator('#m-stars .star-btn').nth(3).click();
      // Mobile rating auto-stamps category/name and marks the file watched.
      await page.waitForFunction(() => document.getElementById('m-seen').textContent.includes('已看'), null, { timeout: 6000 });
      await page.waitForFunction(async () => {
        const b = await (await fetch('/api/browse?source=main')).json();
        const it = b.items.find(i => i.name.includes('手机测试片'));
        return !!it && it.watched === true && !!it.org_tag && !!it.title;
      }, null, { timeout: 6000 });
      // The 已看 button still toggles both ways.
      await page.click('#m-seen');
      await page.waitForFunction(() => document.getElementById('m-seen').textContent.includes('标为已看'), null, { timeout: 5000 });
      await page.click('#m-seen');
      await page.waitForFunction(() => document.getElementById('m-seen').textContent.includes('已看'), null, { timeout: 5000 });
      await page.click('#m-org-details summary');
      await page.click('#m-newdir');
      await page.waitForSelector('.pathpicker-modal');
      await page.fill('.pathpicker-create input', '手机子目录');
      await page.locator('.pathpicker-modal button', { hasText: '新建并选中' }).last().click();
      await page.waitForFunction(() => document.getElementById('m-subdir').value === '手机子目录');
      assert(pageErrors.length === 0, 'browser JS errors after mobile: ' + pageErrors.join('; '));
      // Organise current file from player sheet
      await page.click('#m-organize');
      await page.waitForSelector('.modal');
      await page.locator('.modal button').last().click();
      await page.waitForFunction(() => document.getElementById('m-player-modal').hidden, null, { timeout: 15000 });
      assert(fs.readdirSync(path.join(target, '手机子目录')).some(n => n.endsWith('.webm')), 'mobile single-item organise should move file into chosen subdir');
      // Management sheet opens and closes cleanly
      await page.click('#m-open-tools');
      await page.waitForSelector('#m-tools-modal:not([hidden])');
      assert(await page.evaluate(() => !!document.getElementById('m-target-root').offsetParent), 'target root editor available inside management sheet');
      await page.click('#m-close-tools');

      // Fresh phone context: visiting /m unauthenticated must return to /m after login, not /files.
      const phoneCtx = await browser.newContext({
        viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true,
        userAgent: 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1',
      });
      try {
        const pp = await phoneCtx.newPage();
        await pp.goto(base + '/');
        await pp.waitForSelector('#login-btn');
        await pp.fill('#password', 'password123');
        await pp.click('#login-btn');
        await pp.waitForURL('**/m', { timeout: 5000 });
        await pp.waitForSelector('#m-open-tools');
        // Desktop /files on narrow screen must still show a non-zero file list area.
        await pp.goto(base + '/files');
        await pp.waitForSelector('#file-list');
        await pp.waitForTimeout(400);
        const flH = await pp.evaluate(() => document.getElementById('file-list').getBoundingClientRect().height);
        assert(flH >= 200, 'narrow /files sidebar file list must stay visible, got height ' + flH);
      } finally {
        await phoneCtx.close();
      }

      console.log('E2E PASS: login, play UI, rating, path picker + create, remembered tag/name/target/subdir, focus dropdown (source+target), organise, delete, settings, PWA clean home + player sheet + organise');
    } finally {
      await browser.close();
    }
  } finally {
    srv.kill('SIGTERM');
    await sleep(300);
    try { fs.rmSync(root, { recursive: true, force: true }); } catch {}
    if (process.env.REELMARK_DEBUG_STDERR) console.error(stderr);
  }
})().catch(e => { console.error(e.stack || e); process.exit(1); });
