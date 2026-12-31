const {
  app,
  BrowserWindow,
  Menu,
  dialog,
  ipcMain,
  nativeTheme,
  safeStorage,
  shell,
} = require('electron');
const { execFile, spawn } = require('node:child_process');
const fs = require('node:fs');
const http = require('node:http');
const https = require('node:https');
const path = require('node:path');

let mainWindow = null;
let pendingDeepLinkUrl =
  process.argv.find((arg) => typeof arg === 'string' && arg.startsWith('apiopen://')) ||
  null;

function dispatchDeepLink(url) {
  if (typeof url !== 'string' || !url.startsWith('apiopen://')) return;
  if (mainWindow && !mainWindow.isDestroyed()) {
    if (mainWindow.isMinimized()) mainWindow.restore();
    mainWindow.focus();
    if (!mainWindow.webContents.isLoading()) {
      mainWindow.webContents.send('api-open:deep-link', url);
      return;
    }
  }
  pendingDeepLinkUrl = url;
}

function getWindowStatePath() {
  return path.join(app.getPath('userData'), 'window-state.json');
}

function loadWindowState() {
  try {
    const raw = fs.readFileSync(getWindowStatePath(), 'utf8');
    const parsed = JSON.parse(raw);
    return {
      width: Number(parsed.width) || 1360,
      height: Number(parsed.height) || 860,
      x: typeof parsed.x === 'number' ? parsed.x : undefined,
      y: typeof parsed.y === 'number' ? parsed.y : undefined,
      isMaximized: Boolean(parsed.isMaximized),
    };
  } catch {
    return { width: 1360, height: 860, isMaximized: false };
  }
}

function saveWindowState(win) {
  if (!win || win.isDestroyed()) return;
  try {
    const isMaximized = win.isMaximized();
    const bounds = isMaximized ? win.getNormalBounds() : win.getBounds();
    fs.writeFileSync(
      getWindowStatePath(),
      JSON.stringify({ ...bounds, isMaximized }, null, 2),
      'utf8',
    );
  } catch {
    // ignore state persistence errors
  }
}

function buildRequestTarget(payload) {
  const target = new URL(payload.url);
  if (payload.queryParams && typeof payload.queryParams === 'object') {
    for (const [k, v] of Object.entries(payload.queryParams)) {
      if (k) target.searchParams.set(k, v == null ? '' : String(v));
    }
  }
  if (payload.auth && payload.auth.type === 'apikey' && payload.auth.apiKey) {
    const { key, value, addTo } = payload.auth.apiKey;
    if (addTo === 'query' && key) {
      target.searchParams.set(key, value || '');
    }
  }
  return target;
}

function buildHeadersAndBody(payload) {
  const headers = {};
  if (payload.headers && typeof payload.headers === 'object') {
    for (const [k, v] of Object.entries(payload.headers)) {
      if (k && v !== undefined && v !== null) {
        headers[k] = String(v);
      }
    }
  }

  if (payload.auth) {
    if (payload.auth.type === 'bearer' && payload.auth.bearer?.token) {
      headers['Authorization'] = `Bearer ${payload.auth.bearer.token}`;
    } else if (payload.auth.type === 'basic' && payload.auth.basic) {
      const token = Buffer.from(
        `${payload.auth.basic.username || ''}:${payload.auth.basic.password || ''}`,
      ).toString('base64');
      headers['Authorization'] = `Basic ${token}`;
    } else if (
      payload.auth.type === 'apikey' &&
      payload.auth.apiKey?.addTo !== 'query' &&
      payload.auth.apiKey?.key
    ) {
      headers[payload.auth.apiKey.key] = payload.auth.apiKey.value || '';
    }
  }

  let bodyBuffer = null;
  const method = (payload.method || 'GET').toUpperCase();
  const hasHeader = (name) =>
    Object.keys(headers).some((k) => k.toLowerCase() === name.toLowerCase());

  if (method !== 'GET' && method !== 'HEAD' && payload.body) {
    const mode = payload.body.mode;
    if (mode === 'raw') {
      const raw = payload.body.raw || '';
      bodyBuffer = Buffer.from(raw, 'utf8');
      if (!hasHeader('content-type') && payload.body.rawType === 'json') {
        headers['Content-Type'] = 'application/json';
      }
    } else if (mode === 'urlencoded') {
      const params = new URLSearchParams();
      for (const row of payload.body.urlencoded || []) {
        if (row && row.enabled && row.key) {
          params.append(row.key, row.value || '');
        }
      }
      bodyBuffer = Buffer.from(params.toString(), 'utf8');
      if (!hasHeader('content-type')) {
        headers['Content-Type'] = 'application/x-www-form-urlencoded';
      }
    } else if (mode === 'formdata') {
      const boundary = `----ApiOpenBoundary${Date.now().toString(16)}`;
      const parts = [];
      for (const row of payload.body.formData || []) {
        if (!row || !row.enabled || !row.key) continue;
        parts.push(
          `--${boundary}\r\nContent-Disposition: form-data; name="${String(row.key).replace(/"/g, '\\"')}"\r\n\r\n${row.value ?? ''}\r\n`,
        );
      }
      parts.push(`--${boundary}--\r\n`);
      bodyBuffer = Buffer.from(parts.join(''), 'utf8');
      if (!hasHeader('content-type')) {
        headers['Content-Type'] = `multipart/form-data; boundary=${boundary}`;
      }
    } else if (mode === 'graphql') {
      let variables = {};
      try {
        variables = payload.body.graphql?.variables
          ? JSON.parse(payload.body.graphql.variables)
          : {};
      } catch {
        variables = {};
      }
      bodyBuffer = Buffer.from(
        JSON.stringify({
          query: payload.body.graphql?.query || '',
          variables,
        }),
        'utf8',
      );
      if (!hasHeader('content-type')) {
        headers['Content-Type'] = 'application/json';
      }
    }
  }

  return { method, headers, bodyBuffer };
}

