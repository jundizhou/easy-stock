const crypto = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const { app, BrowserWindow, dialog, ipcMain, screen, session, shell } = require('electron');
const { autoUpdater } = require('electron-updater');
const {
  BACKEND_HEALTH_TIMEOUT_MS,
  findFreePort,
  resolveBackendCommand,
  startBackend,
  terminateChild,
  waitForHealth,
} = require('./backend-process.cjs');
const {
  LEGACY_TAOGUBA_AUTH_MARKER,
  TAOGUBA_AUTH_MARKER,
  browserSourceLabel,
  isXAuthCookie,
  isXHost,
  partitionForProfile,
  playwrightCookie,
  readBrowserAuthStatus,
  statePathForProfile,
  writeStorageState,
} = require('./browser-auth.cjs');
const { createEastmoneyPush2Bridge } = require('./eastmoney-push2-bridge.cjs');
const { createEastmoneySessionBridge } = require('./eastmoney-session-bridge.cjs');
const { createTaogubaBrowserBridge } = require('./taoguba-browser-bridge.cjs');
const { createXueqiuBrowserBridge } = require('./xueqiu-browser-bridge.cjs');
const { createXBrowserBridge } = require('./x-browser-bridge.cjs');
const { resolveUserDataPath } = require('./user-data.cjs');
const { resolveHermesRuntimeRoot } = require('./hermes-runtime-root.cjs');
const { resolveZsxqCliPath } = require('./zsxq-runtime.cjs');
const { createUpdateBackup, resolveBackupRoot } = require('./data-protection.cjs');
const { UpdateManager } = require('./update-manager.cjs');
const { resolveUpdateFeed } = require('./update-feed.cjs');
const { createRotatingLogger } = require('./runtime-logger.cjs');
const { acquireSingleInstanceLock } = require('./single-instance.cjs');
const { startDesktopWindow } = require('./startup.cjs');
const { assertTrustedMainSender, attachMainWindowGuards } = require('./window-security.cjs');

const OFFICIAL_WEBSITE_URL = 'https://easy-stock.org';

app.setName('easy-stock');
const defaultUserDataPath = app.getPath('userData');
const selectedUserDataPath = resolveUserDataPath({
  appDataPath: app.getPath('appData'),
  currentUserDataPath: defaultUserDataPath,
  configuredPath: process.env.A_STOCK_USER_DATA_DIR,
});
if (selectedUserDataPath !== defaultUserDataPath) {
  app.setPath('userData', selectedUserDataPath);
}

const runtimeLogDirectory = path.resolve(process.env.A_STOCK_LOG_DIR || path.join(app.getPath('userData'), 'logs'));
fs.mkdirSync(runtimeLogDirectory, { recursive: true, mode: 0o700 });
app.setAppLogsPath(runtimeLogDirectory);
const desktopLogger = createRotatingLogger({
  directory: runtimeLogDirectory,
  fileName: 'desktop.log',
  component: 'desktop',
  mirror: console,
});
const rendererLogger = createRotatingLogger({
  directory: runtimeLogDirectory,
  fileName: 'renderer.log',
  component: 'renderer',
  mirror: console,
});

desktopLogger.event('info', 'runtime', `started version=${app.getVersion()} packaged=${app.isPackaged} platform=${process.platform} arch=${process.arch}`);
process.on('uncaughtExceptionMonitor', (error, origin) => desktopLogger.event('error', 'runtime', `uncaught exception origin=${origin}`, error));
process.on('unhandledRejection', (reason) => desktopLogger.event('error', 'runtime', 'unhandled rejection', reason));

let backendProcess;
let mainWindow;
const hasSingleInstanceLock = acquireSingleInstanceLock({
  app,
  getMainWindow: () => mainWindow,
  logger: desktopLogger,
});
let backendConfig;
let xueqiuBrowserBridge;
let xueqiuBrowserBridgeConfig;
let taogubaBrowserBridge;
let taogubaBrowserBridgeConfig;
let xBrowserBridge;
let xBrowserBridgeConfig;
let eastmoneySessionBridge;
let eastmoneySessionBridgeConfig;
let eastmoneyPush2Bridge;
let eastmoneyPush2BridgeConfig;
let updateManager;
let updateCheckTimer;
let runtimeStopping = false;
let runtimeStopPromise;
let shutdownComplete = false;
const reviewLoginWindows = new Map();

