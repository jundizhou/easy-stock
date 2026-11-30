const { createReviewBrowserBridge } = require('./review-browser-bridge.cjs');

const DEFAULT_PAGE_TIMEOUT_MS = 30_000;

function createTaogubaBrowserBridge({ BrowserWindow, partitionForProfile, collector, logger }) {
  if (typeof BrowserWindow !== 'function' && typeof collector !== 'function') {
    throw new Error('BrowserWindow is required');
  }
  if (typeof partitionForProfile !== 'function' && typeof collector !== 'function') {
    throw new Error('partitionForProfile is required');
  }
  return createReviewBrowserBridge({
    source: 'taoguba',
    label: '淘股吧',
    validateURL: validTaogubaURL,
    collect: collector || ((input) => collectTaogubaWithElectron({ BrowserWindow, partitionForProfile, ...input })),
    logger,
  });
}

async function collectTaogubaWithElectron({ BrowserWindow, partitionForProfile, profileId, homepageURL, limit = 5 }) {
  const window = new BrowserWindow({
    width: 1180,
    height: 820,
    show: false,
    backgroundColor: '#ffffff',
    webPreferences: {
      partition: partitionForProfile(profileId),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
      backgroundThrottling: false,
    },
  });
  window.webContents.setWindowOpenHandler(() => ({ action: 'deny' }));
  try {
    await loadPage(window, homepageURL);
    const homepage = await window.webContents.executeJavaScript(`(${homepageExtraction.toString()})()`, true);
    assertReadablePage(homepage);
    const articles = [];
    const seen = new Set();
    for (const candidate of homepage.candidates || []) {
      if (articles.length >= limit) break;
      const articleURL = validTaogubaArticleURL(candidate.url);
      if (!articleURL || seen.has(articleURL)) continue;
      seen.add(articleURL);
      let extracted;
      try {
        await loadPage(window, articleURL);
        extracted = await window.webContents.executeJavaScript(`(${articleExtraction.toString()})()`, true);
        assertReadablePage(extracted);
      } catch (error) {
        if (/验证|登录状态/.test(String(error.message || ''))) throw error;
        extracted = null;
      }
      const contentText = cleanText(extracted?.content_text || candidate.content_text || '', 50_000);
      const title = cleanText(extracted?.title || candidate.title || firstContentLine(contentText), 300);
      if (!title || contentText.length < 20) continue;
      articles.push({
        title,
        original_url: articleURL,
        content_text: contentText,
        published_at: cleanText(extracted?.published_at || candidate.published_at || '', 120),
      });
      await delay(350);
    }
    if (!articles.length) throw new Error('内置浏览器未发现可读取的淘股吧文章');
    return {
      author_name: cleanText(homepage.author_name || '', 120),
      external_id: cleanText(homepage.external_id || lastPathPart(homepageURL), 80),
      articles,
      error: '',
    };
  } finally {
    if (!window.isDestroyed()) window.destroy();
  }
}

async function loadPage(window, pageURL) {
  await Promise.race([
    window.loadURL(pageURL),
    new Promise((_, reject) => setTimeout(() => reject(new Error('淘股吧页面加载超时')), DEFAULT_PAGE_TIMEOUT_MS)),
  ]);
  await delay(1_500);
}

function homepageExtraction() {
  const clean = (value, limit = 50000) => String(value || '').replace(/\u00a0/g, ' ').replace(/[ \t]+\n/g, '\n').replace(/\n{3,}/g, '\n\n').trim().slice(0, limit);
  const bodyText = clean(document.body?.innerText || '', 100000);
  const title = clean(document.title, 300);
  const verification = /滑动验证|访问验证|请完成验证|安全验证页面|验证码/.test(`${title}\n${bodyText}`);
  const loginUserID = String(globalThis.loginUserID || '').trim();
  const loginUserName = clean(globalThis.loginUserName || '', 120);
  const loginRequired = (!loginUserID || loginUserID === '0') && !loginUserName;
  const match = location.pathname.match(/^\/blog\/(\d+)/i);
  const externalId = match?.[1] || '';
  let authorName = clean(globalThis.bk_userName || '', 120);
  if (!authorName) {
    const selectors = ['.blog-name', '.blog_user_name', '[class*="user-name"]', '[class*="userName"]', '.right-data-user a', 'h1'];
    for (const selector of selectors) {
      const value = clean(document.querySelector(selector)?.textContent || '', 120);
      if (value && value.length <= 80) { authorName = value; break; }
    }
  }
  if (!authorName) authorName = title.replace(/[_|\-].*淘股吧.*$/i, '').trim();
  const results = [];
  const seen = new Set();
  for (const anchor of document.querySelectorAll('a[href]')) {
    let target;
    try { target = new URL(anchor.href, location.href); } catch { continue; }
    const hostname = target.hostname.toLowerCase();
    if (target.protocol !== 'https:' || !(hostname === 'tgb.cn' || hostname.endsWith('.tgb.cn') || hostname === 'taoguba.com.cn' || hostname.endsWith('.taoguba.com.cn'))) continue;
    const articleMatch = target.pathname.match(/^\/a\/([a-z0-9]+)(?:-\d+)?\/?$/i);
    if (!articleMatch) continue;
    const canonical = `https://www.tgb.cn/a/${articleMatch[1]}`;
    if (seen.has(canonical)) continue;
    const card = anchor.closest('[class*="tittle"], article, li, tr, [class*="topic"]') || anchor.parentElement;
    const cardText = clean(card?.innerText || anchor.innerText || '', 50000);
    const heading = clean(anchor.getAttribute('title') || anchor.textContent || card?.querySelector?.('[class*="title"],[class*="tittle"],h1,h2,h3,h4')?.textContent || '', 300);
    const dateMatch = cardText.match(/20\d{2}[-\/.]\d{1,2}[-\/.]\d{1,2}(?:\s+\d{1,2}:\d{2})?/);
    results.push({ url: canonical, title: heading, content_text: cardText, published_at: dateMatch?.[0] || '' });
    seen.add(canonical);
    if (results.length >= 12) break;
  }
  return { url: location.href, title, verification, login_required: loginRequired, author_name: authorName, external_id: externalId, candidates: results };
}