function sendSingleNodeHttp(targetUrl, method, headers, bodyBuffer, options) {
  return new Promise((resolve, reject) => {
    const isHttps = targetUrl.protocol === 'https:';
    const transport = isHttps ? https : http;
    const req = transport.request(
      targetUrl,
      {
        method,
        headers,
        timeout: options.timeoutMs,
        rejectUnauthorized: options.verifySsl,
      },
      (res) => {
        const chunks = [];
        res.on('data', (chunk) => chunks.push(chunk));
        res.on('end', () => {
          const buffer = Buffer.concat(chunks);
          const responseHeaders = {};
          for (const [k, v] of Object.entries(res.headers)) {
            if (v !== undefined) {
              responseHeaders[k] = Array.isArray(v) ? v.join(', ') : String(v);
            }
          }
          resolve({
            status: res.statusCode || 0,
            statusText: res.statusMessage || '',
            headers: responseHeaders,
            buffer,
          });
        });
      },
    );

    req.on('timeout', () => {
      req.destroy(new Error(`Request timed out after ${options.timeoutMs} ms`));
    });
    req.on('error', reject);

    if (bodyBuffer) {
      req.write(bodyBuffer);
    }
    req.end();
  });
}

async function executeLocalDesktopRequest(payload) {
  const startedAt = Date.now();
  let currentUrl = buildRequestTarget(payload);
  let { method, headers, bodyBuffer } = buildHeadersAndBody(payload);

  const timeoutMs = Math.min(
    Math.max(Number(payload.timeoutMs) || 15000, 500),
    30000,
  );
  const verifySsl = payload.verifySsl !== false;
  const followRedirects = payload.followRedirects !== false;
  const maxRedirects = Math.min(
    Math.max(Number(payload.maxRedirects) || 10, 0),
    20,
  );

  let response = await sendSingleNodeHttp(
    currentUrl,
    method,
    headers,
    bodyBuffer,
    { timeoutMs, verifySsl },
  );

  let redirects = 0;
  while (
    followRedirects &&
    redirects < maxRedirects &&
    [301, 302, 303, 307, 308].includes(response.status) &&
    response.headers.location
  ) {
    currentUrl = new URL(response.headers.location, currentUrl);
    if (
      response.status === 303 ||
      ((response.status === 301 || response.status === 302) && method === 'POST')
    ) {
      method = 'GET';
      bodyBuffer = null;
    }
    redirects += 1;
    response = await sendSingleNodeHttp(
      currentUrl,
      method,
      headers,
      bodyBuffer,
      { timeoutMs, verifySsl },
    );
  }

  const durationMs = Math.max(1, Date.now() - startedAt);
  const contentType = (response.headers['content-type'] || '').toLowerCase();
  const isBinary =
    contentType.startsWith('image/') ||
    contentType.includes('application/octet-stream') ||
    contentType.includes('application/pdf');

  return {
    status: response.status,
    statusText: response.statusText,
    headers: response.headers,
    body: isBinary
      ? response.buffer.toString('base64')
      : response.buffer.toString('utf8'),
    isBase64: isBinary,
    sizeBytes: response.buffer.length,
    durationMs,
    timing: {
      totalMs: durationMs,
    },
  };
}

function resolveAppIcon() {
  const iconFile =
    process.platform === 'win32' ? 'API-OPEN-LOGO.ico' : 'API-OPEN-LOGO.png';
  const candidates = [
    path.join(process.resourcesPath, 'web-dist', iconFile),
    path.join(__dirname, '../web/dist', iconFile),
    path.join(__dirname, '../web/public', iconFile),
  ];
  return candidates.find((p) => fs.existsSync(p));
}

function setupApplicationMenu() {
  if (process.platform !== 'darwin') {
    Menu.setApplicationMenu(null);
    return;
  }
  const template = [
    { role: 'appMenu' },
    { role: 'editMenu' },
    { role: 'windowMenu' },
  ];
  Menu.setApplicationMenu(Menu.buildFromTemplate(template));
}

function compareSemver(a, b) {
  const parse = (v) =>
    String(v || '0')
      .replace(/^v/i, '')
      .split('-')[0]
      .split('.')
      .map((n) => parseInt(n, 10) || 0);
  const pa = parse(a);
  const pb = parse(b);
  const len = Math.max(pa.length, pb.length);
  for (let i = 0; i < len; i++) {
    const da = pa[i] || 0;
    const db = pb[i] || 0;
    if (da > db) return 1;
    if (da < db) return -1;
  }
  return 0;
}

function getPlatformAssetName() {
  if (process.platform === 'win32') return 'Api-Open-Electron-Windows.exe';
  if (process.platform === 'darwin') return 'Api-Open-Electron-macOS.dmg';
  return 'Api-Open-Electron-Linux.AppImage';
}

function fetchJson(urlStr, maxRedirects = 5) {
  return new Promise((resolve, reject) => {
    const parsed = new URL(urlStr);
    const transport = parsed.protocol === 'https:' ? https : http;
    const req = transport.get(
      parsed,
      {
        headers: {
          'User-Agent': 'Api-Open-Desktop',
          Accept: 'application/vnd.github+json',
        },
        timeout: 12000,
      },
      (res) => {
        if (
          res.statusCode >= 300 &&
          res.statusCode < 400 &&
          res.headers.location &&
          maxRedirects > 0
        ) {
          res.resume();
          const nextUrl = new URL(res.headers.location, parsed).toString();
          resolve(fetchJson(nextUrl, maxRedirects - 1));
          return;
        }
        const chunks = [];
        res.on('data', (c) => chunks.push(c));
        res.on('end', () => {
          const text = Buffer.concat(chunks).toString('utf8');
          if (res.statusCode >= 200 && res.statusCode < 300) {
            try {
              resolve(JSON.parse(text));
            } catch (err) {
              reject(err);
            }
          } else {
            reject(new Error(`HTTP ${res.statusCode}`));
          }
        });
      },
    );
    req.on('timeout', () => req.destroy(new Error('Update check timed out')));
    req.on('error', reject);
  });
}

