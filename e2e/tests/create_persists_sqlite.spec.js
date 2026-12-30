const { test, expect } = require('@playwright/test');
const { AxeBuilder } = require('@axe-core/playwright');
const childProcess = require('node:child_process');
const fs = require('node:fs');
const net = require('node:net');
const os = require('node:os');
const path = require('node:path');

const repoRoot = path.resolve(__dirname, '../..');

const POLL_INTERVAL_MS = 250;
// In CI we want to fail fast if the server can't start.
const HEALTH_CHECK_TIMEOUT_MS = process.env.CI ? 30_000 : 120_000;
// Max time to wait for SQLite writes to become visible across connections; 10s is a
// generous upper bound chosen to keep e2e tests stable even on slow CI runners.
const DB_WRITE_PROPAGATION_TIMEOUT_MS = 10_000;

const SHORT_CODE_RE = /^[A-Za-z0-9_-]+$/;

function assertSafeShortCode(shortCode) {
  if (!SHORT_CODE_RE.test(shortCode)) {
    throw new Error('Invalid short code extracted from short URL');
  }
}

function execFileSyncQuiet(cmd, args, options) {
  return childProcess.execFileSync(cmd, args, {
    stdio: ['ignore', 'pipe', 'pipe'],
    ...options,
  });
}

function sleep(ms) {
  return new Promise((r) => setTimeout(r, ms));
}

function waitForExit(proc) {
  return new Promise((resolve) => proc.once('exit', resolve));
}

async function getFreePort() {
  return await new Promise((resolve, reject) => {
    const server = net.createServer();
    server.unref();
    server.on('error', reject);
    server.listen(0, '127.0.0.1', () => {
      const address = server.address();
      server.close(() => resolve(address.port));
    });
  });
}

async function waitForHealthy(baseURL, timeoutMs, proc) {
  const deadline = Date.now() + timeoutMs;
  let logged = false;
  /** @type {unknown} */
  let lastErr;

  // Node 18+ has global fetch.
  while (Date.now() < deadline) {
    if (proc && proc.exitCode != null) {
      throw new Error(`server process exited early (exitCode=${proc.exitCode})`);
    }

    try {
      const res = await fetch(`${baseURL}/ready`);
      if (res.ok) return;
    } catch (err) {
      lastErr = err;
      if (!logged) {
        // Log once to aid debugging, but keep retrying until timeout.
        console.error('Readiness check request failed:', err?.name, err?.message);
        logged = true;
      }
    }

    await sleep(POLL_INTERVAL_MS);
  }

  throw new Error(`Timed out waiting for ${baseURL}/ready (lastErr=${lastErr})`);
}

const SQLITE_NO_ROW = '__NO_ROW__';

function sqliteGetOriginalURL(dbPath, shortCode) {
  assertSafeShortCode(shortCode);
  const out = execFileSyncQuiet(
    'sqlite3',
    [
      '-readonly',
      dbPath,
      '-cmd',
      '.parameter init',
      '-cmd',
      // Safe: shortCode is validated against SHORT_CODE_RE (alnum/_/- only).
      `.parameter set @short_code '${shortCode}'`,
      `SELECT CASE WHEN EXISTS(SELECT 1 FROM urls WHERE short_code=@short_code)
        THEN (SELECT original_url FROM urls WHERE short_code=@short_code LIMIT 1)
        ELSE '${SQLITE_NO_ROW}'
      END;`,
    ],
    { encoding: 'utf8' },
  );
  return out.trimEnd();
}