function featureLogger(feature) {
  return {
    debug: (...values) => desktopLogger.event('debug', feature, ...values),
    info: (...values) => desktopLogger.event('info', feature, ...values),
    log: (...values) => desktopLogger.event('info', feature, ...values),
    warn: (...values) => desktopLogger.event('warn', feature, ...values),
    error: (...values) => desktopLogger.event('error', feature, ...values),
  };
}

function logChildOutput(feature, level, chunk) {
  const message = String(chunk || '').trim();
  if (message) desktopLogger.event(level, feature, message);
}

function resourcesRoot() {
  return app.isPackaged
    ? path.join(process.resourcesPath, 'resources')
    : path.join(__dirname, 'resources');
}

async function bootBackend() {
	desktopLogger.event('info', 'backend-process', 'starting');
  const port = await findFreePort();
  if (runtimeStopping) return;
  const token = crypto.randomBytes(24).toString('hex');
  const addr = `127.0.0.1:${port}`;
  const backendUrl = `http://${addr}`;
  const developmentBackendDir = path.resolve(__dirname, '..', 'backend');
  const devBinary = path.join(__dirname, 'bin', 'easy-stock-backend');
  const bundledRoot = resourcesRoot();
  const executableName = process.platform === 'win32' ? 'easy-stock-backend.exe' : 'easy-stock-backend';
  const packagedBinary = path.join(bundledRoot, 'backend', executableName);
  const backendDir = app.isPackaged ? path.dirname(packagedBinary) : developmentBackendDir;
  const configuredBinary = process.env.A_STOCK_BACKEND_BIN || '';
  const backendBin = [configuredBinary, app.isPackaged ? packagedBinary : devBinary].find((candidate) => candidate && fs.existsSync(candidate)) || '';
  const command = resolveBackendCommand({
    backendBin,
    backendDir,
    isPackaged: app.isPackaged,
  });

  backendProcess = startBackend({
    ...command,
    addr,
    token,
    extraEnv: buildRuntimeEnv(bundledRoot),
  });
	backendProcess.stdout?.on('data', (chunk) => logChildOutput('backend-process', 'info', chunk));
	backendProcess.stderr?.on('data', (chunk) => logChildOutput('backend-process', 'warn', chunk));
	backendProcess.once('error', (error) => desktopLogger.event('error', 'backend-process', 'process error', error));
	backendProcess.once('exit', (code, signal) => desktopLogger.event(app.isQuitting ? 'info' : 'error', 'backend-process', `process exited code=${code ?? 'none'} signal=${signal || 'none'} quitting=${Boolean(app.isQuitting)}`));

  await waitForHealth(backendUrl, BACKEND_HEALTH_TIMEOUT_MS, backendProcess, {
    onCleanupError: (error) => desktopLogger.event('error', 'backend-process', 'startup timeout cleanup failed', error),
  });
  backendConfig = { backendUrl, token };
	desktopLogger.event('info', 'backend-process', 'ready');
  return backendConfig;
}

async function createWindow() {
	const windowIcon = path.join(__dirname, 'assets', 'easy-stock.png');
	const workArea = (() => {
		try {
			return screen.getPrimaryDisplay()?.workAreaSize || null;
		} catch {
			return null;
		}
	})();
	const defaultWidth = workArea ? Math.min(1360, Math.max(980, workArea.width - 40)) : 1360;
	const defaultHeight = workArea ? Math.min(880, Math.max(680, workArea.height - 40)) : 860;

  const window = new BrowserWindow({
    width: defaultWidth,
    height: defaultHeight,
    minWidth: 980,
    minHeight: 680,
		title: 'easy-stock · AI A股投研工作台 · 仅限个人非商业使用',
		...(fs.existsSync(windowIcon) ? { icon: windowIcon } : {}),
    ...(process.platform === 'win32' ? { titleBarStyle: 'hidden', titleBarOverlay: { color: '#ffffff', symbolColor: '#3a4a5c', height: 40 } } : {}),
    backgroundColor: '#f4f5f7',
    webPreferences: {
      preload: path.join(__dirname, 'preload.cjs'),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
    },
  });
  mainWindow = window;
  attachMainWindowGuards(window, {
    frontendDir: resolveFrontendDistDir(),
    rendererURL: process.env.ELECTRON_RENDERER_URL || '',
    openExternal: (targetURL) => shell.openExternal(targetURL),
  });
  window.on('close', (event) => {
    if (process.platform !== 'win32' || shutdownComplete) return;
    event.preventDefault();
    app.quit();
  });
  window.on('closed', () => { if (mainWindow === window) mainWindow = undefined; });
  if (process.platform === 'win32') {
    window.webContents.on('dom-ready', () => {
      window.webContents.executeJavaScript("document.documentElement.classList.add('desktop-titlebar-overlay')").catch(() => {});
    });
  }
	window.webContents.on('did-fail-load', (_event, errorCode, errorDescription, validatedURL, isMainFrame) => {
		if (isMainFrame) desktopLogger.event('error', 'renderer', `load failed code=${errorCode} description=${errorDescription} path=${safeURLPath(validatedURL)}`);
	});
	window.webContents.on('render-process-gone', (_event, details) => {
		desktopLogger.event('error', 'renderer', `process gone reason=${details.reason} exit_code=${details.exitCode}`);
	});

  await startDesktopWindow({
    window,
    logDirectory: runtimeLogDirectory,
    boot: async () => {
      await Promise.all([
        bootXueqiuBrowserBridge(),
        bootTaogubaBrowserBridge(),
        bootXBrowserBridge(),
        bootEastmoneySessionBridge(),
        bootEastmoneyPush2Bridge(),
      ]);
      if (!window.isDestroyed() && !app.isQuitting && !runtimeStopping) await bootBackend();
    },
    load: async () => {
      const rendererURL = process.env.ELECTRON_RENDERER_URL;
      if (rendererURL) return window.loadURL(rendererURL);
      const frontendPath = path.join(resolveFrontendDistDir(), 'index.html');
      return window.loadFile(frontendPath);
    },
    onError: (error) => desktopLogger.event('error', 'runtime', 'window startup failed', error),
  });
}