function downloadFileWithRedirects(
  urlStr,
  destPath,
  onProgress,
  maxRedirects = 6,
) {
  return new Promise((resolve, reject) => {
    const parsed = new URL(urlStr);
    const transport = parsed.protocol === 'https:' ? https : http;
    const req = transport.get(
      parsed,
      {
        headers: { 'User-Agent': 'Api-Open-Desktop' },
        timeout: 180000,
      },
      (res) => {
        if (
          res.statusCode >= 300 &&
          res.statusCode < 400 &&
          res.headers.location &&
          maxRedirects > 0
        ) {
          res.resume();
          const nextUrl = new URL(res.headers.location, parsed).toString();
          resolve(
            downloadFileWithRedirects(
              nextUrl,
              destPath,
              onProgress,
              maxRedirects - 1,
            ),
          );
          return;
        }
        if (res.statusCode < 200 || res.statusCode >= 300) {
          res.resume();
          reject(new Error(`Download failed with HTTP ${res.statusCode}`));
          return;
        }
        const totalBytes = parseInt(res.headers['content-length'] || '0', 10) || 0;
        let receivedBytes = 0;
        let lastSentAt = 0;

        res.on('data', (chunk) => {
          receivedBytes += chunk.length;
          const now = Date.now();
          if (onProgress && (now - lastSentAt >= 120 || receivedBytes === totalBytes)) {
            lastSentAt = now;
            const percent =
              totalBytes > 0
                ? Math.min(100, Math.round((receivedBytes / totalBytes) * 100))
                : 0;
            onProgress({ percent, receivedBytes, totalBytes });
          }
        });

        const out = fs.createWriteStream(destPath);
        res.pipe(out);
        out.on('finish', () => {
          if (onProgress) {
            onProgress({
              percent: 100,
              receivedBytes,
              totalBytes: totalBytes || receivedBytes,
            });
          }
          out.close(() => resolve(destPath));
        });
        out.on('error', (err) => {
          fs.unlink(destPath, () => {});
          reject(err);
        });
      },
    );
    req.on('timeout', () => req.destroy(new Error('Download timed out')));
    req.on('error', reject);
  });
}

function resolveUpdateMode(currentVersion, latestVersion, releaseNotes) {
  const curMajor = parseInt(String(currentVersion).split('.')[0], 10) || 0;
  const latMajor = parseInt(String(latestVersion).split('.')[0], 10) || 0;
  const notes = String(releaseNotes || '').toLowerCase();
  const explicitReinstall =
    notes.includes('[reinstall]') ||
    notes.includes('[clean-install]') ||
    notes.includes('requires uninstall') ||
    notes.includes('clean reinstall');

  if (latMajor > curMajor || explicitReinstall) {
    return {
      updateMode: 'reinstall',
      updateNotice:
        'This release requires uninstalling the old version first. Download the installer below, uninstall/close the current app, then run the new installer.',
    };
  }
  return {
    updateMode: 'in_app',
    updateNotice:
      'No uninstall required. The update will download and install directly inside the app, then Api-Open will restart automatically.',
  };
}

async function checkForDesktopUpdates() {
  const currentVersion = app.getVersion();
  try {
    const data = await fetchJson(
      'https://api.github.com/repos/Muunsz/Api-Open/releases/latest',
    );
    const latestTag = String(data.tag_name || '').trim();
    const latestVersion = latestTag.replace(/^v/i, '');
    const assetName = getPlatformAssetName();
    const asset = (data.assets || []).find((a) => a.name === assetName);
    const updateAvailable =
      Boolean(latestVersion) && compareSemver(latestVersion, currentVersion) > 0;
    const releaseNotes = String(data.body || '').trim();
    const { updateMode, updateNotice } = resolveUpdateMode(
      currentVersion,
      latestVersion || currentVersion,
      releaseNotes,
    );
    return {
      currentVersion,
      latestVersion: latestVersion || currentVersion,
      updateAvailable,
      updateMode,
      updateNotice,
      releaseName: data.name || latestTag || `v${currentVersion}`,
      releaseNotes,
      releaseUrl:
        data.html_url || 'https://github.com/Muunsz/Api-Open/releases/latest',
      downloadUrl: asset?.browser_download_url || data.html_url || '',
      assetName: asset?.name || assetName,
    };
  } catch (err) {
    return {
      currentVersion,
      latestVersion: currentVersion,
      updateAvailable: false,
      error: err instanceof Error ? err.message : 'Failed to check updates',
    };
  }
}