test.describe('UI E2E: /create persists to SQLite (go server)', () => {
  test.describe.configure({ mode: 'serial' });

  /** @type {{ serverProc: any, serverLogs: string, dataDir: string, hostPort: number, authToken: string }} */
  const ctx = {
    serverProc: null,
    serverLogs: '',
    dataDir: '',
    hostPort: 0,
    authToken: 'e2e-token',
  };

  test.beforeEach(async () => {
    ctx.serverLogs = "";
    ctx.hostPort = await getFreePort();

    const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), 'mjrwtf-e2e-'));
    ctx.dataDir = path.join(tmpDir, 'data');
    fs.mkdirSync(ctx.dataDir, { recursive: true });

    const dbPath = path.join(ctx.dataDir, 'database.db');
    const baseURL = `http://127.0.0.1:${ctx.hostPort}`;

    const env = {
      ...process.env,
      DATABASE_URL: dbPath,
      AUTH_TOKENS: ctx.authToken,
      // The fixture seeds statuses after startup. Do not probe live destinations.
      URL_STATUS_CHECKER_ENABLED: 'true',
      URL_STATUS_CHECKER_POLL_INTERVAL: '24h',
      SERVER_PORT: String(ctx.hostPort),
      BASE_URL: 'https://sho.rt/',
    };

    // Ensure schema exists.
    const migrateBin = path.join(repoRoot, 'bin', 'migrate');
    const migrateArgs = ['-url', dbPath, 'up'];
    if (fs.existsSync(migrateBin)) {
      execFileSyncQuiet(migrateBin, migrateArgs, { cwd: repoRoot, env });
    } else {
      execFileSyncQuiet('go', ['run', './cmd/migrate', ...migrateArgs], { cwd: repoRoot, env });
    }

    // Start server.
    // Spawn the binary itself so teardown signals reach the server, even on a clean checkout.
    let serverBin = path.join(repoRoot, 'bin', 'server');
    if (!fs.existsSync(serverBin)) {
      serverBin = path.join(tmpDir, 'server');
      execFileSyncQuiet('go', ['build', '-o', serverBin, './cmd/server'], { cwd: repoRoot, env });
    }
    ctx.serverProc = childProcess.spawn(serverBin, [], { cwd: repoRoot, env });

    ctx.serverProc.stdout.on('data', (d) => (ctx.serverLogs += d.toString()));
    ctx.serverProc.stderr.on('data', (d) => (ctx.serverLogs += d.toString()));

    try {
      await waitForHealthy(baseURL, HEALTH_CHECK_TIMEOUT_MS, ctx.serverProc);
    } catch (err) {
      if (ctx.serverLogs) {
        console.error('server logs (tail):\n%s', ctx.serverLogs.slice(-4000));
      }
      throw err;
    }
  });

  test.afterEach(async () => {
    try {
      if (ctx.serverProc && ctx.serverProc.exitCode == null) {
        ctx.serverProc.kill('SIGTERM');
        const termResult = await Promise.race([
          waitForExit(ctx.serverProc).then(() => 'exit'),
          sleep(5000).then(() => 'timeout'),
        ]);
        if (termResult === 'timeout' && ctx.serverProc.exitCode == null) {
          ctx.serverProc.kill('SIGKILL');
          await Promise.race([
            waitForExit(ctx.serverProc).then(() => 'exit'),
            sleep(5000).then(() => 'timeout'),
          ]);
        }
      }
    } finally {
      if (ctx.dataDir) {
        // dataDir is <tmp>/data
        const tmpDir = path.dirname(ctx.dataDir);
        try {
          fs.rmSync(tmpDir, { recursive: true, force: true });
        } catch (err) {
          console.error(
            'Failed to remove temporary directory %s: %s',
            tmpDir,
            err?.message ?? String(err),
          );
        }
      }
    }
  });

  async function login(page) {
    const origin = `http://127.0.0.1:${ctx.hostPort}`;
    await page.goto(origin + '/login');
    await page.fill('#auth_token', ctx.authToken);
    await page.click('button[type="submit"]');
    await page.waitForURL(origin + '/dashboard');
    return origin;
  }

  async function createPair(page, origin) {
    const codes = [];
    for (const name of ['keep', 'remove']) {
      const response = await page.request.post(origin + '/api/urls', {
        data: { original_url: 'https://example.com/' + name },
      });
      expect(response.status()).toBe(201);
      codes.push((await response.json()).short_code);
    }
    return codes;
  }

  test('desktop and mobile API links navigate to public documentation', async ({ page }) => {
    const origin = `http://127.0.0.1:${ctx.hostPort}`;
    const docs = 'https://docs.mjr.wtf/api/';
    await page.route(docs, route => route.fulfill({ contentType: 'text/html', body: 'API documentation' }));
    for (const width of [1280, 375]) {
      await page.setViewportSize({ width, height: 800 });
      await page.goto(origin);
      if (width === 375) await page.locator('#mobile-menu-button').click();
      const menu = page.locator(width === 375 ? '#mobile-menu' : 'header nav');
      await menu.getByRole('link', { name: 'API', exact: true }).click();
      await expect(page).toHaveURL(docs);
    }
  });

  test('an empty account offers to create the first URL', async ({ page }) => {
    const origin = await login(page);
    await page.goto(origin + '/dashboard?limit=1&offset=20');
    await expect(page.getByText('No URLs Yet')).toBeVisible();
    await expect(page.getByText('Create Your First URL')).toBeVisible();
  });

  test('submitting /create writes urls row to file-backed DB', async ({ page }) => {
    const originalURL = `https://example.com/e2e/${Date.now()}`;
    const baseURL = `http://127.0.0.1:${ctx.hostPort}`;

    await page.goto(`${baseURL}/create`);
    await page.fill('#original_url', originalURL);
    await page.fill('#auth_token', ctx.authToken);

    await page.click('button[type="submit"]');

    const shortUrlInput = page.locator('#short-url-display');
    await expect(shortUrlInput).toBeVisible();

    const shortURL = (await shortUrlInput.inputValue()).trim();
    expect(shortURL).toMatch(/^https?:\/\//);

    // Expected format is {baseURL}/{shortCode}, but be tolerant of trailing slashes.
    const urlObj = new URL(shortURL);
    const trimmedPathname = urlObj.pathname.replace(/\/+$/, '');
    const pathSegments = trimmedPathname.split('/');
    const shortCode = pathSegments.pop() || '';
    assertSafeShortCode(shortCode);

    const dbPath = path.join(ctx.dataDir, 'database.db');

    const deadline = Date.now() + DB_WRITE_PROPAGATION_TIMEOUT_MS;
    let loggedQueryErr = false;
    while (Date.now() < deadline) {
      if (fs.existsSync(dbPath)) {
        try {
          const persisted = sqliteGetOriginalURL(dbPath, shortCode);
          if (persisted !== SQLITE_NO_ROW) {
            expect(persisted).toBe(originalURL);
            return;
          }
        } catch (err) {
          if (!loggedQueryErr) {
            console.error('DB query failed (will retry):', err?.message ?? String(err));
            loggedQueryErr = true;
          }
        }
      }

      await sleep(POLL_INTERVAL_MS);
    }

    throw new Error('Row not found in sqlite DB for created short URL');
  });

  test('local styling, accessible copy and long destinations at narrow widths', async ({ page }) => {
    const origin = `http://127.0.0.1:${ctx.hostPort}`;
    const external = [];
    await page.route('**/*', route => {
      if (new URL(route.request().url()).origin === origin) return route.continue();
      external.push(route.request().url());
      return route.abort();
    });
    async function checkAccessibility() {
      const { violations } = await new AxeBuilder({ page }).analyze();
      expect(violations.filter(v => ['serious', 'critical'].includes(v.impact))).toEqual([]);
    }
    await page.goto(origin);
    await expect(page.locator('header nav .md\\:flex')).toHaveCSS('display', 'flex');
    await expect(page.getByRole('link', { name: 'create page' })).toHaveCSS('text-decoration-line', 'underline');
    await checkAccessibility();
    await page.setViewportSize({ width: 320, height: 800 });
    await page.goto(origin + '/create');
    await expect(page.locator('#mobile-menu-button')).toBeVisible();
    await expect(page.locator('#mobile-menu')).toBeHidden();
    const destination = 'https://example.com/' + 'a'.repeat(300);
    await page.fill('#original_url', destination);
    await page.fill('#auth_token', ctx.authToken);
    await page.click('button[type="submit"]');
    const shortURL = page.getByLabel('Your Short URL:');
    await expect(shortURL).toBeVisible();
    const code = new URL(await shortURL.inputValue()).pathname.slice(1);
    assertSafeShortCode(code);
    await checkAccessibility();

    await page.evaluate(() => {
      Object.defineProperty(navigator, 'clipboard', { value: { writeText: async () => {} } });
    });
    const copy = page.getByRole('button', { name: 'Copy to clipboard' });
    await copy.click();
    await expect(page.getByRole('status')).toHaveText('Copied!');
    await copy.click();
    await expect(copy).toHaveText('Copy', { timeout: 5000 });

    const checkWidths = async (result) => {
      for (const width of [320, 375, 768]) {
        await page.setViewportSize({ width, height: 800 });
        expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
        if (result) {
          const box = await copy.boundingBox();
          expect(box.x + box.width).toBeLessThanOrEqual(width);
        }
      }
    };
    await checkWidths(true);
    execFileSyncQuiet('sqlite3', [path.join(ctx.dataDir, 'database.db'),
      `INSERT INTO url_status (url_id, last_status_code, gone_at)
       SELECT id, 410, CURRENT_TIMESTAMP FROM urls WHERE short_code = '${code}'`]);
    expect((await page.goto(origin + '/' + code)).status()).toBe(410);
    await expect(page.getByText(destination)).toBeVisible();
    await checkWidths(false);
    expect((await page.goto(origin + '/a/b')).status()).toBe(404);
    await expect(page.locator('header nav')).toHaveCSS('display', 'flex');
    await login(page);
    await expect(page.locator('header nav')).toHaveCSS('display', 'flex');
    expect(external).toEqual([]);
  });

  test('dashboard requires a session and lists created URLs', async ({ page }) => {
    const baseURL = `http://127.0.0.1:${ctx.hostPort}`;

    // Unauthenticated users should be redirected to /login.
    await page.goto(`${baseURL}/dashboard`);
    await expect(page).toHaveURL(`${baseURL}/login`);
    await expect(page.getByRole('heading', { name: 'Dashboard Login' })).toBeVisible();

    // Login via the UI.
    await page.fill('#auth_token', ctx.authToken);
    await page.click('button[type="submit"]');
    await expect(page).toHaveURL(`${baseURL}/dashboard`);
    await expect(page.getByRole('heading', { name: 'URL Dashboard' })).toBeVisible();

    // Create a URL via the UI.
    const originalURL = `https://example.com/e2e/dashboard/${Date.now()}`;

    await page.goto(`${baseURL}/create`);
    await page.fill('#original_url', originalURL);
    await expect(page.locator('#auth_token')).toHaveCount(0);
    await page.click('button[type="submit"]');

    const shortUrlInput = page.locator('#short-url-display');
    await expect(shortUrlInput).toBeVisible();

    const shortURL = (await shortUrlInput.inputValue()).trim();
    const urlObj = new URL(shortURL);
    const trimmedPathname = urlObj.pathname.replace(/\/+$/, '');
    const pathSegments = trimmedPathname.split('/');
    const shortCode = pathSegments.pop() || '';
    assertSafeShortCode(shortCode);

    await page.reload();
    await expect(shortUrlInput).toHaveCount(0);
    // Dashboard should show the created URL.
    await page.goto(`${baseURL}/dashboard`);
    const tableBody = page.locator('#urls-table-body');
    await expect(tableBody.getByRole('row')).toHaveCount(1);
    await expect(tableBody.getByRole('button', { name: 'Copy short URL for ' + shortCode })).toBeVisible();
    await expect(tableBody.getByRole('button', { name: 'Delete ' + shortCode })).toBeVisible();
    await expect(tableBody).toContainText(shortCode, {
      timeout: DB_WRITE_PROPAGATION_TIMEOUT_MS,
    });
    await expect(tableBody).toContainText(originalURL, {
      timeout: DB_WRITE_PROPAGATION_TIMEOUT_MS,
    });
    expect(shortURL).toBe('https://sho.rt/' + shortCode);

    await page.locator('form[action="/logout"] button').click();
    await expect(page).toHaveURL(baseURL + '/');
    await page.goBack();
    await expect(page).toHaveURL(baseURL + '/login');
    await expect(page.locator('body')).not.toContainText(originalURL);
  });

  test('clipboard completion updates only the corresponding row and resets feedback', async ({ page }) => {
    const origin = await login(page);
    await createPair(page, origin);
    await page.reload();
    const buttons = page.getByTitle('Copy short URL');
    await expect(buttons).toHaveCount(2);
    const first = buttons.first();
    const second = buttons.last();
    await page.evaluate(() => {
      window.copies = [];
      Object.defineProperty(navigator, 'clipboard', {
        value: { writeText: value => new Promise((resolve, reject) => {
          window.copies.push({ value, resolve, reject });
        }) },
      });
    });
    await first.click();
    await second.click();
    const codes = await page.locator('tr[data-short-code]').evaluateAll(rows => rows.map(row => row.dataset.shortCode));
    expect(await page.evaluate(() => window.copies.map(copy => copy.value)))
      .toEqual(codes.map(code => 'https://sho.rt/' + code));
    await page.evaluate(() => window.copies[1].resolve());
    await expect(second).toHaveText('✓ Copied');
    const status = second.locator('..').getByRole('status');
    await expect(status).toHaveText('✓ Copied https://sho.rt/' + codes[1]);
    await expect(first).toHaveText('📋');
    await page.evaluate(() => window.copies[0].resolve());
    await expect(first).toHaveText('✓ Copied');
    await expect(first).toHaveText('📋');
    await expect(second).toHaveText('📋');
    await expect(status).toHaveText('');

    await first.click();
    await page.evaluate(() => window.copies[2].reject(new Error('denied')));
    await expect(first).toHaveText('Copy failed');
    await expect(second).toHaveText('📋');
  });

  test('stale offsets and deletion of the last row return to a populated page', async ({ page }) => {
    const origin = await login(page);
    await createPair(page, origin);
    const dashboard = origin + '/dashboard?limit=1&offset=';
    await page.goto(dashboard + '20');
    await expect(page).toHaveURL(dashboard + '1');
    const row = page.locator('tr[data-short-code]');
    await expect(row).toHaveCount(1);
    const deleted = await row.getAttribute('data-short-code');
    await row.getByText('Delete').click();
    await page.locator('#delete-modal').getByRole('button', { name: 'Delete' }).click();
    await expect(page).toHaveURL(dashboard + '0');
    await expect(row).toHaveCount(1);
    await expect(row).not.toHaveAttribute('data-short-code', deleted);
  });

  test('delete handles throttling, missing links and expired sessions', async ({ page }) => {
    const origin = await login(page);
    const [code] = await createPair(page, origin);
    await page.reload();
    const target = origin + '/api/urls/' + code;
    const opener = page.locator('#url-row-' + code).getByText('Delete');
    const confirm = page.locator('#delete-modal').getByText('Delete', { exact: true });
    await opener.click();
    await page.route(target, route => route.fulfill({ status: 429 }), { times: 1 });
    await confirm.click();
    await expect(page.locator('#delete-error')).toContainText('wait');
    await page.route(target, route => route.fulfill({ status: 404 }), { times: 1 });
    await Promise.all([page.waitForEvent('load'), confirm.click()]);
    await expect(page.locator('#delete-modal')).toBeHidden();
    await opener.click();
    await page.context().clearCookies();
    await confirm.click();
    await expect(page).toHaveURL(origin + '/login');
  });

  test('dashboard deletes only the confirmed link and handles errors', async ({ page }) => {
    const origin = await login(page);
    const codes = await createPair(page, origin);
    await page.reload();
    const row = code => page.locator('#url-row-' + code);
    const dialog = page.locator('#delete-modal');
    const confirm = dialog.getByRole('button', { name: 'Delete' });
    const requests = [];
    page.on('request', request => {
      if (request.method() === 'DELETE') requests.push(request.url());
    });
    const opener = row(codes[0]).getByText('Delete');
    const cancel = dialog.getByText('Cancel');
    await opener.click();
    await expect(cancel).toBeFocused();
    await page.keyboard.press('Tab');
    await expect(confirm).toBeFocused();
    await page.keyboard.press('Tab');
    await expect(cancel).toBeFocused();
    await page.keyboard.press('Shift+Tab');
    await expect(confirm).toBeFocused();
    await page.keyboard.press('Escape');
    await expect(dialog).toBeHidden();
    await expect(opener).toBeFocused();
    await opener.click();
    await cancel.click();
    await expect(opener).toBeFocused();
    await expect(dialog).toBeHidden();
    expect(requests).toEqual([]);

    const target = origin + '/api/urls/' + codes[1];
    await row(codes[1]).getByText('Delete').click();
    await page.route(target, route => route.fulfill({ status: 500 }), { times: 1 });
    await confirm.click();
    await expect(dialog.getByRole('alert')).toContainText('Could not delete', { timeout: 5000 });
    await expect(row(codes[1])).toBeVisible();
    await Promise.all([page.waitForEvent('load'), confirm.click()]);
    expect(requests).toEqual([target, target]);
    await expect(dialog).toBeHidden();
    await expect(row(codes[1])).toHaveCount(0);
    await expect(page.getByRole('heading', { name: 'URL Dashboard' })).toBeFocused();
    await expect(row(codes[0])).toBeVisible();
    await expect(page.getByText('Total URLs').locator('..').locator('p').last())
      .toHaveText(String(await page.locator('tr[data-short-code]').count()));
  });
});