function stopRuntime() {
  runtimeStopping = true;
  runtimeStopPromise ||= stopRuntimeOnce();
  return runtimeStopPromise;
}

async function stopRuntimeOnce() {
  const loginSessions = [...reviewLoginWindows.values()]
    .filter((entry) => !entry.window.isDestroyed())
    .map((entry) => entry.window.webContents.session);
  await Promise.all([
    session.defaultSession?.flushStorageData(),
    ...loginSessions.map((persistentSession) => persistentSession.flushStorageData()),
  ].filter(Boolean));
  for (const entry of reviewLoginWindows.values()) {
    if (!entry.window.isDestroyed()) entry.window.destroy();
  }
  reviewLoginWindows.clear();
  for (const win of BrowserWindow.getAllWindows()) {
    if (win !== mainWindow && !win.isDestroyed()) win.destroy();
  }
  const results = await Promise.allSettled([
    xueqiuBrowserBridge?.close(),
    taogubaBrowserBridge?.close(),
    xBrowserBridge?.close(),
    eastmoneySessionBridge?.close(),
    eastmoneyPush2Bridge?.close(),
    terminateChild(backendProcess),
  ].filter(Boolean));
  xueqiuBrowserBridge = undefined;
  xueqiuBrowserBridgeConfig = undefined;
  taogubaBrowserBridge = undefined;
  taogubaBrowserBridgeConfig = undefined;
  xBrowserBridge = undefined;
  xBrowserBridgeConfig = undefined;
  eastmoneySessionBridge = undefined;
  eastmoneySessionBridgeConfig = undefined;
  eastmoneyPush2Bridge = undefined;
  eastmoneyPush2BridgeConfig = undefined;
  backendProcess = undefined;
  backendConfig = undefined;
  const firstFailure = results.find((entry) => entry.status === 'rejected');
  if (firstFailure) throw firstFailure.reason;
}

function initializeUpdateManager() {
  const enabled = app.isPackaged && ['darwin', 'win32'].includes(process.platform);
  if (enabled) {
    autoUpdater.setFeedURL(resolveUpdateFeed());
  }
  updateManager = new UpdateManager({
    updater: autoUpdater,
    enabled,
    currentVersion: app.getVersion(),
    platform: process.platform,
    canInstallAutomatically: process.platform === 'win32',
    stopRuntime,
    createBackup: ({ fromVersion, toVersion }) => createUpdateBackup({
      userDataPath: app.getPath('userData'),
      backupRoot: resolveBackupRoot(app.getPath('userData')),
      fromVersion,
      toVersion,
    }),
		logger: featureLogger('updater'),
  });
  updateManager.on('status', (status) => {
    for (const window of BrowserWindow.getAllWindows()) {
      if (!window.isDestroyed()) window.webContents.send('app-update-status-changed', status);
    }
  });
  if (enabled) {
    void updateManager.checkForUpdates().catch(() => {});
    updateCheckTimer = setInterval(() => void updateManager.checkForUpdates().catch(() => {}), 12 * 60 * 60 * 1000);
    updateCheckTimer.unref?.();
  }
}

