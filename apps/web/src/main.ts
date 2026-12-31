import { createApp } from 'vue';
import { createPinia } from 'pinia';
import { ElLoading } from 'element-plus';
import 'element-plus/dist/index.css';
import 'element-plus/theme-chalk/dark/css-vars.css';
import * as ElementPlusIconsVue from '@element-plus/icons-vue';
import '@keenthemes/ktui';
import '@keenthemes/ktui/dist/styles.css';
import './styles/theme.css';
import './styles/workspace.css';
import './styles/modals.css';
import App from './App.vue';
import { useConsoleStore } from './stores/console';
import { initTauriDesktopShim } from './lib/tauriBridge';

initTauriDesktopShim();

const app = createApp(App);

for (const [key, component] of Object.entries(ElementPlusIconsVue)) {
  app.component(key, component);
}

const pinia = createPinia();
app.use(pinia);
app.directive('loading', ElLoading.directive);

app.config.errorHandler = (err, _instance, info) => {
  const msg = err instanceof Error ? err.message : String(err);
  try {
    useConsoleStore(pinia).addLog({
      type: 'error',
      message: `[UI Error: ${info}] ${msg}`,
    });
  } catch {
    // ignore
  }
  console.error('[Api-Open UI Error]', info, err);
};

window.addEventListener('unhandledrejection', (event) => {
  const msg =
    event.reason instanceof Error
      ? event.reason.message
      : String(event.reason ?? 'Unhandled promise rejection');
  try {
    useConsoleStore(pinia).addLog({
      type: 'error',
      message: `[Unhandled Rejection] ${msg}`,
    });
  } catch {
    // ignore
  }
});

app.mount('#app');

if (typeof document !== 'undefined') {
  document.addEventListener(
    'wheel',
    (e: WheelEvent) => {
      if (e.deltaY === 0 || e.deltaX !== 0 || e.ctrlKey || e.metaKey) return;
      let el = e.target as HTMLElement | null;
      while (el && el !== document.body && el !== document.documentElement) {
        const style = window.getComputedStyle(el);
        const canOverflowX =
          style.overflowX === 'auto' ||
          style.overflowX === 'scroll' ||
          el.classList.contains('el-tabs__nav-scroll');
        const hasHorizontalOverflow = el.scrollWidth > el.clientWidth + 2;
        const hasVerticalOverflow =
          el.scrollHeight > el.clientHeight + 2 &&
          (style.overflowY === 'auto' || style.overflowY === 'scroll');
        if (canOverflowX && hasHorizontalOverflow && !hasVerticalOverflow) {
          el.scrollLeft += e.deltaY;
          e.preventDefault();
          return;
        }
        el = el.parentElement;
      }
    },
    { passive: false },
  );
}

if ('serviceWorker' in navigator) {
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/sw.js').catch(() => undefined);
  });
}