function createWindow() {
  const state = loadWindowState();
  const appIcon = resolveAppIcon();
  const win = new BrowserWindow({
    width: state.width,
    height: state.height,
    x: state.x,
    y: state.y,
    minWidth: 960,
    minHeight: 640,
    title: 'Api-Open',
    ...(process.platform === 'win32'
      ? {
          titleBarStyle: 'hidden',
          titleBarOverlay: {
            color: '#00000000',
            symbolColor: nativeTheme.shouldUseDarkColors ? '#e2e8f0' : '#1e293b',
            height: 54,
          },
        }
      : { frame: false }),
    ...(appIcon ? { icon: appIcon } : {}),
    autoHideMenuBar: true,
    webPreferences: {
      preload: path.join(__dirname, 'preload.js'),
      contextIsolation: true,
      nodeIntegration: false,
    },
  });
  if (process.platform !== 'darwin') {
    win.setMenuBarVisibility(false);
  }

  if (state.isMaximized) {
    win.maximize();
  }

  win.on('close', () => saveWindowState(win));

  if (process.platform === 'win32' && typeof win.setTitleBarOverlay === 'function') {
    const syncOverlayTheme = (isDark) => {
      try {
        win.setTitleBarOverlay({
          color: '#00000000',
          symbolColor: isDark ? '#e2e8f0' : '#1e293b',
          height: 54,
        });
      } catch {
        // ignore if unsupported
      }
    };
    nativeTheme.on('updated', () => syncOverlayTheme(nativeTheme.shouldUseDarkColors));
    ipcMain.removeHandler('api-open:set-titlebar-theme');
    ipcMain.handle('api-open:set-titlebar-theme', (_e, theme) => {
      syncOverlayTheme(theme === 'dark');
    });
  }

  win.webContents.on('before-input-event', (event, input) => {
    if (input.type !== 'keyDown') return;
    const mod = input.control || input.meta;
    const key = (input.key || '').toLowerCase();

    // Reload / Hard Reload (matching browser behavior)
    if (
      (key === 'f5' && !input.alt) ||
      (mod && !input.alt && key === 'r')
    ) {
      event.preventDefault();
      if (input.shift || (key === 'f5' && mod)) {
        win.webContents.reloadIgnoringCache();
      } else {
        win.webContents.reload();
      }
      return;
    }

    // Zoom In / Out / Reset
    if (mod && !input.alt && (key === '=' || key === '+')) {
      event.preventDefault();
      const next = Math.min(2.5, win.webContents.getZoomFactor() + 0.1);
      win.webContents.setZoomFactor(next);
      return;
    }
    if (mod && !input.alt && key === '-') {
      event.preventDefault();
      const next = Math.max(0.5, win.webContents.getZoomFactor() - 0.1);
      win.webContents.setZoomFactor(next);
      return;
    }
    if (mod && !input.alt && key === '0') {
      event.preventDefault();
      win.webContents.setZoomFactor(1);
      return;
    }

    // Fullscreen & DevTools
    if (key === 'f11' && !mod && !input.alt) {
      event.preventDefault();
      win.setFullScreen(!win.isFullScreen());
      return;
    }
    if (
      (key === 'f12' && !mod && !input.alt) ||
      (mod && input.shift && !input.alt && key === 'i')
    ) {
      event.preventDefault();
      win.webContents.toggleDevTools();
    }
  });

  win.webContents.setWindowOpenHandler(({ url }) => {
    if (url.startsWith('http://') || url.startsWith('https://')) {
      shell.openExternal(url);
      return { action: 'deny' };
    }
    return { action: 'allow' };
  });

  const packagedDist = path.join(process.resourcesPath, 'web-dist', 'index.html');
  const localDist = path.join(__dirname, '../web/dist/index.html');

  if (process.env.API_OPEN_URL) {
    win.loadURL(process.env.API_OPEN_URL);
  } else if (process.env.API_OPEN_DEV === '1') {
    win.loadURL('http://localhost:9999').catch(() => {
      if (fs.existsSync(localDist)) win.loadFile(localDist);
    });
  } else if (fs.existsSync(packagedDist)) {
    win.loadFile(packagedDist);
  } else if (fs.existsSync(localDist)) {
    win.loadFile(localDist);
  } else {
    win.loadURL('http://localhost:9999');
  }

  win.webContents.once('did-finish-load', () => {
    if (pendingDeepLinkUrl && !win.isDestroyed()) {
      win.webContents.send('api-open:deep-link', pendingDeepLinkUrl);
      pendingDeepLinkUrl = null;
    }
    setTimeout(async () => {
      const info = await checkForDesktopUpdates();
      if (info.updateAvailable && !win.isDestroyed()) {
        win.webContents.send('api-open:update-available', info);
      }
    }, 1500);
  });

  mainWindow = win;
}