function buildRuntimeEnv(resourcesRoot) {
  const userData = app.getPath('userData');
  const hermesHome = process.env.A_STOCK_HERMES_HOME || path.join(userData, 'hermes-home');
  const hermesWorkDir = process.env.A_STOCK_HERMES_WORKDIR || path.join(userData, 'hermes-workspace');
  const browserStateDir = process.env.A_STOCK_BROWSER_STATE_DIR || path.join(userData, 'browser-auth');
  const bundledRuntime = path.join(resourcesRoot, 'hermes-runtime');
  const packagedBrowserWrapperDir = path.join(resourcesRoot, 'agent-browser');
  const developmentBrowserWrapperDir = path.join(__dirname, 'scripts', 'browser-bin');
  // Generated package resources can outlive source changes during development.
  const browserWrapperDir = app.isPackaged ? packagedBrowserWrapperDir : developmentBrowserWrapperDir;
  const packagedBrowserReal = path.join(packagedBrowserWrapperDir, process.platform === 'win32' ? 'agent-browser-real.exe' : 'agent-browser-real');
  const developmentBrowserReal = path.resolve(__dirname, '..', 'node_modules', 'agent-browser', 'bin', agentBrowserBinaryName());
  const browserReal = app.isPackaged ? packagedBrowserReal : developmentBrowserReal;
  const hermesRuntimeRoot = resolveHermesRuntimeRoot({
    configuredRoot: process.env.A_STOCK_HERMES_RUNTIME_ROOT,
    bundledRoot: resourcesRoot,
    projectRoot: path.resolve(__dirname, '..'),
  });
  const zsxqCliPath = resolveZsxqCliPath({ resourcesRoot, isPackaged: app.isPackaged });
  fs.mkdirSync(hermesHome, { recursive: true });
  fs.mkdirSync(hermesWorkDir, { recursive: true });
  fs.mkdirSync(browserStateDir, { recursive: true, mode: 0o700 });
  return {
		// Runtime resources are sealed by macOS signing and may be read-only.
		PYTHONDONTWRITEBYTECODE: '1',
		A_STOCK_LOG_DIR: runtimeLogDirectory,
		A_STOCK_APP_VERSION: app.getVersion(),
    A_STOCK_SETTINGS_PATH: path.join(userData, 'settings.json'),
    A_STOCK_REVIEW_DB: path.join(userData, 'reviews.db'),
    A_STOCK_PORTFOLIO_DB: path.join(userData, 'portfolio-inspections.db'),
    A_STOCK_MARKET_EMOTION_DB: path.join(userData, 'market-emotion.db'),
    A_STOCK_THEME_RADAR_DB: path.join(userData, 'theme-radar.db'),
    A_STOCK_MASTERY_CACHE: path.join(userData, 'trading-mastery'),
    A_STOCK_CODEX_RUNTIME_ROOT: app.isPackaged ? path.join(resourcesRoot, 'codex-runtime') : process.env.A_STOCK_CODEX_RUNTIME_ROOT || path.join(__dirname, 'resources', 'codex-runtime'),
    A_STOCK_CODEX_HOME: path.join(userData, 'codex-home'),
    A_STOCK_HERMES_HOME: hermesHome,
    A_STOCK_HERMES_WORKDIR: hermesWorkDir,
    A_STOCK_HERMES_RUNTIME_ROOT: hermesRuntimeRoot,
    A_STOCK_BROWSER_STATE_DIR: browserStateDir,
    ...(zsxqCliPath ? { A_STOCK_ZSXQ_CLI: zsxqCliPath } : {}),
    ...(xueqiuBrowserBridgeConfig ? {
      A_STOCK_BROWSER_BRIDGE_URL: xueqiuBrowserBridgeConfig.baseURL,
      A_STOCK_BROWSER_BRIDGE_TOKEN: xueqiuBrowserBridgeConfig.token,
    } : {}),
    ...(taogubaBrowserBridgeConfig ? {
      A_STOCK_TAOGUBA_BROWSER_BRIDGE_URL: taogubaBrowserBridgeConfig.baseURL,
      A_STOCK_TAOGUBA_BROWSER_BRIDGE_TOKEN: taogubaBrowserBridgeConfig.token,
    } : {}),
    ...(xBrowserBridgeConfig ? {
      A_STOCK_X_BROWSER_BRIDGE_URL: xBrowserBridgeConfig.baseURL,
      A_STOCK_X_BROWSER_BRIDGE_TOKEN: xBrowserBridgeConfig.token,
    } : {}),
    ...(eastmoneySessionBridgeConfig ? {
      A_STOCK_EASTMONEY_SESSION_BRIDGE_URL: eastmoneySessionBridgeConfig.baseURL,
      A_STOCK_EASTMONEY_SESSION_BRIDGE_TOKEN: eastmoneySessionBridgeConfig.token,
    } : {}),
    ...(eastmoneyPush2BridgeConfig ? {
      A_STOCK_EASTMONEY_PUSH2_BRIDGE_URL: eastmoneyPush2BridgeConfig.baseURL,
      A_STOCK_EASTMONEY_PUSH2_BRIDGE_TOKEN: eastmoneyPush2BridgeConfig.token,
    } : {}),
    A_STOCK_AGENT_BROWSER_WRAPPER_DIR: browserWrapperDir,
    A_STOCK_AGENT_BROWSER_REAL: browserReal,
    ...(process.env.A_STOCK_HERMES_PYTHON ? { A_STOCK_HERMES_PYTHON: process.env.A_STOCK_HERMES_PYTHON } : {}),
  };
}

