const { contextBridge, ipcRenderer } = require('electron');

contextBridge.exposeInMainWorld('apiOpenDesktop', {
  platform: process.platform,
  versions: process.versions,
  isDesktop: true,
  runtime: 'electron',
  hasNativeWindowControls: false,
  windowSnap: (xRatio, yRatio, wRatio, hRatio) =>
    ipcRenderer.invoke('api-open:window-snap', { xRatio, yRatio, wRatio, hRatio }),
  executeRequest: (payload) =>
    ipcRenderer.invoke('api-open:execute-request', payload),
  saveFile: (options) => ipcRenderer.invoke('api-open:save-file', options),
  openFile: (options) => ipcRenderer.invoke('api-open:open-file', options),
  getAppVersion: () => ipcRenderer.invoke('api-open:get-version'),
  windowMinimize: () => ipcRenderer.invoke('api-open:window-minimize'),
  windowToggleMaximize: () => ipcRenderer.invoke('api-open:window-toggle-maximize'),
  windowClose: () => ipcRenderer.invoke('api-open:window-close'),
  windowIsMaximized: () => ipcRenderer.invoke('api-open:window-is-maximized'),
  setTitleBarTheme: (theme) => ipcRenderer.invoke('api-open:set-titlebar-theme', theme),
  startOAuthLoopback: () => ipcRenderer.invoke('api-open:oauth-start'),
  openExternal: (url) => ipcRenderer.invoke('api-open:open-external', url),
  checkForUpdates: () => ipcRenderer.invoke('api-open:check-updates'),
  downloadUpdate: (payload) =>
    ipcRenderer.invoke('api-open:download-update', payload),
  onUpdateAvailable: (callback) => {
    const handler = (_event, info) => callback(info);
    ipcRenderer.on('api-open:update-available', handler);
    return () => ipcRenderer.removeListener('api-open:update-available', handler);
  },
  onUpdateProgress: (callback) => {
    const handler = (_event, progress) => callback(progress);
    ipcRenderer.on('api-open:update-progress', handler);
    return () => ipcRenderer.removeListener('api-open:update-progress', handler);
  },
  onDeepLink: (callback) => {
    const handler = (_event, url) => callback(url);
    ipcRenderer.on('api-open:deep-link', handler);
    return () => ipcRenderer.removeListener('api-open:deep-link', handler);
  },
  terminalStart: (options) => ipcRenderer.invoke('api-open:terminal-start', options),
  terminalWrite: (payload) => ipcRenderer.invoke('api-open:terminal-write', payload),
  terminalKill: (options) => ipcRenderer.invoke('api-open:terminal-kill', options),
  selectFolder: (options) => ipcRenderer.invoke('api-open:select-folder', options),
  gitExec: (payload) => ipcRenderer.invoke('api-open:git-exec', payload),
  gitSyncWrite: (payload) => ipcRenderer.invoke('api-open:git-sync-write', payload),
  gitSyncRead: (payload) => ipcRenderer.invoke('api-open:git-sync-read', payload),
  encryptSecret: (plainText) => ipcRenderer.invoke('api-open:encrypt-secret', plainText),
  decryptSecret: (payload) => ipcRenderer.invoke('api-open:decrypt-secret', payload),
  localMockStart: (payload) => ipcRenderer.invoke('api-open:local-mock-start', payload),
  localMockStop: () => ipcRenderer.invoke('api-open:local-mock-stop'),
  localMockStatus: () => ipcRenderer.invoke('api-open:local-mock-status'),
  executeDbQuery: (payload) => ipcRenderer.invoke('api-open:db-query', payload),
  onTerminalData: (callback) => {
    const handler = (_event, payload) => callback(payload);
    ipcRenderer.on('api-open:terminal-data', handler);
    return () => ipcRenderer.removeListener('api-open:terminal-data', handler);
  },
  onTerminalExit: (callback) => {
    const handler = (_event, payload) => callback(payload);
    ipcRenderer.on('api-open:terminal-exit', handler);
    return () => ipcRenderer.removeListener('api-open:terminal-exit', handler);
  },
});
