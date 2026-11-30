const { setTimeout: delay } = require('node:timers/promises');
const { createReviewBrowserBridge } = require('./review-browser-bridge.cjs');

function parseXTarget(value) {
  try {
    const url = new URL(String(value || ''));
    if (url.protocol !== 'https:' || url.username || url.password || url.port
      || !/^(?:(?:www|mobile)\.)?(?:x|twitter)\.com$/i.test(url.hostname)) return null;
    const article = url.pathname.match(/^\/([a-z0-9_]{1,15}|i\/web)\/status\/([1-9][0-9]{0,18})(?:\/(?:photo|video)\/[1-9][0-9]*)?\/?$/i);
    if (article) {
      const handle = article[1].toLowerCase();
      return { handle: handle === 'i' || handle === 'i/web' ? '' : handle, id: article[2] };
    }
    const profile = url.pathname.match(/^\/([a-z0-9_]{1,15})\/?$/i);
    return profile ? { handle: profile[1].toLowerCase(), id: '' } : null;
  } catch {
    return null;
  }
}

function validXURL(value) {
  const target = parseXTarget(value);
  if (!target) throw new Error('请提供 X 的 HTTPS 作者主页或帖子链接');
  const profile = `https://x.com/${target.handle || 'i/web'}`;
  return target.id ? `${profile}/status/${target.id}` : profile;
}

function createXBrowserBridge({ BrowserWindow, partitionForProfile, collector, logger }) {
  return createReviewBrowserBridge({
    source: 'x',
    label: 'X',
    validateURL: validXURL,
    collect: collector || ((input) => collectXWithElectron({ BrowserWindow, partitionForProfile, ...input })),
    logger,
  });
}

function readXPage(target, parseTarget) {
  const main = document.querySelector('[data-testid="primaryColumn"]') || document;
  const blocked = /^(?:\/login|\/i\/flow\/login|\/account\/access|\/i\/flow\/challenge)(?:\/|$)/.test(location.pathname)
    || Boolean(main.querySelector('input[autocomplete="current-password"], iframe[src*="captcha"]'));
  const loginGate = !target.id && !document.querySelector('[data-testid="SideNav_AccountSwitcher_Button"], [data-testid="AppTabBar_Home_Link"]')
    && Boolean(document.querySelector('a[data-testid="loginButton"], [data-testid="sheetDialog"] a[href*="/login"]'));
  if (blocked || loginGate) return { blocked: true, articles: [] };
  const current = parseTarget(location.href);
  if (!target.id && current?.handle !== target.handle) return { blocked: false, empty: false, articles: [] };
  const articles = [];
  for (const card of main.querySelectorAll('article[data-testid="tweet"]')) {
    const ownNode = (selector) => [...card.querySelectorAll(selector)].find((node) => {
      // The permalink and "Show more" are links too. Quote cards use a
      // clickable container, while the post's own timestamp sits in an anchor.
      const wrapper = node.closest('div[role="link"], [data-testid="quoteTweet"]');
      return !wrapper || wrapper === card || !card.contains(wrapper);
    });
    const time = ownNode('time[datetime]');
    const link = time?.closest('a[href]');
    const post = link && parseTarget(link.href);
    if (!post?.id || !post.handle || (target.id ? post.id !== target.id : post.handle !== target.handle)) continue;
    const text = ownNode('[data-testid="tweetText"]');
    const author = ownNode('[data-testid="User-Name"]');
    const displayName = [...(author?.querySelectorAll('a[href] span') || [])]
      .map((node) => node.textContent.trim()).find((value) => value && !value.startsWith('@'));
    articles.push({
      author_name: displayName || '',
      original_url: `https://x.com/${post.handle}/status/${post.id}`,
      published_at: time.getAttribute('datetime'),
      content_text: String(text?.innerText || text?.textContent || '').trim(),
      needs_detail: Boolean(ownNode('[data-testid="tweet-text-show-more-link"]')),
    });
  }
  const emptyState = main.querySelector('[data-testid="empty_state_header_text"]')?.textContent || '';
  const empty = !target.id && /hasn.t posted|no posts yet|还没有发帖|尚未发布/i.test(emptyState);
  return { blocked: false, empty, articles };
}