async function bootXueqiuBrowserBridge() {
  if (xueqiuBrowserBridgeConfig) return xueqiuBrowserBridgeConfig;
	xueqiuBrowserBridge = createXueqiuBrowserBridge({
    BrowserWindow,
    partitionForProfile: (profileId) => partitionForProfile('xueqiu', profileId),
		logger: featureLogger('xueqiu-bridge'),
  });
  xueqiuBrowserBridgeConfig = await xueqiuBrowserBridge.start();
  return xueqiuBrowserBridgeConfig;
}

async function bootTaogubaBrowserBridge() {
  if (taogubaBrowserBridgeConfig) return taogubaBrowserBridgeConfig;
	taogubaBrowserBridge = createTaogubaBrowserBridge({
    BrowserWindow,
    partitionForProfile: (profileId) => partitionForProfile('taoguba', profileId),
		logger: featureLogger('taoguba-bridge'),
  });
  taogubaBrowserBridgeConfig = await taogubaBrowserBridge.start();
  return taogubaBrowserBridgeConfig;
}

async function bootXBrowserBridge() {
  if (xBrowserBridgeConfig) return xBrowserBridgeConfig;
  xBrowserBridge = createXBrowserBridge({
    BrowserWindow,
    partitionForProfile: (profileId) => partitionForProfile('x', profileId),
    logger: featureLogger('x-bridge'),
  });
  xBrowserBridgeConfig = await xBrowserBridge.start();
  return xBrowserBridgeConfig;
}

async function bootEastmoneySessionBridge() {
  if (eastmoneySessionBridgeConfig) return eastmoneySessionBridgeConfig;
  eastmoneySessionBridge = createEastmoneySessionBridge({
    BrowserWindow,
    logger: featureLogger('eastmoney-session-bridge'),
  });
  eastmoneySessionBridgeConfig = await eastmoneySessionBridge.start();
  return eastmoneySessionBridgeConfig;
}

// bootEastmoneyPush2Bridge 让后端把 push2 报价请求转给 Chromium 网络栈。
//
// push2 对非浏览器客户端有指纹门禁（Go 直接被断连），这里复用默认 session：
// 会话桥接取得的 nid18 就在同一份 Cookie 里，net 请求会自动带上。
async function bootEastmoneyPush2Bridge() {
  if (eastmoneyPush2BridgeConfig) return eastmoneyPush2BridgeConfig;
  eastmoneyPush2Bridge = createEastmoneyPush2Bridge({
    session: session.defaultSession,
    logger: featureLogger('eastmoney-push2-bridge'),
  });
  eastmoneyPush2BridgeConfig = await eastmoneyPush2Bridge.start();
  return eastmoneyPush2BridgeConfig;
}

function agentBrowserBinaryName() {
  if (process.platform === 'win32') return 'agent-browser-win32-x64.exe';
  return `agent-browser-${process.platform}-${process.arch}`;
}

function resolveFrontendDistDir() {
  return app.isPackaged
    ? path.join(process.resourcesPath, 'resources', 'frontend', 'dist')
    : path.resolve(__dirname, '..', 'frontend', 'dist');
}

function verifyMainWindowIPC(event, allowStartupDataURL = false) {
  assertTrustedMainSender(event, mainWindow, {
    frontendDir: resolveFrontendDistDir(),
    rendererURL: process.env.ELECTRON_RENDERER_URL || '',
    allowStartupDataURL,
  });
}

