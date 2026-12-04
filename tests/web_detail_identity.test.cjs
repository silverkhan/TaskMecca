const assert = require('node:assert/strict');
const path = require('node:path');
const {test} = require('node:test');
const fixture = require('./helpers/workflow_fixture.cjs');

const browserModule = process.env.WORKFLOW_PLAYWRIGHT_MODULE;
const webRoot = path.resolve('goassets/template/_task_mecca/framework/web');

test('detail identity follows the header in document and raw views', {skip: !browserModule, timeout: 45000}, async () => {
  const server = await fixture.start(webRoot);
  let browser;
  try {
    browser = await require(browserModule).chromium.launch({
      headless: true,
      executablePath: process.env.CHROME_EXECUTABLE,
    });
    const page = await browser.newPage({viewport: {width: 1440, height: 900}});
    page.setDefaultTimeout(6000);
    const task = {
      ...fixture.task(),
      title: '아주 긴 제목 '.repeat(35).trim(),
      raw_markdown: 'Synthetic raw line\n'.repeat(180),
    };
    const other = {...task, id: 'FLOW-2', state: 'doing', file_state: 'doing', title: '두 번째 과제'};
    await page.route('**/*', route => {
      const url = new URL(route.request().url());
      if (url.origin !== server.origin) return route.abort();
      if (url.pathname === '/api/tasks/FLOW-1') return route.fulfill({json: task});
      if (url.pathname === '/api/tasks/FLOW-2') return route.fulfill({json: other});
      return route.continue();
    });
    await page.addInitScript(() => {
      localStorage.setItem('task-mecca-language', 'ko');
      window.EventSource = class { addEventListener() {} close() {} };
      const add = window.addEventListener.bind(window);
      const remove = window.removeEventListener.bind(window);
      window.identityListeners = new Set();
      window.addEventListener = (type, fn, options) => {
        if (type === 'scroll' && fn.name === 'schedule') window.identityListeners.add(fn);
        add(type, fn, options);
      };
      window.removeEventListener = (type, fn, options) => {
        if (type === 'scroll') window.identityListeners.delete(fn);
        remove(type, fn, options);
      };
    });
    const query = '?project=' + encodeURIComponent(fixture.project);
    const row = page.locator('.detail-identity');
    const visible = page.locator('.detail-identity.visible');
    const scrollPastHeader = () => page.evaluate(async () => {
      await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
      const head = document.querySelector('.detail-head').getBoundingClientRect();
      const bar = document.querySelector('.topbar').getBoundingClientRect();
      scrollTo({top: scrollY + head.bottom - bar.height + 8, behavior: 'instant'});
    });
    const checkPlacement = async () => {
      await visible.waitFor();
      await page.waitForFunction(() => {
        const row = document.querySelector('.detail-identity.visible')?.getBoundingClientRect();
        const bar = document.querySelector('.topbar').getBoundingClientRect();
        return row && Math.abs(row.top - bar.bottom) < 1;
      });
      const geometry = await row.evaluate(el => {
        const rect = el.getBoundingClientRect();
        const bar = document.querySelector('.topbar').getBoundingClientRect();
        const head = document.querySelector('.detail-head').getBoundingClientRect();
        return {top: rect.top, bar: bar.bottom, head: head.bottom};
      });
      assert.ok(geometry.head <= geometry.bar);
      assert.ok(Math.abs(geometry.top - geometry.bar) < 1, JSON.stringify(geometry));
    };
    await page.goto(server.origin + '/tasks/FLOW-1' + query);
    await row.waitFor({state: 'attached'});
    assert.equal(await row.isVisible(), false);
    await page.evaluate(async () => {
      const head = document.querySelector('.detail-head').getBoundingClientRect();
      const bar = document.querySelector('.topbar').getBoundingClientRect();
      scrollTo({top: scrollY + head.bottom - bar.height - 16, behavior: 'instant'});
      await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
    });
    assert.equal(await row.isVisible(), false, 'partially visible header still owns the identity');
    await scrollPastHeader();
    await checkPlacement();
    assert.equal(await row.locator('.status').textContent(), '완료');
    assert.equal(await row.locator('.detail-identity-id').textContent(), task.id);
    assert.equal(await row.locator('.detail-identity-title').textContent(), task.title);

    await page.setViewportSize({width: 320, height: 844});
    await scrollPastHeader();
    await checkPlacement();
    assert.equal(await row.evaluate(el => {
      const [status, id, title] = el.children;
      const right = Math.min(el.getBoundingClientRect().right, innerWidth);
      return status.getBoundingClientRect().right < id.getBoundingClientRect().left &&
        id.getBoundingClientRect().right <= right && title.scrollWidth > title.clientWidth &&
        getComputedStyle(title).textOverflow === 'ellipsis';
    }), true);

    await page.evaluate(() => scrollTo({top: 0, behavior: 'instant'}));
    await row.waitFor({state: 'hidden'});
    await page.locator('#rawToggle').click();
    const raw = page.locator('pre.raw');
    await raw.waitFor();
    assert.ok(await raw.evaluate(el => {
      el.scrollTop = 100;
      return el.scrollTop > 0;
    }));
    assert.equal(await row.isVisible(), false);
    await scrollPastHeader();
    await checkPlacement();

    await page.evaluate(() => scrollTo({top: 0, behavior: 'instant'}));
    await row.waitFor({state: 'hidden'});
    await page.locator('#rawToggle').click();
    await page.locator('.detail-toc-fab').click();
    const link = page.locator('.detail-toc [data-toc-target="lifecycle"]');
    await link.click();
    await page.waitForFunction(() => {
      const section = document.querySelector('#lifecycle h2')?.getBoundingClientRect();
      const row = document.querySelector('.detail-identity.visible')?.getBoundingClientRect();
      return row && section.top >= row.bottom && section.top < innerHeight;
    });
    assert.equal(new URL(page.url()).hash, '#lifecycle');

    await page.evaluate(() => openTask('FLOW-2'));
    await page.waitForFunction(() => document.querySelector('.detail-head .detail-id')?.textContent === 'FLOW-2');
    await scrollPastHeader();
    await checkPlacement();
    assert.equal(await row.locator('.status').textContent(), '작업 중');
    assert.equal(await row.locator('.detail-identity-id').textContent(), other.id);
    assert.equal(await row.locator('.detail-identity-title').textContent(), other.title);

    await page.goBack();
    await page.waitForFunction(() => document.querySelector('.detail-identity-id')?.textContent === 'FLOW-1');
    assert.equal(new URL(page.url()).hash, '#lifecycle');
    await page.goForward();
    await page.waitForFunction(() => document.querySelector('.detail-identity-id')?.textContent === 'FLOW-2');
    assert.equal(await page.evaluate(() => window.identityListeners.size), 1);
    await page.evaluate(() => closeTask());
    await row.waitFor({state: 'detached'});
    assert.equal(await page.evaluate(() => window.identityListeners.size), 0);
  } finally {
    await browser?.close();
    await server.close();
  }
});
