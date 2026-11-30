const assert = require('node:assert/strict');
const { EventEmitter } = require('node:events');
const test = require('node:test');
const { JSDOM } = require('jsdom');
const { hasLoggedInBrowserSession, partitionForProfile } = require('../browser-auth.cjs');
const { createXBrowserBridge, readXPage, parseXTarget, validXURL } = require('../x-browser-bridge.cjs');

test('X bridge requires its loopback token and canonicalizes both collection targets', async (t) => {
  const received = [];
  const bridge = createXBrowserBridge({
    collector: async (input) => { received.push(input); return { articles: [] }; },
    logger: { warn() {} },
  });
  t.after(() => bridge.close());
  const { baseURL, token } = await bridge.start();
  assert.match(baseURL, /^http:\/\/127\.0\.0\.1:\d+$/);

  function request(target, auth) {
    return fetch(`${baseURL}/v1/x/collect`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-A-Stock-Browser-Token': auth },
      body: JSON.stringify({ profile_id: 'x-personal', homepage_url: target, limit: 99 }),
    });
  }
  assert.equal((await request('https://twitter.com/Market', 'invalid')).status, 401);
  assert.equal((await request('https://x.com.example.invalid/Market', token)).status, 502);
  assert.equal((await request('https://twitter.com/Market?source=share', token)).status, 200);
  assert.equal((await request('https://x.com/Market/status/123/photo/1?s=20', token)).status, 200);
  assert.deepEqual(received, [
    { profileId: 'x-personal', homepageURL: 'https://x.com/market', limit: 5 },
    { profileId: 'x-personal', homepageURL: 'https://x.com/market/status/123', limit: 5 },
  ]);
  assert.throws(() => validXURL('https://x.com:8443/Market'), /HTTPS/);
});

test('X DOM extraction verifies the permalink author, body, and datetime', () => {
  const card = (handle, id, body) => `
    <article data-testid="tweet">
      <div data-testid="User-Name"><a href="/${handle}"><span>Market Desk</span></a></div>
      <a role="link" href="/${handle}/status/${id}"><time datetime="2026-08-04T08:30:00Z">Aug 4</time></a>
      ${body}
    </article>`;
  const dom = new JSDOM(`
    <main data-testid="primaryColumn">
      ${card('Market', '123', `
        <div role="link" data-testid="quoteTweet"><div data-testid="tweetText">Quoted content</div></div>
        <div data-testid="tweetText">Tracking <span>$NVDA</span>.</div>
        <button data-testid="tweet-text-show-more-link">Show more</button>`)}
      ${card('Other', '456', '<div data-testid="tweetText">Other account</div>')}
    </main>`, { url: 'https://x.com/market', runScripts: 'outside-only' });
  try {
    const inspect = (target) => JSON.parse(dom.window.eval(`JSON.stringify((${readXPage})(${JSON.stringify(target)}, ${parseXTarget}))`));
    assert.deepEqual(inspect({ handle: 'market', id: '' }).articles, [{
      author_name: 'Market Desk', original_url: 'https://x.com/market/status/123', published_at: '2026-08-04T08:30:00Z',
      content_text: 'Tracking $NVDA.', needs_detail: true,
    }]);
    assert.equal(inspect({ handle: 'market', id: '999' }).articles.length, 0);
    dom.reconfigure({ url: 'https://x.com/i/flow/login' });
    assert.equal(inspect({ handle: 'market', id: '' }).blocked, true);
  } finally {
    dom.window.close();
  }
});

test('X login status uses a local marker and an isolated Electron partition', () => {
  const marker = { name: 'auth_token', domain: '.x.com', value: '1', expires: -1 };
  assert.equal(hasLoggedInBrowserSession({ cookies: [marker] }, 'x'), true);
  assert.equal(hasLoggedInBrowserSession({ cookies: [{ ...marker, domain: '.x.com.example.invalid' }] }, 'x'), false);
  assert.equal(hasLoggedInBrowserSession({ cookies: [{ ...marker, expires: 1 }] }, 'x'), false);
  assert.notEqual(partitionForProfile('x', 'personal'), partitionForProfile('xueqiu', 'personal'));
  assert.notEqual(partitionForProfile('x', 'person-a'), partitionForProfile('x', 'person-b'));
});

test('X timeline reads at DOM readiness, sorts pinned posts and opens long posts', { timeout: 5_000 }, async (t) => {
  const navigated = [];
  const card = (id, date, content, more = false) => `<article data-testid="tweet">
    <a href="/market/status/${id}"><time datetime="${date}"></time></a>
    <div data-testid="tweetText">${content}</div>
    ${more ? '<a data-testid="tweet-text-show-more-link">Show more</a>' : ''}
  </article>`;
  class FixtureWindow {
    constructor(options) {
      assert.equal(options.webPreferences.partition, 'fixture-x-personal');
      this.webContents = new EventEmitter();
      this.webContents.setWindowOpenHandler = () => {};
      this.webContents.executeJavaScript = async (script) => this.dom.window.eval(script);
    }
    async loadURL(url) {
      navigated.push(url);
      this.dom?.window.close();
      const article = card('456', '2026-08-04T09:30:00Z', 'Expanded market post with important context.');
      const timeline = card('123', '2026-04-01T06:30:00Z', 'Pinned older post.')
        + card('456', '2026-08-04T09:30:00Z', 'Expanded market…', true);
      this.dom = new JSDOM(url.endsWith('/456') ? article : timeline, { url, runScripts: 'outside-only' });
      this.webContents.emit('dom-ready');
      return new Promise(() => {});
    }
    isDestroyed() { return false; }
    destroy() { this.dom.window.close(); }
  }
  const bridge = createXBrowserBridge({
    BrowserWindow: FixtureWindow,
    partitionForProfile: (id) => `fixture-${id}`,
    logger: { warn() {} },
  });
  t.after(() => bridge.close());
  const { baseURL, token } = await bridge.start();
  const response = await fetch(`${baseURL}/v1/x/collect`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-A-Stock-Browser-Token': token },
    body: JSON.stringify({ profile_id: 'x-personal', homepage_url: 'https://x.com/market', limit: 1 }),
  });
  assert.equal(response.status, 200);
  const { data } = await response.json();
  assert.equal(data.articles.length, 1);
  assert.equal(data.articles[0].content_text, 'Expanded market post with important context.');
  assert.deepEqual(navigated, ['https://x.com/market', 'https://x.com/market/status/456']);
});