ipcMain.handle('backend-config', (event) => {
  verifyMainWindowIPC(event);
  return backendConfig;
});
ipcMain.handle('window-titlebar-theme', (event, dark) => {
  verifyMainWindowIPC(event, true);
  const win = BrowserWindow.fromWebContents(event.sender);
  if (!win || process.platform !== 'win32') return false;
  win.setTitleBarOverlay({ color: dark ? '#151719' : '#ffffff', symbolColor: dark ? '#e6edf5' : '#3a4a5c', height: 40 });
  return true;
});
ipcMain.handle('runtime-log-status', (event) => {
	verifyMainWindowIPC(event, true);
	return {
		available: true,
		directory: runtimeLogDirectory,
		max_file_mb: 5,
		backup_files: 5,
	};
});
ipcMain.handle('runtime-open-logs', async (event) => {
	verifyMainWindowIPC(event, true);
	fs.mkdirSync(runtimeLogDirectory, { recursive: true, mode: 0o700 });
	const error = await shell.openPath(runtimeLogDirectory);
	if (error) throw new Error(error);
	desktopLogger.event('info', 'runtime', 'opened log directory');
});
ipcMain.handle('runtime-log', (event, entry = {}) => {
	verifyMainWindowIPC(event, true);
	const value = entry && typeof entry === 'object' ? entry : {};
	const level = ['debug', 'info', 'warn', 'error'].includes(value.level) ? value.level : 'info';
	const feature = String(value.feature || 'renderer').replace(/[^a-zA-Z0-9._-]/g, '').slice(0, 80) || 'renderer';
	const message = String(value.message || '').slice(0, 16 * 1024);
	rendererLogger.event(level, feature, message);
	return true;
});
ipcMain.handle('browser-auth-status', (event, profileId, source = 'xueqiu') => {
  verifyMainWindowIPC(event);
  return browserAuthStatus(source, profileId);
});
ipcMain.handle('open-review-source-login', (event, source, profileId, homepageURL) => {
  verifyMainWindowIPC(event);
  return openReviewSourceLogin(source, profileId, homepageURL);
});
ipcMain.handle('open-xueqiu-login', (event, profileId, homepageURL) => {
  verifyMainWindowIPC(event);
  return openReviewSourceLogin('xueqiu', profileId, homepageURL);
});
ipcMain.handle('review-browser-login-complete', (event) => {
  const window = BrowserWindow.fromWebContents(event.sender);
  const entry = [...reviewLoginWindows.values()].find((item) => item.window === window);
  if (!entry) throw new Error('登录窗口已失效');
  return entry.complete();
});
ipcMain.handle('app-update-status', (event) => {
  verifyMainWindowIPC(event);
  return updateManager?.getStatus() || {
    state: 'disabled', supported: false, currentVersion: app.getVersion(), progress: 0, message: '自动更新尚未初始化',
  };
});
ipcMain.handle('app-update-check', (event) => {
  verifyMainWindowIPC(event);
  return updateManager.checkForUpdates();
});
ipcMain.handle('app-update-download', (event) => {
  verifyMainWindowIPC(event);
  return updateManager.downloadUpdate();
});
ipcMain.handle('app-update-install', (event) => {
  verifyMainWindowIPC(event);
  return updateManager.installUpdate();
});
ipcMain.handle('app-update-open-release', (event) => {
  verifyMainWindowIPC(event);
  return shell.openExternal(`https://github.com/jundizhou/easy-stock/releases/tag/v${updateManager?.getStatus().latestVersion || app.getVersion()}`);
});
ipcMain.handle('app-open-website', (event) => {
  verifyMainWindowIPC(event, true);
  return shell.openExternal(OFFICIAL_WEBSITE_URL);
});
ipcMain.handle('app-update-open-backups', async (event) => {
  verifyMainWindowIPC(event);
  const backupRoot = resolveBackupRoot(app.getPath('userData'));
  fs.mkdirSync(backupRoot, { recursive: true, mode: 0o700 });
  const error = await shell.openPath(backupRoot);
  if (error) throw new Error(error);
});

function browserAuthRoot() {
  return process.env.A_STOCK_BROWSER_STATE_DIR || path.join(app.getPath('userData'), 'browser-auth');
}

function browserAuthStatus(source, profileId) {
  const normalized = reviewBrowserSource(source);
  return readBrowserAuthStatus(statePathForProfile(browserAuthRoot(), profileId, normalized), normalized);
}

