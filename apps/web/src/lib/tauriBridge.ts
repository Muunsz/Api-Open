// Bridge that maps window.apiOpenDesktop to Tauri v2 invoke commands
// when the web app runs inside apps/desktop-rust (Tauri v2).

type TauriInvoke = (cmd: string, args?: Record<string, unknown>) => Promise<any>;

function getTauriInvoke(): TauriInvoke | null {
  const w = window as any;
  if (w.__TAURI__?.core?.invoke) {
    return w.__TAURI__.core.invoke.bind(w.__TAURI__.core);
  }
  if (w.__TAURI_INTERNALS__?.invoke) {
    return w.__TAURI_INTERNALS__.invoke.bind(w.__TAURI_INTERNALS__);
  }
  return null;
}

export function initTauriDesktopShim(): void {
  if (typeof window === 'undefined') return;
  const w = window as any;
  if (w.apiOpenDesktop) return;

  const invoke = getTauriInvoke();
  if (!invoke) return;

  const terminalDataListeners = new Set<
    (payload: { sessionId?: string; text: string; stream: 'stdout' | 'stderr' }) => void
  >();
  const terminalExitListeners = new Set<
    (payload: { sessionId?: string; code: number | null }) => void
  >();
  const terminalCwds = new Map<string, string>();
  const deepLinkListeners = new Set<(url: string) => void>();
  const updateListeners = new Set<(info: any) => void>();
  const updateProgressListeners = new Set<(progress: any) => void>();
  w.__apiOpenDispatchDeepLink = (url: string) => {
    for (const cb of deepLinkListeners) {
      try {
        cb(url);
      } catch {
        // ignore listener errors
      }
    }
  };
  w.__apiOpenDispatchUpdateProgress = (progress: any) => {
    for (const cb of updateProgressListeners) {
      try {
        cb(progress);
      } catch {
        // ignore listener errors
      }
    }
  };

  const sha256Hex = async (msg: string): Promise<string> => {
    const buf = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(msg));
    return Array.from(new Uint8Array(buf))
      .map((b) => b.toString(16).padStart(2, '0'))
      .join('');
  };

  const hmacSha256Raw = async (key: Uint8Array | string, msg: string): Promise<Uint8Array> => {
    const rawKey = typeof key === 'string' ? new TextEncoder().encode(key) : key;
    const keyBuf = rawKey.buffer.slice(rawKey.byteOffset, rawKey.byteOffset + rawKey.byteLength) as ArrayBuffer;
    const cryptoKey = await crypto.subtle.importKey(
      'raw',
      keyBuf,
      { name: 'HMAC', hash: 'SHA-256' },
      false,
      ['sign'],
    );
    const sig = await crypto.subtle.sign('HMAC', cryptoKey, new TextEncoder().encode(msg));
    return new Uint8Array(sig);
  };

  const hmacSha256Hex = async (key: Uint8Array | string, msg: string): Promise<string> => {
    const bytes = await hmacSha256Raw(key, msg);
    return Array.from(bytes)
      .map((b) => b.toString(16).padStart(2, '0'))
      .join('');
  };

  const hmacSha1Base64 = async (key: string, msg: string): Promise<string> => {
    const cryptoKey = await crypto.subtle.importKey(
      'raw',
      new TextEncoder().encode(key),
      { name: 'HMAC', hash: 'SHA-1' },
      false,
      ['sign'],
    );
    const sig = await crypto.subtle.sign('HMAC', cryptoKey, new TextEncoder().encode(msg));
    return btoa(String.fromCharCode(...new Uint8Array(sig)));
  };

  const executeRequest = async (rawPayload: any) => {
    let finalUrl = String(rawPayload?.url || '').trim();
    const headers: Record<string, string> = {};
    if (rawPayload?.headers && typeof rawPayload.headers === 'object') {
      for (const [k, v] of Object.entries(rawPayload.headers)) {
        if (k && v !== undefined && v !== null) {
          headers[k] = String(v);
        }
      }
    }

    const hasHeader = (name: string) =>
      Object.keys(headers).some((k) => k.toLowerCase() === name.toLowerCase());

    try {
      const target = new URL(finalUrl);
      if (rawPayload?.queryParams && typeof rawPayload.queryParams === 'object') {
        for (const [k, v] of Object.entries(rawPayload.queryParams)) {
          if (k) target.searchParams.set(k, v == null ? '' : String(v));
        }
      }
      if (
        rawPayload?.auth?.type === 'apikey' &&
        rawPayload.auth.apiKey?.addTo === 'query' &&
        rawPayload.auth.apiKey?.key
      ) {
        target.searchParams.set(
          rawPayload.auth.apiKey.key,
          rawPayload.auth.apiKey.value || '',
        );
      }
      finalUrl = target.toString();
    } catch {
      // keep raw URL if not yet valid
    }

    const auth = rawPayload?.auth;
    if (auth && typeof auth === 'object') {
      if (auth.type === 'bearer' && auth.bearer?.token && !hasHeader('authorization')) {
        headers['Authorization'] = `Bearer ${auth.bearer.token}`;
      } else if (auth.type === 'basic' && auth.basic && !hasHeader('authorization')) {
        const creds = btoa(
          unescape(
            encodeURIComponent(
              `${auth.basic.username || ''}:${auth.basic.password || ''}`,
            ),
          ),
        );
        headers['Authorization'] = `Basic ${creds}`;
      } else if (
        auth.type === 'apikey' &&
        auth.apiKey?.addTo !== 'query' &&
        auth.apiKey?.key &&
        !hasHeader(auth.apiKey.key)
      ) {
        headers[auth.apiKey.key] = auth.apiKey.value || '';
      } else if (auth.type === 'oauth2' && auth.oauth2?.accessToken && !hasHeader('authorization')) {
        const prefix = auth.oauth2.headerPrefix || 'Bearer';
        headers['Authorization'] = `${prefix} ${auth.oauth2.accessToken}`;
      } else if (auth.type === 'aws' && auth.aws?.accessKeyId && auth.aws?.secretAccessKey && !hasHeader('authorization')) {
        try {
          const parsedUrl = new URL(finalUrl);
          const now = new Date();
          const amzDate = now.toISOString().replace(/[:-]|\.\d{3}/g, '');
          const dateStamp = amzDate.slice(0, 8);
          const region = auth.aws.region || 'us-east-1';
          const service = auth.aws.service || 'execute-api';
          headers['X-Amz-Date'] = amzDate;
          if (auth.aws.sessionToken) headers['X-Amz-Security-Token'] = auth.aws.sessionToken;
          const bodyText = typeof rawPayload?.body === 'string' ? rawPayload.body : '';
          const payloadHash = await sha256Hex(bodyText);
          const signedHdrKeys = Object.keys(headers).map((k) => k.toLowerCase()).sort();
          const canonicalHeaders = signedHdrKeys
            .map((k) => `${k}:${headers[Object.keys(headers).find((orig) => orig.toLowerCase() === k)!].trim()}\n`)
            .join('');
          const signedHeaders = signedHdrKeys.join(';');
          const canonicalQuery = Array.from(parsedUrl.searchParams.entries())
            .sort(([a], [b]) => a.localeCompare(b))
            .map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(v)}`)
            .join('&');
          const canonicalReq = [
            String(rawPayload?.method || 'GET').toUpperCase(),
            parsedUrl.pathname || '/',
            canonicalQuery,
            canonicalHeaders,
            signedHeaders,
            payloadHash,
          ].join('\n');
          const scope = `${dateStamp}/${region}/${service}/aws4_request`;
          const stringToSign = ['AWS4-HMAC-SHA256', amzDate, scope, await sha256Hex(canonicalReq)].join('\n');
          const kDate = await hmacSha256Raw(`AWS4${auth.aws.secretAccessKey}`, dateStamp);
          const kRegion = await hmacSha256Raw(kDate, region);
          const kService = await hmacSha256Raw(kRegion, service);
          const kSigning = await hmacSha256Raw(kService, 'aws4_request');
          const sig = await hmacSha256Hex(kSigning, stringToSign);
          headers['Authorization'] =
            `AWS4-HMAC-SHA256 Credential=${auth.aws.accessKeyId}/${scope}, SignedHeaders=${signedHeaders}, Signature=${sig}`;
        } catch {
          // fallback if URL invalid
        }
      } else if (auth.type === 'oauth1' && auth.oauth1?.consumerKey && !hasHeader('authorization')) {
        try {
          const parsedUrl = new URL(finalUrl);
          const nonce = Math.random().toString(36).slice(2) + Date.now().toString(36);
          const timestamp = Math.floor(Date.now() / 1000).toString();
          const sigMethod = auth.oauth1.signatureMethod || 'HMAC-SHA1';
          const oauthParams: Record<string, string> = {
            oauth_consumer_key: auth.oauth1.consumerKey,
            oauth_nonce: nonce,
            oauth_signature_method: sigMethod,
            oauth_timestamp: timestamp,
            oauth_version: '1.0',
            ...(auth.oauth1.token ? { oauth_token: auth.oauth1.token } : {}),
          };
          const allParams = new URLSearchParams(parsedUrl.searchParams);
          for (const [k, v] of Object.entries(oauthParams)) allParams.set(k, v);
          const paramStr = Array.from(allParams.entries())
            .sort(([a], [b]) => a.localeCompare(b))
            .map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(v)}`)
            .join('&');
          const baseUrl = `${parsedUrl.origin}${parsedUrl.pathname}`;
          const baseStr = `${String(rawPayload?.method || 'GET').toUpperCase()}&${encodeURIComponent(baseUrl)}&${encodeURIComponent(paramStr)}`;
          const signingKey = `${encodeURIComponent(auth.oauth1.consumerSecret || '')}&${encodeURIComponent(auth.oauth1.tokenSecret || '')}`;
          const sig =
            sigMethod === 'PLAINTEXT'
              ? signingKey
              : await hmacSha1Base64(signingKey, baseStr);
          oauthParams.oauth_signature = sig;
          headers['Authorization'] =
            'OAuth ' +
            Object.entries(oauthParams)
              .map(([k, v]) => `${k}="${encodeURIComponent(v)}"`)
              .join(', ');
        } catch {
          // ignore
        }
      } else if (auth.type === 'hawk' && auth.hawk?.id && auth.hawk?.key && !hasHeader('authorization')) {
        try {
          const parsedUrl = new URL(finalUrl);
          const ts = Math.floor(Date.now() / 1000).toString();
          const nonce = Math.random().toString(36).slice(2, 10);
          const port = parsedUrl.port || (parsedUrl.protocol === 'https:' ? '443' : '80');
          const normalized = `hawk.1.header\n${ts}\n${nonce}\n${String(rawPayload?.method || 'GET').toUpperCase()}\n${parsedUrl.pathname}${parsedUrl.search}\n${parsedUrl.hostname}\n${port}\n\n\n`;
          const macBytes = await hmacSha256Raw(auth.hawk.key, normalized);
          const macB64 = btoa(String.fromCharCode(...macBytes));
          headers['Authorization'] = `Hawk id="${auth.hawk.id}", ts="${ts}", nonce="${nonce}", mac="${macB64}"`;
        } catch {
          // ignore
        }
      }
    }

    let bodyStr: string | undefined;
    const rawBody = rawPayload?.body;
    if (typeof rawBody === 'string') {
      bodyStr = rawBody;
    } else if (rawBody && typeof rawBody === 'object') {
      if (rawBody.mode === 'raw') {
        bodyStr = typeof rawBody.raw === 'string' ? rawBody.raw : '';
        if (bodyStr && !hasHeader('content-type')) {
          const ctMap: Record<string, string> = {
            json: 'application/json',
            xml: 'application/xml',
            html: 'text/html',
            javascript: 'application/javascript',
            text: 'text/plain',
          };
          headers['Content-Type'] = ctMap[rawBody.rawType || 'json'] || 'text/plain';
        }
      } else if (rawBody.mode === 'graphql') {
        let vars: unknown = undefined;
        try {
          if (rawBody.graphql?.variables?.trim()) {
            vars = JSON.parse(rawBody.graphql.variables);
          }
        } catch {
          vars = rawBody.graphql?.variables;
        }
        bodyStr = JSON.stringify({
          query: rawBody.graphql?.query || '',
          ...(vars !== undefined ? { variables: vars } : {}),
        });
        if (!hasHeader('content-type')) {
          headers['Content-Type'] = 'application/json';
        }
      } else if (rawBody.mode === 'urlencoded' && Array.isArray(rawBody.urlencoded)) {
        const params = new URLSearchParams();
        for (const row of rawBody.urlencoded) {
          if (row?.enabled !== false && row?.key) {
            params.append(String(row.key), String(row.value ?? ''));
          }
        }
        bodyStr = params.toString();
        if (!hasHeader('content-type')) {
          headers['Content-Type'] = 'application/x-www-form-urlencoded';
        }
      } else if (rawBody.mode === 'formdata' && Array.isArray(rawBody.formdata)) {
        const boundary = `----ApiOpenBoundary${Date.now().toString(16)}`;
        const parts: string[] = [];
        for (const row of rawBody.formdata) {
          if (row?.enabled !== false && row?.key) {
            parts.push(
              `--${boundary}\r\nContent-Disposition: form-data; name="${String(row.key).replace(/"/g, '\\"')}"\r\n\r\n${String(row.value ?? '')}\r\n`,
            );
          }
        }
        parts.push(`--${boundary}--\r\n`);
        bodyStr = parts.join('');
        if (!hasHeader('content-type')) {
          headers['Content-Type'] = `multipart/form-data; boundary=${boundary}`;
        }
      }
    }

    return invoke('execute_http_request', {
      payload: {
        method: String(rawPayload?.method || 'GET'),
        url: finalUrl,
        headers,
        body: bodyStr ?? null,
        timeoutMs: typeof rawPayload?.timeoutMs === 'number' ? rawPayload.timeoutMs : 15000,
        followRedirects: rawPayload?.followRedirects !== false,
        maxRedirects: typeof rawPayload?.maxRedirects === 'number' ? rawPayload.maxRedirects : 10,
        verifySsl: rawPayload?.verifySsl !== false,
        clientCert: rawPayload?.clientCert || null,
        tunnelProxy: rawPayload?.tunnelProxy || null,
      },
    });
  };

  const executeDbQuery = async (payload: {
    connectionUrl?: string;
    sql: string;
  }) => {
    const start = performance.now();
    try {
      const res = await invoke('local_db_query', {
        connectionUrl: payload.connectionUrl || '',
        sql: payload.sql,
      });
      if (!res?.ok) {
        return {
          ok: false,
          error: res?.stderr || 'Local database query failed',
          durationMs: Math.round(performance.now() - start),
        };
      }
      let rows: unknown[] = [];
      const raw = String(res.stdout || '').trim();
      if (raw.startsWith('[') || raw.startsWith('{')) {
        const parsed = JSON.parse(raw);
        rows = Array.isArray(parsed) ? parsed : [parsed];
      } else if (raw) {
        rows = raw.split(/\r?\n/).map((line) => ({ result: line }));
      }
      return {
        ok: true,
        rows,
        durationMs: Math.round(performance.now() - start),
      };
    } catch (err: any) {
      return {
        ok: false,
        error: err?.message || String(err),
        durationMs: Math.round(performance.now() - start),
      };
    }
  };

  const ua = `${navigator.platform || ''} ${navigator.userAgent || ''}`.toLowerCase();
  const detectedPlatform = ua.includes('mac') || ua.includes('darwin')
    ? 'darwin'
    : ua.includes('linux')
      ? 'linux'
      : 'win32';

  w.apiOpenDesktop = {
    isDesktop: true,
    runtime: 'tauri-rust',
    platform: detectedPlatform,
    hasNativeWindowControls: false,
    getAppVersion: () => invoke('get_app_version'),
    checkForUpdates: () => invoke('check_for_updates'),
    downloadUpdate: (payload: { url: string; fileName?: string; mode?: string }) =>
      invoke('download_and_install_update', {
        url: payload.url,
        fileName: payload.fileName ?? null,
      }),
    onUpdateAvailable: (callback: (info: any) => void) => {
      updateListeners.add(callback);
      return () => {
        updateListeners.delete(callback);
      };
    },
    onUpdateProgress: (callback: (progress: any) => void) => {
      updateProgressListeners.add(callback);
      return () => {
        updateProgressListeners.delete(callback);
      };
    },
    windowMinimize: () => invoke('window_minimize'),
    windowToggleMaximize: () => invoke('window_toggle_maximize'),
    windowClose: () => invoke('window_close'),
    windowIsMaximized: () => invoke('window_is_maximized'),
    windowStartDragging: () => invoke('window_start_dragging'),
    windowSnap: (xRatio: number, yRatio: number, wRatio: number, hRatio: number) =>
      invoke('window_snap', { xRatio, yRatio, wRatio, hRatio }),
    openExternal: (url: string) => invoke('open_external', { url }),
    startOAuthLoopback: () => invoke('start_oauth_loopback'),
    onDeepLink: (callback: (url: string) => void) => {
      deepLinkListeners.add(callback);
      return () => {
        deepLinkListeners.delete(callback);
      };
    },
    saveFile: (opts: { defaultName?: string; content: string }) =>
      invoke('save_file', { defaultName: opts?.defaultName, content: opts?.content ?? '' }),
    openFile: (opts?: { title?: string }) =>
      invoke('open_file', { title: opts?.title }),
    encryptSecret: (plain: string) => invoke('encrypt_secret', { plain }),
    decryptSecret: (cipher: string) => invoke('decrypt_secret', { cipher }),
    executeRequest,
    executeHttpRequest: executeRequest,
    executeDbQuery,
    localDbQuery: executeDbQuery,
    runTerminalCommand: (payload: { command: string; cwd?: string }) =>
      invoke('run_shell_command', {
        cwd: payload.cwd || '.',
        command: payload.command,
      }),
    gitExec: (payload: { args: string[]; cwd?: string }) =>
      invoke('git_exec', {
        cwd: payload.cwd || '.',
        args: payload.args,
      }),
    selectFolder: (opts?: { title?: string; defaultPath?: string }) =>
      invoke('select_folder', { title: opts?.title }),
    gitSyncWrite: (payload: {
      folderPath: string;
      files: Array<{ name: string; content: string }>;
    }) => invoke('git_sync_write', payload),
    gitSyncRead: (payload: { folderPath: string }) =>
      invoke('git_sync_read', payload),
    localMockStart: (payload: {
      port?: number;
      endpoints: Array<{
        method: string;
        path: string;
        statusCode?: number;
        body?: string;
      }>;
    }) => invoke('local_mock_start', payload),
    localMockStop: () => invoke('local_mock_stop'),
    terminalStart: async (opts?: { sessionId?: string; cwd?: string }) => {
      const sid = opts?.sessionId || `term-${Date.now()}`;
      const cwd = opts?.cwd || '.';
      terminalCwds.set(sid, cwd);
      return { ok: true, sessionId: sid, shell: 'Tauri Shell', cwd };
    },
    terminalWrite: async (
      payload: { sessionId?: string; input: string } | string,
    ) => {
      const sid = typeof payload === 'string' ? 'default' : payload.sessionId || 'default';
      const cmd = (typeof payload === 'string' ? payload : payload.input).trim();
      if (!cmd) return { ok: true };
      const cwd = terminalCwds.get(sid) || '.';
      const res = await invoke('run_shell_command', { cwd, command: cmd });
      if (res?.stdout) {
        terminalDataListeners.forEach((cb) =>
          cb({ sessionId: sid, text: res.stdout, stream: 'stdout' }),
        );
      }
      if (res?.stderr) {
        terminalDataListeners.forEach((cb) =>
          cb({ sessionId: sid, text: res.stderr, stream: 'stderr' }),
        );
      }
      return { ok: Boolean(res?.ok), error: res?.stderr || undefined };
    },
    terminalKill: async (opts?: { sessionId?: string }) => {
      const sid = opts?.sessionId || 'default';
      terminalCwds.delete(sid);
      terminalExitListeners.forEach((cb) => cb({ sessionId: sid, code: 0 }));
      return { ok: true };
    },
    onTerminalData: (
      cb: (payload: { sessionId?: string; text: string; stream: 'stdout' | 'stderr' }) => void,
    ) => {
      terminalDataListeners.add(cb);
      return () => terminalDataListeners.delete(cb);
    },
    onTerminalExit: (
      cb: (payload: { sessionId?: string; code: number | null }) => void,
    ) => {
      terminalExitListeners.add(cb);
      return () => terminalExitListeners.delete(cb);
    },
  };

  invoke('get_pending_deep_link')
    .then((url: unknown) => {
      if (typeof url === 'string' && url) {
        w.__apiOpenDispatchDeepLink?.(url);
      }
    })
    .catch(() => undefined);
}