function articleExtraction() {
  const clean = (value, limit = 50000) => String(value || '').replace(/\u00a0/g, ' ').replace(/[ \t]+\n/g, '\n').replace(/\n{3,}/g, '\n\n').trim().slice(0, limit);
  const bodyText = clean(document.body?.innerText || '', 100000);
  const pageTitle = clean(document.title, 300);
  const verification = /滑动验证|访问验证|请完成验证|安全验证页面|验证码/.test(`${pageTitle}\n${bodyText}`);
  const loginUserID = String(globalThis.loginUserID || '').trim();
  const loginUserName = clean(globalThis.loginUserName || '', 120);
  const loginRequired = (!loginUserID || loginUserID === '0') && !loginUserName;
  const contentNode = document.querySelector('#first.article-text, #first, .article-text.p_coten, .article-text, .p_coten');
  const contentText = clean(contentNode?.innerText || contentNode?.textContent || '', 50000);
  const title = clean(document.querySelector('#stockTitle, .article-tittle')?.textContent || pageTitle.replace(/[_|\-].*淘股吧.*$/i, ''), 300);
  const metaText = clean(document.querySelector('.article-data')?.innerText || '', 1000);
  const publishedAt = metaText.match(/20\d{2}[-\/.]\d{1,2}[-\/.]\d{1,2}(?:\s+\d{1,2}:\d{2})?/)?.[0] || '';
  return { url: location.href, title, content_text: contentText, published_at: publishedAt, verification, login_required: loginRequired };
}

function assertReadablePage(page) {
  if (page?.verification) throw new Error('淘股吧仍要求安全验证；请在内置登录窗口完成验证后重试');
  if (page?.login_required) throw new Error('淘股吧浏览器会话已失去登录状态，请重新登录');
}

function validTaogubaURL(value) {
  const parsed = new URL(String(value || ''));
  const hostname = parsed.hostname.toLowerCase();
  if (parsed.protocol !== 'https:' || !(hostname === 'tgb.cn' || hostname.endsWith('.tgb.cn') || hostname === 'taoguba.com.cn' || hostname.endsWith('.taoguba.com.cn'))) {
    throw new Error('只允许访问淘股吧 HTTPS 页面');
  }
  parsed.hash = '';
  return parsed.toString();
}

function validTaogubaArticleURL(value) {
  try {
    const parsed = new URL(String(value || ''));
    const hostname = parsed.hostname.toLowerCase();
    if (parsed.protocol !== 'https:' || !(hostname === 'tgb.cn' || hostname.endsWith('.tgb.cn') || hostname === 'taoguba.com.cn' || hostname.endsWith('.taoguba.com.cn'))) return '';
    const match = parsed.pathname.match(/^\/a\/([a-z0-9]+)(?:-\d+)?\/?$/i);
    return match ? `https://www.tgb.cn/a/${match[1]}` : '';
  } catch {
    return '';
  }
}

function cleanText(value, limit) {
  return String(value || '').replace(/\u00a0/g, ' ').replace(/[ \t]+\n/g, '\n').replace(/\n{3,}/g, '\n\n').trim().slice(0, limit);
}

function firstContentLine(value) {
  return String(value || '').split('\n').map((line) => line.trim()).find(Boolean) || '';
}

function lastPathPart(value) {
  try {
    return new URL(value).pathname.split('/').filter(Boolean).pop() || '';
  } catch {
    return '';
  }
}

function delay(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

module.exports = {
  collectTaogubaWithElectron,
  createTaogubaBrowserBridge,
  validTaogubaArticleURL,
  validTaogubaURL,
};
