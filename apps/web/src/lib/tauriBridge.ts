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
  w.__apiOpenDispatchDeepLink = (url: string) => {
    for (const cb of deepLinkListeners) {
      try {
        cb(url);
      } catch {
        // ignore listener errors
      }
    }
  };

  const executeRequest = (payload: {
    method: string;
    url: string;
    headers?: Record<string, string>;
    body?: string;
    timeoutMs?: number;
  }) => invoke('execute_http_request', { payload });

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

  w.apiOpenDesktop = {
    isDesktop: true,
    runtime: 'tauri-rust',
    getAppVersion: () => invoke('get_app_version'),
    windowMinimize: () => invoke('window_minimize'),
    windowToggleMaximize: () => invoke('window_toggle_maximize'),
    windowClose: () => invoke('window_close'),
    windowIsMaximized: () => invoke('window_is_maximized'),
    windowStartDragging: () => invoke('window_start_dragging'),
    openExternal: (url: string) => invoke('open_external', { url }),
    startOAuthLoopback: () => invoke('start_oauth_loopback'),
    onDeepLink: (callback: (url: string) => void) => {
      deepLinkListeners.add(callback);
      return () => {
        deepLinkListeners.delete(callback);
      };
    },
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
}
