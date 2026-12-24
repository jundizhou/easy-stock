function focusMainWindow(win) {
  if (!win || typeof win.isDestroyed !== 'function' || win.isDestroyed()) return false;
  if (typeof win.isMinimized === 'function' && win.isMinimized()) {
    win.restore?.();
  }
  win.show?.();
  win.focus?.();
  return true;
}

function acquireSingleInstanceLock({ app, getMainWindow, logger }) {
  if (!app || typeof app.requestSingleInstanceLock !== 'function') {
    return true;
  }
  const acquired = app.requestSingleInstanceLock();
  if (!acquired) {
    logger?.event?.('info', 'runtime', 'second instance prevented; exiting');
    app.quit?.();
    return false;
  }
  app.on?.('second-instance', () => {
    logger?.event?.('info', 'runtime', 'second instance detected; focusing existing window');
    focusMainWindow(getMainWindow?.());
  });
  return true;
}

module.exports = {
  acquireSingleInstanceLock,
  focusMainWindow,
};
