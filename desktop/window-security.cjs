const path = require('node:path');
const { pathToFileURL } = require('node:url');

function normalizeOrigin(rawURL) {
  try {
    const parsed = new URL(String(rawURL || '').trim());
    if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return '';
    return parsed.origin.toLowerCase();
  } catch {
    return '';
  }
}

function isExternalWebURL(rawURL) {
  try {
    const parsed = new URL(String(rawURL || '').trim());
    return parsed.protocol === 'http:' || parsed.protocol === 'https:';
  } catch {
    return false;
  }
}

function isTrustedMainRendererURL(rawURL, options = {}) {
  const value = String(rawURL || '').trim();
  if (!value) return false;
  if (options.allowStartupDataURL !== false && value.startsWith('data:text/html;charset=utf-8,')) {
    return true;
  }
  const devOrigin = normalizeOrigin(options.rendererURL);
  if (devOrigin && normalizeOrigin(value) === devOrigin) {
    return true;
  }
  try {
    const parsed = new URL(value);
    if (parsed.protocol !== 'file:') return false;
    if (!options.frontendDir) return true;
    const baseHref = pathToFileURL(path.resolve(options.frontendDir) + path.sep).href.toLowerCase();
    return parsed.href.toLowerCase().startsWith(baseHref);
  } catch {
    return false;
  }
}

function attachMainWindowGuards(window, options = {}) {
  const openExternal = typeof options.openExternal === 'function' ? options.openExternal : null;
  window.webContents.setWindowOpenHandler(({ url }) => {
    if (isExternalWebURL(url) && openExternal) {
      Promise.resolve(openExternal(url)).catch(() => {});
    }
    return { action: 'deny' };
  });
  window.webContents.on('will-navigate', (event, targetURL) => {
    if (isTrustedMainRendererURL(targetURL, { ...options, allowStartupDataURL: false })) {
      return;
    }
    event.preventDefault();
    if (isExternalWebURL(targetURL) && openExternal) {
      Promise.resolve(openExternal(targetURL)).catch(() => {});
    }
  });
}

function assertTrustedMainSender(event, mainWindow, options = {}) {
  if (!mainWindow || mainWindow.isDestroyed?.() || !event || event.sender !== mainWindow.webContents) {
    throw new Error('拒绝非主窗口的 IPC 调用');
  }
  const currentURL = String(event.senderFrame?.url || event.sender?.getURL?.() || '').trim();
  if (currentURL && !isTrustedMainRendererURL(currentURL, options)) {
    throw new Error('拒绝非受信页面的 IPC 调用');
  }
}

module.exports = {
  assertTrustedMainSender,
  attachMainWindowGuards,
  isExternalWebURL,
  isTrustedMainRendererURL,
};