async function waitForXPage(window, target, milliseconds, optional = false) {
  const until = Date.now() + milliseconds;
  const script = `(${readXPage})(${JSON.stringify(target)}, ${parseXTarget})`;
  do {
    const page = await window.webContents.executeJavaScript(script);
    if (page.blocked) throw new Error('X 要求登录或安全验证，请在设置中重新登录 X');
    if (target.id) {
      const complete = page.articles.filter((item) => item.content_text && !item.needs_detail);
      if (complete.length) return complete;
    } else if (page.articles.length || page.empty) {
      return page.articles;
    }
    await delay(350);
  } while (Date.now() < until);
  if (optional) return [];
  throw new Error('没有读到 X 帖子，请确认账号或帖子可访问，并检查 X 登录状态');
}

async function collectXWithElectron({ BrowserWindow, partitionForProfile, profileId, homepageURL, limit }) {
  const target = parseXTarget(homepageURL);
  const window = new BrowserWindow({
    width: 1200,
    height: 1000,
    show: false,
    webPreferences: {
      partition: partitionForProfile(profileId),
      contextIsolation: true,
      sandbox: true,
      nodeIntegration: false,
      backgroundThrottling: false,
    },
  });
  window.webContents.setWindowOpenHandler(() => ({ action: 'deny' }));
  for (const name of ['will-navigate', 'will-redirect']) {
    window.webContents.on(name, (event, navigation) => {
      const destination = typeof navigation === 'string' ? navigation : navigation?.url || event.url;
      try {
        // X's sign-in and challenge pages are also needed to identify stale sessions.
        const url = new URL(destination);
        if (parseXTarget(`${url.origin}/home`) && !url.username && !url.password) return;
      } catch {}
      event.preventDefault();
    });
  }
  let timer;
  try {
    return await Promise.race([
      collectXPages(window, target, homepageURL, limit),
      new Promise((_, reject) => {
        timer = setTimeout(() => reject(new Error('X 页面加载超时')), target.id ? 22_000 : 40_000);
      }),
    ]);
  } finally {
    clearTimeout(timer);
    if (!window.isDestroyed()) window.destroy();
  }
}

async function loadXPage(window, url) {
  const contents = window.webContents;
  let onReady;
  const domReady = new Promise((resolve) => {
    onReady = resolve;
    contents.once('dom-ready', onReady);
  });
  try {
    // X can render a usable timeline while images and other resources load.
    await Promise.race([domReady, window.loadURL(url)]);
  } finally {
    contents.removeListener('dom-ready', onReady);
  }
}

async function collectXPages(window, target, homepageURL, limit) {
  await loadXPage(window, homepageURL);
  const first = await waitForXPage(window, target, 8500);
  if (target.id) {
    return { articles: first.slice(0, 1) };
  }
  const byURL = new Map(first.map((item) => [item.original_url, item]));
  for (let index = 0; byURL.size > 0 && byURL.size <= limit && index < 3; index += 1) {
    await window.webContents.executeJavaScript('window.scrollBy(0, Math.floor(innerHeight * 0.8))');
    await delay(600);
    for (const item of await waitForXPage(window, target, 1600, true)) byURL.set(item.original_url, item);
  }
  const articles = [];
  const newest = [...byURL.values()].sort((left, right) => Date.parse(right.published_at) - Date.parse(left.published_at));
  for (let item of newest) {
    if (articles.length >= limit) break;
    if (item.needs_detail) {
      await loadXPage(window, item.original_url);
      [item] = await waitForXPage(window, parseXTarget(item.original_url), 3500, true);
    }
    if (item?.content_text && !item.needs_detail) articles.push(item);
  }
  if (!articles.length && newest.some((item) => item.needs_detail)) {
    throw new Error('找到了 X 长帖，但未能读取完整正文，请重试');
  }
  return { articles };
}

module.exports = { createXBrowserBridge, readXPage, parseXTarget, validXURL };