async function exportReviewStorageState(source, profileId, window) {
  const normalized = reviewBrowserSource(source);
  const partition = partitionForProfile(normalized, profileId);
  const partitionSession = session.fromPartition(partition);
  const cookies = (await partitionSession.cookies.get({})).filter((cookie) => isReviewSourceHost(cookie.domain, normalized));
  if (normalized === 'x') {
    // Electron owns the actual session. Go only needs a local login status marker.
    const markers = cookies.filter((cookie) => isXAuthCookie(cookie) && cookie.value)
      .map((cookie) => ({ ...playwrightCookie(cookie), value: '1' }));
    writeStorageState(statePathForProfile(browserAuthRoot(), profileId, normalized), { cookies: markers });
    return browserAuthStatus(normalized, profileId);
  }
  let origins = [];
  if (window && !window.isDestroyed() && !window.webContents.isDestroyed()) {
    try {
      const originState = await window.webContents.executeJavaScript(`(() => {
        const hostname = location.hostname.toLowerCase();
        const source = ${JSON.stringify(normalized)};
        const allowed = source === 'xueqiu'
          ? hostname === 'xueqiu.com' || hostname.endsWith('.xueqiu.com')
          : hostname === 'tgb.cn' || hostname.endsWith('.tgb.cn') || hostname === 'taoguba.com.cn' || hostname.endsWith('.taoguba.com.cn');
        if (!allowed) return null;
        const loginUserID = String(globalThis.loginUserID || '').trim();
        const loginUserName = String(globalThis.loginUserName || '').trim();
        const bodyText = String(document.body?.innerText || '');
        let storage = [];
        try {
          storage = Object.keys(localStorage).map((name) => ({ name, value: localStorage.getItem(name) || '' }));
        } catch {
          storage = [];
        }
        return {
          origin: location.origin,
          localStorage: storage,
          authenticated: source === 'taoguba' && ((loginUserID && loginUserID !== '0') || Boolean(loginUserName) || (/退出登录|退出账号/.test(bodyText) && !/登录\\s*\\/\\s*注册/.test(bodyText))),
        };
      })()`, true);
      if (originState?.origin) {
        const localStorage = (Array.isArray(originState.localStorage) ? originState.localStorage : [])
          .filter((item) => item?.name !== TAOGUBA_AUTH_MARKER && item?.name !== LEGACY_TAOGUBA_AUTH_MARKER);
        if (normalized === 'taoguba' && originState.authenticated) {
          localStorage.push({ name: TAOGUBA_AUTH_MARKER, value: '1' });
        }
        if (localStorage.length) origins = [{ origin: originState.origin, localStorage }];
      }
    } catch (error) {
		desktopLogger.event('warn', `${normalized}-login`, 'export localStorage failed', error);
    }
  }
  writeStorageState(statePathForProfile(browserAuthRoot(), profileId, normalized), {
    cookies: cookies.map(playwrightCookie),
    origins,
  });
  return browserAuthStatus(normalized, profileId);
}

function validReviewSourceURL(source, value) {
  const normalized = reviewBrowserSource(source);
  const fallback = { x: 'https://x.com/i/flow/login', taoguba: 'https://www.tgb.cn/', xueqiu: 'https://xueqiu.com/' }[normalized];
  if (normalized === 'x') return fallback;
  try {
    const parsed = new URL(String(value || fallback));
    if (parsed.protocol === 'https:' && isReviewSourceHost(parsed.hostname, normalized)) {
      return parsed.toString();
    }
  } catch {
    // Fall through to the known-safe login URL.
  }
  return fallback;
}

