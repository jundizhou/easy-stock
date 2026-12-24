const crypto = require('node:crypto');
const http = require('node:http');

const MAX_REQUEST_BYTES = 32 << 10;

function createReviewBrowserBridge({ source, label, validateURL, collect, logger = console }) {
  const token = crypto.randomBytes(24).toString('hex');
  let server;
  let baseURL = '';

  async function start() {
    if (server) return { baseURL, token };
    server = http.createServer(async (request, response) => {
      try {
        if (!authorized(request, token)) {
          writeJSON(response, 401, { ok: false, error: 'unauthorized' });
          return;
        }
        const requestURL = new URL(request.url || '/', 'http://127.0.0.1');
        if (request.method === 'GET' && requestURL.pathname === '/health') {
          writeJSON(response, 200, { ok: true });
          return;
        }
        if (request.method !== 'POST' || requestURL.pathname !== `/v1/${source}/collect`) {
          writeJSON(response, 404, { ok: false, error: 'not_found' });
          return;
        }
        const body = await readJSON(request);
        const profileId = String(body.profile_id || '').trim();
        const homepageURL = validateURL(body.homepage_url);
        const limit = Math.max(1, Math.min(Number(body.limit) || 5, 5));
        if (!profileId) throw new Error(`${label}配置 ID 不能为空`);
        const data = await collect({ profileId, homepageURL, limit });
        writeJSON(response, 200, { ok: true, data });
      } catch (error) {
        logger.warn?.(`${source} browser bridge failed: ${error.message}`);
        writeJSON(response, 502, { ok: false, error: error.message || `${label}浏览器采集失败` });
      }
    });
    await new Promise((resolve, reject) => {
      server.once('error', reject);
      server.listen(0, '127.0.0.1', resolve);
    });
    const address = server.address();
    if (!address || typeof address === 'string') throw new Error(`${label}浏览器桥接端口不可用`);
    baseURL = `http://127.0.0.1:${address.port}`;
    return { baseURL, token };
  }

  async function close() {
    const active = server;
    server = undefined;
    baseURL = '';
    if (!active) return;
    const closed = new Promise((resolve) => active.close(() => resolve()));
    active.closeIdleConnections?.();
    active.closeAllConnections?.();
    await closed;
  }

  return {
    start,
    close,
    get baseURL() { return baseURL; },
    token,
  };
}

function authorized(request, token) {
  const supplied = Buffer.from(String(request.headers['x-a-stock-browser-token'] || ''));
  if (supplied.length !== token.length) return false;
  return crypto.timingSafeEqual(supplied, Buffer.from(token));
}

function readJSON(request) {
  return new Promise((resolve, reject) => {
    const chunks = [];
    let size = 0;
    request.on('data', (chunk) => {
      size += chunk.length;
      if (size > MAX_REQUEST_BYTES) {
        reject(new Error('浏览器桥接请求过大'));
        request.destroy();
        return;
      }
      chunks.push(chunk);
    });
    request.on('end', () => {
      try {
        resolve(JSON.parse(Buffer.concat(chunks).toString('utf8') || '{}'));
      } catch {
        reject(new Error('浏览器桥接请求格式无效'));
      }
    });
    request.on('error', reject);
  });
}

function writeJSON(response, status, value) {
  const body = Buffer.from(JSON.stringify(value));
  response.writeHead(status, {
    'Content-Type': 'application/json; charset=utf-8',
    'Content-Length': body.length,
    'Cache-Control': 'no-store',
  });
  response.end(body);
}

module.exports = { createReviewBrowserBridge };
