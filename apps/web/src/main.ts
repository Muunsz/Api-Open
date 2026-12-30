import { createApp } from 'vue';
import { createPinia } from 'pinia';
import 'element-plus/theme-chalk/dark/css-vars.css';
import 'element-plus/es/components/message/style/css';
import 'element-plus/es/components/message-box/style/css';
import 'element-plus/es/components/notification/style/css';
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

if ('serviceWorker' in navigator) {
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/sw.js').catch(() => undefined);
  });
}
