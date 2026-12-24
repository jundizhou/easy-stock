const assert = require('node:assert/strict');
const { EventEmitter } = require('node:events');
const http = require('node:http');
const test = require('node:test');

const { acquireSingleInstanceLock, focusMainWindow } = require('../single-instance.cjs');
const { createEastmoneyPush2Bridge } = require('../eastmoney-push2-bridge.cjs');
const { createEastmoneySessionBridge } = require('../eastmoney-session-bridge.cjs');
const { createReviewBrowserBridge } = require('../review-browser-bridge.cjs');
const { createXueqiuBrowserBridge } = require('../xueqiu-browser-bridge.cjs');

test('acquireSingleInstanceLock quits immediately when lock is denied', () => {
  let quitCalls = 0;
  let listenerRegistered = false;
  const app = {
    requestSingleInstanceLock: () => false,
    quit: () => { quitCalls += 1; },
    on: () => { listenerRegistered = true; },
  };
  const acquired = acquireSingleInstanceLock({ app, getMainWindow: () => undefined });
  assert.equal(acquired, false);
  assert.equal(quitCalls, 1);
  assert.equal(listenerRegistered, false);
});

test('acquireSingleInstanceLock focuses and restores existing window on second-instance', () => {
  const app = Object.assign(new EventEmitter(), {
    requestSingleInstanceLock: () => true,
    quit: () => assert.fail('primary instance must not quit'),
  });
  const calls = [];
  const win = {
    isDestroyed: () => false,
    isMinimized: () => true,
    restore: () => calls.push('restore'),
    show: () => calls.push('show'),
    focus: () => calls.push('focus'),
  };
  const acquired = acquireSingleInstanceLock({ app, getMainWindow: () => win });
  assert.equal(acquired, true);
  app.emit('second-instance');
  assert.deepEqual(calls, ['restore', 'show', 'focus']);
});

test('focusMainWindow safely ignores destroyed or missing windows', () => {
  assert.equal(focusMainWindow(undefined), false);
  assert.equal(focusMainWindow({ isDestroyed: () => true }), false);
});

async function assertFastCloseWithKeepAlive(bridge) {
  const { baseURL, token } = await bridge.start();
  const agent = new http.Agent({ keepAlive: true, keepAliveMsecs: 30_000 });
  try {
    // Open a persistent HTTP/1.1 keep-alive connection against /health.
    await new Promise((resolve, reject) => {
      const req = http.get(
        `${baseURL}/health`,
        { agent, headers: { 'X-A-Stock-Browser-Token': token, Connection: 'keep-alive' } },
        (res) => {
          res.resume();
          res.once('end', resolve);
        },
      );
      req.once('error', reject);
    });
    const started = Date.now();
    await Promise.race([
      bridge.close(),
      new Promise((_, reject) => setTimeout(() => reject(new Error('bridge close stalled on keep-alive connection')), 1000)),
    ]);
    assert.ok(Date.now() - started < 1000);
  } finally {
    agent.destroy();
    await bridge.close();
  }
}

test('local HTTP bridges close promptly even with active keep-alive sockets', async () => {
  await assertFastCloseWithKeepAlive(createEastmoneyPush2Bridge({ fetchImpl: async () => new Response('{}') }));
  await assertFastCloseWithKeepAlive(createEastmoneySessionBridge({ acquire: async () => ({ cookie: 'nid18=1', expiresAt: Date.now() + 60_000 }) }));
  await assertFastCloseWithKeepAlive(createReviewBrowserBridge({ source: 'taoguba', label: '淘股吧', validateURL: (u) => u, collect: async () => ({ posts: [] }) }));
  await assertFastCloseWithKeepAlive(createXueqiuBrowserBridge({ collector: async () => ({ posts: [] }) }));
});