if (!app.requestSingleInstanceLock()) {
  app.quit();
} else {
  if (process.defaultApp && process.argv.length >= 2) {
    app.setAsDefaultProtocolClient('apiopen', process.execPath, [
      path.resolve(process.argv[1]),
    ]);
  } else {
    app.setAsDefaultProtocolClient('apiopen');
  }

  app.on('open-url', (event, url) => {
    event.preventDefault();
    dispatchDeepLink(url);
  });

  app.on('second-instance', (_event, commandLine) => {
    const deepLink = (commandLine || []).find(
      (arg) => typeof arg === 'string' && arg.startsWith('apiopen://'),
    );
    if (deepLink) {
      dispatchDeepLink(deepLink);
    }
    if (mainWindow) {
      if (mainWindow.isMinimized()) mainWindow.restore();
      mainWindow.focus();
    }
  });

  app.whenReady().then(() => {
    setupApplicationMenu();

    ipcMain.handle('api-open:get-version', () => app.getVersion());
    ipcMain.handle('api-open:window-minimize', (event) => {
      BrowserWindow.fromWebContents(event.sender)?.minimize();
    });
    ipcMain.handle('api-open:window-toggle-maximize', (event) => {
      const target = BrowserWindow.fromWebContents(event.sender);
      if (!target) return false;
      if (target.isMaximized()) {
        target.unmaximize();
        return false;
      }
      target.maximize();
      return true;
    });
    ipcMain.handle('api-open:window-close', (event) => {
      BrowserWindow.fromWebContents(event.sender)?.close();
    });
    ipcMain.handle('api-open:window-is-maximized', (event) =>
      Boolean(BrowserWindow.fromWebContents(event.sender)?.isMaximized()),
    );

    let oauthLoopbackServer = null;
    ipcMain.handle('api-open:oauth-start', async () => {
      if (oauthLoopbackServer) {
        try {
          oauthLoopbackServer.close();
        } catch {
          // ignore
        }
        oauthLoopbackServer = null;
      }

      return new Promise((resolve) => {
        const srv = http.createServer((req, res) => {
          const reqUrl = req.url || '/';
          if (reqUrl.startsWith('/auth/token')) {
            const u = new URL(reqUrl, 'http://127.0.0.1');
            const qs = u.search || '';
            if (qs) {
              dispatchDeepLink(`apiopen://auth/callback${qs}`);
            }
            res.writeHead(200, { 'Content-Type': 'application/json' });
            res.end('{"ok":true}');
            setTimeout(() => {
              try {
                srv.close();
              } catch {
                // ignore
              }
              if (oauthLoopbackServer === srv) oauthLoopbackServer = null;
            }, 300);
            return;
          }

          if (reqUrl.startsWith('/auth/callback')) {
            const u = new URL(reqUrl, 'http://127.0.0.1');
            const hasCode = u.searchParams.has('code') || u.searchParams.has('access_token');
            if (hasCode) {
              dispatchDeepLink(`apiopen://auth/callback${u.search}`);
            }
            res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8' });
            res.end(`<!doctype html>
<html>
<head><meta charset="utf-8"><title>Api-Open Login</title></head>
<body style="font-family:system-ui,sans-serif;display:flex;align-items:center;justify-content:center;min-height:100vh;margin:0;background:#0f172a;color:#f8fafc;">
  <div style="text-align:center;padding:24px;max-width:420px;border:1px solid #334155;border-radius:12px;background:#1e293b;">
    <h2 style="margin:0 0 8px;">Login Berhasil</h2>
    <p id="msg" style="margin:0;color:#cbd5e1;font-size:14px;">Mengembalikan sesi ke Api-Open Desktop...</p>
  </div>
  <script>
    (function () {
      var hash = window.location.hash ? window.location.hash.slice(1) : '';
      var search = window.location.search ? window.location.search.slice(1) : '';
      var combined = [search, hash].filter(Boolean).join('&');
      if (combined) {
        fetch('/auth/token?' + combined).then(function () {
          document.getElementById('msg').textContent = 'Berhasil! Anda dapat menutup tab ini dan kembali ke aplikasi Api-Open Desktop.';
        });
      } else {
        document.getElementById('msg').textContent = 'Selesai! Anda dapat menutup tab ini.';
      }
    })();
  </script>
</body>
</html>`);
            if (hasCode) {
              setTimeout(() => {
                try {
                  srv.close();
                } catch {
                  // ignore
                }
                if (oauthLoopbackServer === srv) oauthLoopbackServer = null;
              }, 1000);
            }
            return;
          }

          res.writeHead(404);
          res.end('Not found');
        });

        srv.listen(0, '127.0.0.1', () => {
          oauthLoopbackServer = srv;
          const addr = srv.address();
          const port = typeof addr === 'object' && addr ? addr.port : 0;
          resolve({
            ok: true,
            callbackUrl: `http://127.0.0.1:${port}/auth/callback`,
          });
        });

        srv.on('error', () => {
          resolve({ ok: false, callbackUrl: 'apiopen://auth/callback' });
        });
      });
    });

    ipcMain.handle('api-open:open-external', async (_event, url) => {
      if (
        typeof url !== 'string' ||
        (!url.startsWith('https://') && !url.startsWith('http://'))
      ) {
        return false;
      }
      if (process.platform === 'win32') {
        const chromeCandidates = [
          'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
          'C:\\Program Files (x86)\\Google\\Chrome\\Application\\chrome.exe',
          path.join(
            process.env.LOCALAPPDATA || '',
            'Google',
            'Chrome',
            'Application',
            'chrome.exe',
          ),
        ];
        const chromePath = chromeCandidates.find((p) => p && fs.existsSync(p));
        if (chromePath) {
          const child = spawn(chromePath, [url], {
            detached: true,
            stdio: 'ignore',
          });
          child.unref();
          return true;
        }
      } else if (process.platform === 'darwin') {
        if (fs.existsSync('/Applications/Google Chrome.app')) {
          const child = spawn('open', ['-a', 'Google Chrome', url], {
            detached: true,
            stdio: 'ignore',
          });
          child.unref();
          return true;
        }
      }
      await shell.openExternal(url);
      return true;
    });

    ipcMain.handle('api-open:execute-request', async (_event, payload) => {
      return executeLocalDesktopRequest(payload);
    });

    ipcMain.handle('api-open:save-file', async (_event, options = {}) => {
      const { canceled, filePath } = await dialog.showSaveDialog(mainWindow, {
        defaultPath: options.defaultPath,
        filters: options.filters,
      });
      if (canceled || !filePath) return { canceled: true };
      fs.writeFileSync(filePath, options.content ?? '', 'utf8');
      return { canceled: false, filePath };
    });

    ipcMain.handle('api-open:open-file', async (_event, options = {}) => {
      const { canceled, filePaths } = await dialog.showOpenDialog(mainWindow, {
        properties: ['openFile'],
        filters: options.filters,
      });
      if (canceled || !filePaths.length) return { canceled: true };
      const content = fs.readFileSync(filePaths[0], 'utf8');
      return { canceled: false, filePath: filePaths[0], content };
    });

    ipcMain.handle('api-open:check-updates', async () => {
      return checkForDesktopUpdates();
    });

    ipcMain.handle('api-open:download-update', async (event, payload = {}) => {
      const url = payload.url;
      const fileName = payload.fileName || getPlatformAssetName();
      const mode = payload.mode === 'reinstall' ? 'reinstall' : 'in_app';
      if (!url) return { ok: false, error: 'Missing download URL' };
      try {
        const targetDir =
          mode === 'reinstall' ? app.getPath('downloads') : app.getPath('temp');
        const destPath =
          mode === 'reinstall'
            ? path.join(targetDir, fileName)
            : path.join(targetDir, `api-open-update-${Date.now()}-${fileName}`);
        await downloadFileWithRedirects(url, destPath, (progress) => {
          if (!event.sender.isDestroyed()) {
            event.sender.send('api-open:update-progress', progress);
          }
        });

        if (mode === 'reinstall') {
          shell.showItemInFolder(destPath);
          return {
            ok: true,
            installing: false,
            requiresReinstall: true,
            filePath: destPath,
          };
        }

        if (app.isPackaged && process.platform === 'win32') {
          const exeFileName = path.basename(process.execPath);
          const stamp = Date.now();
          const batchPath = path.join(
            app.getPath('temp'),
            `api-open-updater-${stamp}.cmd`,
          );
          const vbsPath = path.join(
            app.getPath('temp'),
            `api-open-updater-${stamp}.vbs`,
          );
          const batchLines = [
            '@echo off',
            'timeout /t 2 /nobreak >nul',
            `taskkill /F /IM "${exeFileName}" >nul 2>&1`,
            'timeout /t 1 /nobreak >nul',
            `start "" /wait "${destPath}"`,
            `tasklist /FI "IMAGENAME eq ${exeFileName}" | find /I "${exeFileName}" >nul`,
            'if errorlevel 1 (',
            `  if exist "${process.execPath}" start "" "${process.execPath}"`,
            ')',
            `del "${vbsPath}" >nul 2>&1`,
            'del "%~f0" >nul 2>&1',
          ].join('\r\n');
          fs.writeFileSync(batchPath, batchLines, 'utf8');
          const vbsContent = `CreateObject("WScript.Shell").Run """${batchPath.replace(/"/g, '""')}""", 0, False\r\n`;
          fs.writeFileSync(vbsPath, vbsContent, 'utf8');
          const child = spawn('wscript.exe', [vbsPath], {
            detached: true,
            stdio: 'ignore',
          });
          child.unref();
          setTimeout(() => {
            if (mainWindow && !mainWindow.isDestroyed()) {
              saveWindowState(mainWindow);
            }
            app.exit(0);
          }, 250);
          return { ok: true, installing: true, filePath: destPath };
        }

        if (
          app.isPackaged &&
          process.platform === 'linux' &&
          process.env.APPIMAGE
        ) {
          fs.chmodSync(destPath, 0o755);
          fs.copyFileSync(destPath, process.env.APPIMAGE);
          fs.chmodSync(process.env.APPIMAGE, 0o755);
          app.relaunch({ execPath: process.env.APPIMAGE });
          setTimeout(() => app.exit(0), 250);
          return { ok: true, installing: true, filePath: process.env.APPIMAGE };
        }

        const openErr = await shell.openPath(destPath);
        if (openErr) {
          shell.showItemInFolder(destPath);
        }
        return { ok: true, installing: false, filePath: destPath };
      } catch (err) {
        if (url) await shell.openExternal(url);
        return {
          ok: false,
          openedExternal: true,
          error: err instanceof Error ? err.message : 'Download failed',
        };
      }
    });

    const terminalProcs = new Map();

    function startDesktopTerminal(sender, sessionId = 'default', customCwd) {
      const existing = terminalProcs.get(sessionId);
      if (existing && !existing.killed) {
        try {
          existing.kill();
        } catch {
          // ignore
        }
        terminalProcs.delete(sessionId);
      }

      const cwd =
        customCwd && fs.existsSync(customCwd)
          ? customCwd
          : app.getPath('home');
      const isWin = process.platform === 'win32';
      const shellCmd = isWin
        ? 'powershell.exe'
        : process.env.SHELL || '/bin/bash';
      const shellArgs = isWin
        ? ['-NoLogo', '-NoExit', '-Command', '-']
        : [];

      const proc = spawn(shellCmd, shellArgs, {
        cwd,
        env: { ...process.env, TERM: 'xterm-256color' },
        windowsHide: true,
      });
      terminalProcs.set(sessionId, proc);

      proc.stdout.on('data', (chunk) => {
        if (!sender.isDestroyed()) {
          sender.send('api-open:terminal-data', {
            sessionId,
            text: chunk.toString('utf8'),
            stream: 'stdout',
          });
        }
      });

      proc.stderr.on('data', (chunk) => {
        if (!sender.isDestroyed()) {
          sender.send('api-open:terminal-data', {
            sessionId,
            text: chunk.toString('utf8'),
            stream: 'stderr',
          });
        }
      });

      proc.on('exit', (code) => {
        if (!sender.isDestroyed()) {
          sender.send('api-open:terminal-exit', { sessionId, code });
        }
        if (terminalProcs.get(sessionId) === proc) {
          terminalProcs.delete(sessionId);
        }
      });

      return {
        ok: true,
        sessionId,
        shell: isWin ? 'PowerShell' : path.basename(shellCmd),
        cwd,
      };
    }

    ipcMain.handle('api-open:terminal-start', async (event, options = {}) => {
      const sessionId = String(options?.sessionId || 'default');
      return startDesktopTerminal(event.sender, sessionId, options?.cwd);
    });

    ipcMain.handle('api-open:terminal-write', async (_event, payload) => {
      const isObj = payload && typeof payload === 'object';
      const sessionId = String((isObj ? payload.sessionId : null) || 'default');
      const input = isObj ? payload.input : payload;
      const proc = terminalProcs.get(sessionId);
      if (!proc || proc.killed || !proc.stdin.writable) {
        return { ok: false, error: 'Terminal session is not running' };
      }
      proc.stdin.write(String(input ?? ''));
      return { ok: true };
    });

    ipcMain.handle('api-open:terminal-kill', async (_event, options = {}) => {
      const sessionId = options?.sessionId ? String(options.sessionId) : null;
      if (sessionId) {
        const proc = terminalProcs.get(sessionId);
        if (proc && !proc.killed) {
          try {
            proc.kill();
          } catch {
            // ignore
          }
        }
        terminalProcs.delete(sessionId);
      } else {
        for (const [id, proc] of terminalProcs.entries()) {
          if (proc && !proc.killed) {
            try {
              proc.kill();
            } catch {
              // ignore
            }
          }
          terminalProcs.delete(id);
        }
      }
      return { ok: true };
    });

    ipcMain.handle('api-open:select-folder', async (_event, options = {}) => {
      const res = await dialog.showOpenDialog(mainWindow, {
        title: options?.title || 'Select Folder',
        defaultPath: options?.defaultPath && fs.existsSync(options.defaultPath) ? options.defaultPath : undefined,
        properties: ['openDirectory', 'createDirectory'],
      });
      if (res.canceled || !res.filePaths?.length) {
        return { canceled: true, path: null };
      }
      return { canceled: false, path: res.filePaths[0] };
    });

    const ALLOWED_GIT_SUBCOMMANDS = new Set([
      'status',
      'branch',
      'checkout',
      'switch',
      'add',
      'commit',
      'pull',
      'push',
      'diff',
      'log',
      'rev-parse',
      'remote',
      'init',
    ]);

    ipcMain.handle('api-open:git-exec', async (_event, { cwd, args = [] } = {}) => {
      if (!cwd || !fs.existsSync(cwd)) {
        return { ok: false, stdout: '', stderr: 'Working directory does not exist' };
      }
      const cleanArgs = Array.isArray(args) ? args.map((a) => String(a)) : [];
      const sub = cleanArgs[0];
      if (!sub || !ALLOWED_GIT_SUBCOMMANDS.has(sub)) {
        return { ok: false, stdout: '', stderr: `Unsupported git subcommand: ${sub || '(empty)'}` };
      }
      return new Promise((resolve) => {
        execFile(
          'git',
          cleanArgs,
          {
            cwd,
            windowsHide: true,
            timeout: 30_000,
            maxBuffer: 2 * 1024 * 1024,
            env: { ...process.env, GIT_TERMINAL_PROMPT: '0' },
          },
          (error, stdout, stderr) => {
            if (error) {
              resolve({
                ok: false,
                code: typeof error.code === 'number' ? error.code : 1,
                stdout: stdout || '',
                stderr: stderr || error.message,
              });
              return;
            }
            resolve({
              ok: true,
              code: 0,
              stdout: stdout || '',
              stderr: stderr || '',
            });
          },
        );
      });
    });

    ipcMain.handle('api-open:git-sync-write', async (_event, { folderPath, files = [] } = {}) => {
      if (!folderPath) return { ok: false, error: 'Missing folderPath' };
      try {
        fs.mkdirSync(folderPath, { recursive: true });
        let written = 0;
        for (const f of files) {
          if (!f?.name || typeof f.content !== 'string') continue;
          const safeName = path.basename(String(f.name));
          fs.writeFileSync(path.join(folderPath, safeName), f.content, 'utf8');
          written += 1;
        }
        return { ok: true, written };
      } catch (err) {
        return { ok: false, error: err instanceof Error ? err.message : 'Write failed' };
      }
    });

    ipcMain.handle('api-open:git-sync-read', async (_event, { folderPath } = {}) => {
      if (!folderPath || !fs.existsSync(folderPath)) {
        return { ok: false, files: [], error: 'Folder does not exist' };
      }
      try {
        const entries = fs.readdirSync(folderPath, { withFileTypes: true });
        const files = [];
        for (const entry of entries) {
          if (!entry.isFile() || !entry.name.toLowerCase().endsWith('.json')) continue;
          const full = path.join(folderPath, entry.name);
          files.push({
            name: entry.name,
            content: fs.readFileSync(full, 'utf8'),
          });
        }
        return { ok: true, files };
      } catch (err) {
        return { ok: false, files: [], error: err instanceof Error ? err.message : 'Read failed' };
      }
    });

    ipcMain.handle('api-open:encrypt-secret', async (_event, plainText) => {
      const value = String(plainText ?? '');
      if (safeStorage.isEncryptionAvailable()) {
        const encrypted = safeStorage.encryptString(value);
        return { ok: true, encrypted: encrypted.toString('base64'), mode: 'safeStorage' };
      }
      return { ok: true, encrypted: Buffer.from(value, 'utf8').toString('base64'), mode: 'plain-b64' };
    });

    ipcMain.handle('api-open:decrypt-secret', async (_event, payload) => {
      try {
        const buf = Buffer.from(String(payload?.encrypted ?? payload ?? ''), 'base64');
        if (payload?.mode === 'safeStorage' && safeStorage.isEncryptionAvailable()) {
          return { ok: true, plainText: safeStorage.decryptString(buf) };
        }
        return { ok: true, plainText: buf.toString('utf8') };
      } catch (err) {
        return { ok: false, error: err instanceof Error ? err.message : 'Decrypt failed' };
      }
    });

    let localMockServer = null;
    let localMockPort = 4010;
    let localMockEndpoints = [];

    function matchMockPath(template, actual) {
      const tParts = String(template || '/').split('/').filter(Boolean);
      const aParts = String(actual || '/').split('/').filter(Boolean);
      if (tParts.length !== aParts.length) return false;
      return tParts.every((seg, idx) => {
        if (seg.startsWith(':') || (seg.startsWith('{') && seg.endsWith('}'))) {
          return Boolean(aParts[idx]);
        }
        return seg === aParts[idx];
      });
    }

    ipcMain.handle('api-open:local-mock-start', async (_event, { port = 4010, endpoints = [] } = {}) => {
      if (localMockServer) {
        await new Promise((resolve) => localMockServer.close(() => resolve()));
        localMockServer = null;
      }
      localMockPort = Number(port) || 4010;
      localMockEndpoints = Array.isArray(endpoints) ? endpoints : [];

      return new Promise((resolve) => {
        const srv = http.createServer(async (req, res) => {
          res.setHeader('Access-Control-Allow-Origin', '*');
          res.setHeader('Access-Control-Allow-Methods', 'GET,POST,PUT,PATCH,DELETE,OPTIONS');
          res.setHeader('Access-Control-Allow-Headers', '*');
          if (req.method === 'OPTIONS') {
            res.writeHead(204);
            res.end();
            return;
          }
          const reqPath = (req.url || '/').split('?')[0];
          const method = (req.method || 'GET').toUpperCase();
          const match = localMockEndpoints.find(
            (ep) => String(ep.method || 'GET').toUpperCase() === method && matchMockPath(ep.path, reqPath),
          );
          if (!match) {
            res.writeHead(404, { 'Content-Type': 'application/json' });
            res.end(JSON.stringify({ mockError: 'No matching local mock endpoint', method, path: reqPath }));
            return;
          }
          const delayMs = Number(req.headers['x-mock-delay'] || 0);
          if (delayMs > 0 && delayMs <= 10_000) {
            await new Promise((r) => setTimeout(r, delayMs));
          }
          const status = Number(req.headers['x-mock-status'] || match.statusCode || 200);
          const headers = { 'Content-Type': 'application/json', ...(match.headers || {}) };
          res.writeHead(status, headers);
          res.end(typeof match.body === 'string' ? match.body : JSON.stringify(match.body ?? {}));
        });

        srv.on('error', (err) => {
          resolve({ ok: false, error: err.message });
        });
        srv.listen(localMockPort, '127.0.0.1', () => {
          localMockServer = srv;
          resolve({
            ok: true,
            port: localMockPort,
            url: `http://127.0.0.1:${localMockPort}`,
            endpointCount: localMockEndpoints.length,
          });
        });
      });
    });

    ipcMain.handle('api-open:local-mock-stop', async () => {
      if (localMockServer) {
        await new Promise((resolve) => localMockServer.close(() => resolve()));
        localMockServer = null;
      }
      return { ok: true };
    });

    ipcMain.handle('api-open:local-mock-status', async () => ({
      running: Boolean(localMockServer),
      port: localMockPort,
      url: localMockServer ? `http://127.0.0.1:${localMockPort}` : null,
      endpointCount: localMockEndpoints.length,
    }));

    function parseTsvRows(tsv) {
      const lines = String(tsv || '')
        .split(/\r?\n/)
        .filter((l) => l.length > 0);
      if (!lines.length) return [];
      const headers = lines[0].split('\t');
      return lines.slice(1).map((line) => {
        const cols = line.split('\t');
        const row = {};
        headers.forEach((h, i) => {
          row[h] = cols[i] ?? null;
        });
        return row;
      });
    }

    ipcMain.handle('api-open:db-query', async (_event, { connectionUrl, sql } = {}) => {
      const conn = String(connectionUrl || '').trim();
      const query = String(sql || '').trim();
      if (!conn) {
        return {
          ok: false,
          error: 'Local database connection URL is required (e.g. postgresql://user:pass@localhost:5432/db, mysql://root@localhost:3306/db, or sqlite:///C:/path/db.sqlite)',
        };
      }
      if (!query) {
        return { ok: false, error: 'SQL query cannot be empty' };
      }

      const start = Date.now();
      const lower = conn.toLowerCase();

      try {
        if (lower.startsWith('postgres://') || lower.startsWith('postgresql://')) {
          try {
            const { Client } = require('pg');
            const client = new Client({
              connectionString: conn,
              connectionTimeoutMillis: 10_000,
              query_timeout: 30_000,
            });
            await client.connect();
            try {
              const result = await client.query(query);
              return {
                ok: true,
                rows: Array.isArray(result.rows) ? result.rows : [],
                durationMs: Date.now() - start,
              };
            } finally {
              await client.end().catch(() => {});
            }
          } catch (pgErr) {
            if (pgErr && pgErr.code === 'MODULE_NOT_FOUND') {
              const rows = await new Promise((resolve, reject) => {
                execFile(
                  'psql',
                  [conn, '-X', '-A', '-F', '\t', '-c', query],
                  { windowsHide: true, timeout: 30_000, maxBuffer: 5 * 1024 * 1024 },
                  (err, stdout, stderr) => {
                    if (err) {
                      reject(new Error(stderr || err.message));
                      return;
                    }
                    resolve(parseTsvRows(stdout));
                  },
                );
              });
              return { ok: true, rows, durationMs: Date.now() - start };
            }
            throw pgErr;
          }
        }

        if (lower.startsWith('mysql://')) {
          const u = new URL(conn);
          const args = ['--batch', '--raw', '-h', u.hostname || '127.0.0.1'];
          if (u.port) args.push('-P', u.port);
          if (u.username) args.push('-u', decodeURIComponent(u.username));
          const dbName = u.pathname.replace(/^\/+/, '');
          if (dbName) args.push(dbName);
          args.push('-e', query);
          const env = { ...process.env };
          if (u.password) env.MYSQL_PWD = decodeURIComponent(u.password);

          const rows = await new Promise((resolve, reject) => {
            execFile(
              'mysql',
              args,
              { env, windowsHide: true, timeout: 30_000, maxBuffer: 5 * 1024 * 1024 },
              (err, stdout, stderr) => {
                if (err) {
                  reject(new Error(stderr || err.message));
                  return;
                }
                resolve(parseTsvRows(stdout));
              },
            );
          });
          return { ok: true, rows, durationMs: Date.now() - start };
        }

        if (
          lower.startsWith('sqlite:') ||
          lower.endsWith('.db') ||
          lower.endsWith('.sqlite') ||
          lower.endsWith('.sqlite3')
        ) {
          let filePath = conn.replace(/^sqlite:(\/\/)?/i, '');
          if (process.platform === 'win32' && /^\/[a-zA-Z]:/.test(filePath)) {
            filePath = filePath.slice(1);
          }
          try {
            const { DatabaseSync } = require('node:sqlite');
            const db = new DatabaseSync(filePath);
            try {
              const stmt = db.prepare(query);
              let rows = [];
              if (stmt.reader) {
                rows = stmt.all();
              } else {
                const info = stmt.run();
                rows = [{ changes: info.changes, lastInsertRowid: Number(info.lastInsertRowid) }];
              }
              return { ok: true, rows, durationMs: Date.now() - start };
            } finally {
              db.close();
            }
          } catch (sqliteErr) {
            if (sqliteErr && sqliteErr.code === 'ERR_UNKNOWN_BUILTIN_MODULE') {
              const rows = await new Promise((resolve, reject) => {
                execFile(
                  'sqlite3',
                  ['-json', filePath, query],
                  { windowsHide: true, timeout: 30_000, maxBuffer: 5 * 1024 * 1024 },
                  (err, stdout, stderr) => {
                    if (err) {
                      reject(new Error(stderr || err.message));
                      return;
                    }
                    try {
                      resolve(stdout.trim() ? JSON.parse(stdout) : []);
                    } catch {
                      resolve([{ output: stdout.trim() }]);
                    }
                  },
                );
              });
              return { ok: true, rows, durationMs: Date.now() - start };
            }
            throw sqliteErr;
          }
        }

        return {
          ok: false,
          error: 'Unsupported database URL scheme. Use postgresql://, mysql://, or sqlite://',
        };
      } catch (err) {
        return {
          ok: false,
          error: err instanceof Error ? err.message : 'Local database query failed',
        };
      }
    });

    createWindow();
    app.on('activate', () => {
      if (BrowserWindow.getAllWindows().length === 0) createWindow();
    });
  });

  app.on('window-all-closed', () => {
    if (process.platform !== 'darwin') app.quit();
  });
}
