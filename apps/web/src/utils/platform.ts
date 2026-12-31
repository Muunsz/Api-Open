export type DetectedOs = 'win32' | 'darwin' | 'linux';

export function detectOsPlatform(): DetectedOs {
  if (typeof window !== 'undefined') {
    const bridgePlatform = (
      window as unknown as { apiOpenDesktop?: { platform?: string } }
    ).apiOpenDesktop?.platform;
    if (bridgePlatform === 'darwin' || bridgePlatform === 'linux' || bridgePlatform === 'win32') {
      return bridgePlatform;
    }
  }
  if (typeof navigator !== 'undefined') {
    const ua = `${navigator.platform || ''} ${navigator.userAgent || ''}`.toLowerCase();
    if (ua.includes('mac') || ua.includes('darwin')) return 'darwin';
    if (ua.includes('linux') || ua.includes('x11')) return 'linux';
  }
  return 'win32';
}

export function isMacOs(): boolean {
  return detectOsPlatform() === 'darwin';
}

export const modKeyLabel: string = isMacOs() ? '⌘' : 'Ctrl';

