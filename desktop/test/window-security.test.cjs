const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { pathToFileURL } = require('node:url');
const test = require('node:test');

const {
  assertTrustedMainSender,
  attachMainWindowGuards,
  isTrustedMainRendererURL,
} = require('../window-security.cjs');

test('main.cjs enables sandbox on mainWindow and guards privileged IPC handlers', () => {
  const mainSource = fs.readFileSync(path.resolve(__dirname, '..', 'main.cjs'), 'utf8');
  assert.match(
    mainSource,
    /preload:\s*path\.join\(__dirname,\s*'preload\.cjs'\)[\s\S]{0,160}sandbox:\s*true/,
    'mainWindow should explicitly enable sandbox: true',
  );
  assert.match(
    mainSource,
    /ipcMain\.handle\('backend-config',\s*\(event\)\s*=>\s*\{\s*verifyMainWindowIPC\(event\);/,
    'backend-config IPC should verify trusted mainWindow sender',
  );
  assert.match(
    mainSource,
    /const OFFICIAL_WEBSITE_URL = 'https:\/\/easy-stock\.org';/,
    'main.cjs should define the official website URL constant',
  );
  assert.match(
    mainSource,
    /ipcMain\.handle\('app-open-website',\s*\(event\)\s*=>\s*\{\s*verifyMainWindowIPC\(event,\s*true\);\s*return shell\.openExternal\(OFFICIAL_WEBSITE_URL\);/,
    'app-open-website IPC should verify trusted mainWindow sender and open the fixed official website URL',
  );
  const preloadSource = fs.readFileSync(path.resolve(__dirname, '..', 'preload.cjs'), 'utf8');
  assert.match(
    preloadSource,
    /openOfficialWebsite:\s*\(\)\s*=>\s*ipcRenderer\.invoke\('app-open-website'\)/,
    'preload.cjs should expose openOfficialWebsite via app-open-website IPC',
  );
});

test('isTrustedMainRendererURL accepts app dist files, startup splash, and configured dev origin only', () => {
  const frontendDir = path.resolve('/tmp/easy-stock-dist/frontend/dist');
  const indexURL = pathToFileURL(path.join(frontendDir, 'index.html')).href;
  const outsideFileURL = pathToFileURL('/etc/passwd').href;

  assert.equal(isTrustedMainRendererURL(indexURL, { frontendDir }), true);
  assert.equal(isTrustedMainRendererURL(outsideFileURL, { frontendDir }), false);
  assert.equal(isTrustedMainRendererURL('data:text/html;charset=utf-8,%3Chtml%3E', { frontendDir }), true);
  assert.equal(isTrustedMainRendererURL('data:text/html;charset=utf-8,%3Chtml%3E', { frontendDir, allowStartupDataURL: false }), false);
  assert.equal(isTrustedMainRendererURL('https://attacker.example/app', { frontendDir, rendererURL: 'http://127.0.0.1:5173' }), false);
  assert.equal(isTrustedMainRendererURL('http://127.0.0.1:5173/index.html', { frontendDir, rendererURL: 'http://127.0.0.1:5173' }), true);
});

test('attachMainWindowGuards denies new windows, blocks external will-navigate, and forwards http(s) to openExternal', () => {
  const frontendDir = path.resolve('/tmp/easy-stock-dist/frontend/dist');
  const indexURL = pathToFileURL(path.join(frontendDir, 'index.html')).href;
  let openHandler;
  const listeners = new Map();
  const openedExternal = [];

  const fakeWindow = {
    webContents: {
      setWindowOpenHandler(fn) {
        openHandler = fn;
      },
      on(event, fn) {
        listeners.set(event, fn);
      },
    },
  };

  attachMainWindowGuards(fakeWindow, {
    frontendDir,
    openExternal: (target) => openedExternal.push(target),
  });

  assert.deepEqual(openHandler({ url: 'https://github.com/jundizhou/easy-stock' }), { action: 'deny' });
  assert.deepEqual(openHandler({ url: 'javascript:alert(1)' }), { action: 'deny' });
  assert.deepEqual(openedExternal, ['https://github.com/jundizhou/easy-stock']);

  let prevented = false;
  listeners.get('will-navigate')({ preventDefault() { prevented = true; } }, 'https://xueqiu.com/u/123');
  assert.equal(prevented, true);
  assert.deepEqual(openedExternal, ['https://github.com/jundizhou/easy-stock', 'https://xueqiu.com/u/123']);

  prevented = false;
  listeners.get('will-navigate')({ preventDefault() { prevented = true; } }, indexURL);
  assert.equal(prevented, false);
});

test('assertTrustedMainSender rejects non-main webContents and untrusted URLs', () => {
  const frontendDir = path.resolve('/tmp/easy-stock-dist/frontend/dist');
  const indexURL = pathToFileURL(path.join(frontendDir, 'index.html')).href;
  const mainWebContents = { getURL: () => indexURL };
  const otherWebContents = { getURL: () => 'https://xueqiu.com/' };
  const mainWindow = { isDestroyed: () => false, webContents: mainWebContents };

  assert.doesNotThrow(() => {
    assertTrustedMainSender({ sender: mainWebContents, senderFrame: { url: indexURL } }, mainWindow, { frontendDir });
  });
  assert.throws(() => {
    assertTrustedMainSender({ sender: otherWebContents, senderFrame: { url: 'https://xueqiu.com/' } }, mainWindow, { frontendDir });
  }, /拒绝非主窗口/);
  assert.throws(() => {
    assertTrustedMainSender({ sender: mainWebContents, senderFrame: { url: 'https://evil.example/' } }, mainWindow, { frontendDir });
  }, /拒绝非受信页面/);
});
