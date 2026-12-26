<script setup lang="ts">
import { computed } from 'vue';
import { Expand, Fold, Monitor, Picture, QuestionFilled } from '@element-plus/icons-vue';
import { isDesktopAgentAvailable } from '../api/proxy';
import { useConsoleStore } from '../stores/console';
import { useSettingsStore } from '../stores/settings';
import { useWorkspaceStore } from '../stores/workspace';

defineProps<{
  cookiesActive?: boolean;
  base64Active?: boolean;
  consoleActive?: boolean;
  terminalActive?: boolean;
  supportActive?: boolean;
}>();

defineEmits<{
  (e: 'open-cookies'): void;
  (e: 'open-base64'): void;
  (e: 'toggle-console'): void;
  (e: 'toggle-terminal'): void;
  (e: 'open-support'): void;
  (e: 'open-shortcuts'): void;
}>();

const settings = useSettingsStore();
const desktopAgentActive = computed(() => isDesktopAgentAvailable());
const consoleStore = useConsoleStore();
const ws = useWorkspaceStore();

const isResponseHorizontal = computed(
  () =>
    settings.responsePosition === 'left' ||
    settings.responsePosition === 'right',
);
</script>

<template>
  <footer class="status-footer">
    <div class="footer-left">
      <button
        type="button"
        class="footer-btn"
        :title="
          settings.sidebarHidden
            ? 'Show Sidebar (Ctrl+B)'
            : 'Hide Sidebar (Ctrl+B)'
        "
        @click="settings.sidebarHidden = !settings.sidebarHidden"
      >
        <el-icon>
          <component :is="settings.sidebarHidden ? Expand : Fold" />
        </el-icon>
      </button>
      <button
        type="button"
        class="footer-status footer-btn"
        :title="
          desktopAgentActive
            ? 'Desktop Local Agent Active (No CORS, Localhost Supported)'
            : 'Interceptor Mode (click to toggle Browser / Proxy)'
        "
        @click="
          if (!desktopAgentActive) {
            settings.interceptor =
              settings.interceptor === 'proxy' ? 'browser' : 'proxy';
          }
        "
      >
        <span class="status-dot" />
        <span>{{
          desktopAgentActive
            ? 'Desktop Agent'
            : settings.interceptor === 'proxy'
              ? 'Proxy'
              : 'Browser'
        }}</span>
      </button>
      <button
        type="button"
        class="footer-btn"
        :class="{ active: cookiesActive }"
        title="Manage Cookies"
        @click="$emit('open-cookies')"
      >
        <span>Cookies</span>
      </button>
      <button
        type="button"
        class="footer-btn"
        :class="{ active: base64Active }"
        title="Base64 to Image Converter"
        @click="$emit('open-base64')"
      >
        <el-icon><Picture /></el-icon>
        <span>Base64 → Image</span>
      </button>
      <button
        type="button"
        class="footer-btn"
        :class="{ active: consoleActive }"
        title="Toggle Console"
        @click="$emit('toggle-console')"
      >
        <el-icon><Monitor /></el-icon>
        <span>
          Console{{
            consoleStore.logs.length ? ` (${consoleStore.logs.length})` : ''
          }}
        </span>
      </button>
      <button
        type="button"
        class="footer-btn"
        :class="{ active: terminalActive }"
        title="Toggle Terminal"
        @click="$emit('toggle-terminal')"
      >
        <span style="font-family: Consolas, monospace; font-weight: 700">&gt;_</span>
        <span>Terminal</span>
      </button>
      <span
        v-if="ws.isAuthenticated && ws.onlinePeers.length"
        class="footer-status"
        :title="ws.onlinePeers.map((p) => p.email).join(', ')"
      >
        <span class="status-dot" />
        <span>{{ ws.onlinePeers.length }} Online</span>
      </span>
    </div>

    <div class="footer-right">
      <button
        type="button"
        class="footer-btn"
        title="Support & Resources"
        @click="$emit('open-support')"
      >
        <el-icon><QuestionFilled /></el-icon>
        <span>Support</span>
      </button>
      <button
        type="button"
        class="footer-btn"
        title="Keyboard Shortcuts (Ctrl+/)"
        @click="$emit('open-shortcuts')"
      >
        <span>? Shortcuts</span>
      </button>
      <button
        type="button"
        class="footer-btn"
        title="Toggle Horizontal / Vertical Response Layout"
        @click="
          settings.responsePosition = isResponseHorizontal ? 'bottom' : 'right'
        "
      >
        <span>
          {{ isResponseHorizontal ? 'Vertical Layout' : 'Horizontal Layout' }}
        </span>
      </button>
    </div>
  </footer>
</template>

<style scoped>
.status-footer {
  min-height: 30px;
  height: auto;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 3px 10px;
  font-size: 11.5px;
  background: var(--ao-surface);
  border-top: 1px solid var(--ao-border);
  color: var(--ao-text-muted);
  overflow-x: auto;
  overflow-y: hidden;
  scrollbar-width: none;
}
.status-footer::-webkit-scrollbar {
  display: none;
}
.footer-left,
.footer-right {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
  white-space: nowrap;
}
.footer-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  background: transparent;
  border: 1px solid transparent;
  padding: 4px 8px;
  border-radius: 6px;
  color: var(--ao-text-muted);
  cursor: pointer;
  font-size: 11.5px;
  line-height: 1;
  white-space: nowrap;
  flex-shrink: 0;
  transition:
    color 0.15s ease,
    background-color 0.15s ease,
    border-color 0.15s ease;
}
.footer-btn:hover {
  color: var(--ao-text);
  background: var(--ao-hover);
  border-color: var(--ao-border);
}
.footer-btn.active {
  color: var(--ao-accent);
  background: color-mix(in srgb, var(--ao-accent) 12%, transparent);
  border-color: color-mix(in srgb, var(--ao-accent) 35%, transparent);
  font-weight: 600;
}
.footer-status {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
}
.status-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: #10b981;
  box-shadow: 0 0 8px rgba(16, 185, 129, 0.65);
}
</style>