function openReviewSourceLogin(source, profileId, homepageURL) {
  const normalized = reviewBrowserSource(source);
  const label = browserSourceLabel(normalized);
  const key = String(profileId || '').trim();
  if (!key) throw new Error(`${label}配置 ID 不能为空`);
  const windowKey = `${normalized}:${key}`;
  const existing = reviewLoginWindows.get(windowKey);
  if (existing && !existing.window.isDestroyed()) {
    existing.window.show();
    existing.window.focus();
    return existing.done;
  }

  const loginWindow = new BrowserWindow({
    width: 1120,
    height: 800,
    minWidth: 900,
    minHeight: 640,
    title: `${label}登录 · easy-stock`,
    backgroundColor: '#ffffff',
    autoHideMenuBar: true,
    webPreferences: {
      partition: partitionForProfile(normalized, key),
      preload: path.join(__dirname, 'review-login-preload.cjs'),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
    },
  });

  let closing = false;
  let finalizing = null;
  let resolveDone;
  const done = new Promise((resolve) => { resolveDone = resolve; });
  const cookieStore = loginWindow.webContents.session.cookies;
  let exportTimer;
  const scheduleExport = () => {
    clearTimeout(exportTimer);
    exportTimer = setTimeout(() => {
		void exportReviewStorageState(normalized, key, loginWindow).catch((error) => desktopLogger.event('warn', `${normalized}-login`, 'save auth failed', error));
    }, 700);
  };
  const cookieListener = () => scheduleExport();
  const complete = (forceClose = false) => {
    if (finalizing) return finalizing;
    finalizing = exportReviewStorageState(normalized, key, loginWindow)
      .catch((error) => ({ configured: false, message: `保存${label}登录态失败：${error.message}` }))
      .then((status) => {
        if (forceClose || status.configured) {
          closing = true;
          resolveDone(status);
          loginWindow.destroy();
        }
        return status;
      })
      .finally(() => {
        if (!closing) finalizing = null;
      });
    return finalizing;
  };
  reviewLoginWindows.set(windowKey, { window: loginWindow, done, complete: () => complete(false) });
  cookieStore.on('changed', cookieListener);
  loginWindow.webContents.on('did-finish-load', scheduleExport);
  loginWindow.on('close', (event) => {
    if (closing) return;
    event.preventDefault();
    clearTimeout(exportTimer);
    void complete(true);
  });
  loginWindow.on('closed', () => {
    clearTimeout(exportTimer);
    cookieStore.removeListener('changed', cookieListener);
    reviewLoginWindows.delete(windowKey);
  });
  void loginWindow.loadURL(validReviewSourceURL(normalized, homepageURL)).catch((error) => {
		desktopLogger.event('warn', `${normalized}-login`, 'open login page failed', error);
  });
  return done;
}

function reviewBrowserSource(source) {
  const normalized = String(source || '').trim().toLowerCase();
  if (normalized !== 'xueqiu' && normalized !== 'taoguba' && normalized !== 'x') throw new Error('不支持的浏览器登录平台');
  return normalized;
}

function isReviewSourceHost(value, source) {
  const hostname = String(value || '').replace(/^\./, '').toLowerCase();
  if (source === 'x') return isXHost(hostname);
  if (source === 'xueqiu') return hostname === 'xueqiu.com' || hostname.endsWith('.xueqiu.com');
  return hostname === 'tgb.cn' || hostname.endsWith('.tgb.cn') || hostname === 'taoguba.com.cn' || hostname.endsWith('.taoguba.com.cn');
}

function safeURLPath(value) {
	try {
		return new URL(value).pathname;
	} catch {
		return '';
	}
}

if (hasSingleInstanceLock) {
  app.whenReady().then(() => {
    desktopLogger.event('info', 'runtime', 'electron ready');
    const dockIcon = path.join(__dirname, 'assets', 'easy-stock.png');
    if (process.platform === 'darwin' && app.dock && fs.existsSync(dockIcon)) app.dock.setIcon(dockIcon);
    try {
      initializeUpdateManager();
    } catch (error) {
      desktopLogger.event('error', 'updater', 'initialization failed', error);
      updateManager = new UpdateManager({
        updater: autoUpdater,
        enabled: false,
        currentVersion: app.getVersion(),
        platform: process.platform,
        canInstallAutomatically: process.platform === 'win32',
        logger: featureLogger('updater'),
      });
    }
    createWindow().catch((error) => {
      desktopLogger.event('error', 'runtime', 'window startup failed', error);
      dialog.showErrorBox('easy-stock 启动失败', `无法打开应用窗口，请检查日志目录：${runtimeLogDirectory}\n${error.message || String(error)}`);
      app.quit();
    });
  });
}

app.on('before-quit', (event) => {
  if (!hasSingleInstanceLock || shutdownComplete) return;
  event.preventDefault();
  if (app.isQuitting) return;
	desktopLogger.event('info', 'runtime', 'stopping');
  app.isQuitting = true;
  clearInterval(updateCheckTimer);
  const deadline = setTimeout(() => {
    desktopLogger.event('error', 'runtime', 'shutdown deadline exceeded');
    app.exit(1);
  }, 15000);
  void stopRuntime()
    .then(() => desktopLogger.event('info', 'runtime', 'all local services stopped'))
    .catch((error) => desktopLogger.event('error', 'runtime', 'shutdown failed', error))
    .finally(() => {
      clearTimeout(deadline);
      shutdownComplete = true;
      app.quit();
    });
});

app.on('window-all-closed', () => {
  app.quit();
});
