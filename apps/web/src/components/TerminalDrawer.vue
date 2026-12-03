<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from 'vue';
import { FolderOpened, Plus, Close } from '@element-plus/icons-vue';
import { useWorkspaceStore } from '../stores/workspace';

const props = defineProps<{
  visible: boolean;
}>();

const emit = defineEmits<{
  (e: 'update:visible', val: boolean): void;
}>();

interface TerminalBridge {
  isDesktop?: boolean;
  terminalStart?: (opts?: { sessionId?: string; cwd?: string }) => Promise<{
    ok: boolean;
    sessionId?: string;
    shell: string;
    cwd: string;
  }>;
  terminalWrite?: (
    payload: { sessionId?: string; input: string } | string,
  ) => Promise<{ ok: boolean; error?: string }>;
  terminalKill?: (opts?: { sessionId?: string }) => Promise<{ ok: boolean }>;
  selectFolder?: (opts?: { title?: string; defaultPath?: string }) => Promise<{
    canceled: boolean;
    path: string | null;
  }>;
  onTerminalData?: (
    cb: (payload: {
      sessionId?: string;
      text: string;
      stream: 'stdout' | 'stderr';
    }) => void,
  ) => () => void;
  onTerminalExit?: (
    cb: (payload: { sessionId?: string; code: number | null }) => void,
  ) => () => void;
}

interface AnsiSegment {
  text: string;
  color?: string;
  bold?: boolean;
  dim?: boolean;
}

interface TerminalTab {
  id: string;
  title: string;
  shellLabel: string;
  cwd: string;
  started: boolean;
  outputText: string;
}

const ANSI_COLORS: Record<number, string> = {
  30: '#475569',
  31: '#f87171',
  32: '#4ade80',
  33: '#facc15',
  34: '#60a5fa',
  35: '#c084fc',
  36: '#22d3ee',
  37: '#e2e8f0',
  90: '#94a3b8',
  91: '#fca5a5',
  92: '#86efac',
  93: '#fde047',
  94: '#93c5fd',
  95: '#d8b4fe',
  96: '#67e8f9',
  97: '#ffffff',
};

function parseAnsiSegments(raw: string): AnsiSegment[] {
  if (!raw) return [];
  const regex = /\x1b\[([0-9;]*)m/g;
  const segments: AnsiSegment[] = [];
  let lastIndex = 0;
  let color: string | undefined;
  let bold = false;
  let dim = false;

  for (const match of raw.matchAll(regex)) {
    const idx = match.index ?? 0;
    if (idx > lastIndex) {
      segments.push({
        text: raw.slice(lastIndex, idx),
        color,
        bold,
        dim,
      });
    }
    const codes = (match[1] || '0')
      .split(';')
      .map((n) => Number.parseInt(n || '0', 10));
    for (const code of codes) {
      if (code === 0) {
        color = undefined;
        bold = false;
        dim = false;
      } else if (code === 1) {
        bold = true;
      } else if (code === 2) {
        dim = true;
      } else if (code === 22) {
        bold = false;
        dim = false;
      } else if (code === 39) {
        color = undefined;
      } else if (ANSI_COLORS[code]) {
        color = ANSI_COLORS[code];
      }
    }
    lastIndex = idx + match[0].length;
  }

  if (lastIndex < raw.length) {
    segments.push({
      text: raw.slice(lastIndex),
      color,
      bold,
      dim,
    });
  }
  return segments;
}

const HISTORY_STORAGE_KEY = 'api-open:terminal-history';
function loadHistory(): string[] {
  try {
    const raw = localStorage.getItem(HISTORY_STORAGE_KEY);
    const parsed = raw ? JSON.parse(raw) : [];
    return Array.isArray(parsed)
      ? parsed.filter((x): x is string => typeof x === 'string').slice(0, 100)
      : [];
  } catch {
    return [];
  }
}

const bridge = (window as unknown as { apiOpenDesktop?: TerminalBridge })
  .apiOpenDesktop;
const isDesktop = Boolean(bridge?.isDesktop && bridge?.terminalStart);

const ws = useWorkspaceStore();

let tabCounter = 1;
function createTabState(cwd = ''): TerminalTab {
  const num = tabCounter++;
  return {
    id: `term-${num}-${Date.now()}`,
    title: `Terminal ${num}`,
    shellLabel: isDesktop ? 'Starting...' : 'Web Shell',
    cwd,
    started: false,
    outputText: '',
  };
}

const termTabs = ref<TerminalTab[]>([createTabState()]);
const activeTabId = ref(termTabs.value[0].id);
const activeTab = computed(
  () => termTabs.value.find((t) => t.id === activeTabId.value) || termTabs.value[0],
);
const renderedSegments = computed(() =>
  parseAnsiSegments(activeTab.value?.outputText || ''),
);

const drawerHeight = ref(280);
const isResizing = ref(false);
const commandInput = ref('');
const commandHistory = ref<string[]>(loadHistory());
const historyIndex = ref(-1);
const outputPreRef = ref<HTMLElement | null>(null);
const inputRef = ref<HTMLInputElement | null>(null);

let cleanupData: (() => void) | null = null;
let cleanupExit: (() => void) | null = null;

function appendOutputTo(tabId: string, text: string) {
  const tab = termTabs.value.find((t) => t.id === tabId);
  if (!tab) return;
  tab.outputText += text;
  if (tab.outputText.length > 120_000) {
    tab.outputText = tab.outputText.slice(-100_000);
  }
  if (tab.id === activeTabId.value) {
    nextTick(() => {
      if (outputPreRef.value) {
        outputPreRef.value.scrollTop = outputPreRef.value.scrollHeight;
      }
    });
  }
}

function attachListeners() {
  if (!cleanupData && bridge?.onTerminalData) {
    cleanupData = bridge.onTerminalData((payload) => {
      const targetId = payload.sessionId || activeTabId.value;
      appendOutputTo(targetId, payload.text);
    });
  }
  if (!cleanupExit && bridge?.onTerminalExit) {
    cleanupExit = bridge.onTerminalExit((payload) => {
      const targetId = payload.sessionId || activeTabId.value;
      const tab = termTabs.value.find((t) => t.id === targetId);
      if (tab) {
        tab.started = false;
      }
      appendOutputTo(
        targetId,
        `\n[Process exited with code ${payload.code ?? 0}]\n`,
      );
    });
  }
}

async function initDesktopShell(tab: TerminalTab) {
  if (!isDesktop || !bridge?.terminalStart) {
    if (!tab.outputText) {
      appendOutputTo(
        tab.id,
        'Api-Open Web Terminal (type "help" for built-in commands).\nFull OS PowerShell/Bash shell is available in Api-Open Desktop (Electron).\n\n',
      );
    }
    return;
  }

  attachListeners();
  const res = await bridge.terminalStart({
    sessionId: tab.id,
    cwd: tab.cwd || undefined,
  });
  if (res.ok) {
    tab.shellLabel = `${res.shell}`;
    tab.cwd = res.cwd;
    tab.started = true;
    appendOutputTo(tab.id, `[${res.shell}] ${res.cwd}\n`);
  }
}

watch(
  () => props.visible,
  async (val) => {
    if (val) {
      if (!activeTab.value.started) {
        await initDesktopShell(activeTab.value);
      }
      await nextTick();
      inputRef.value?.focus();
    }
  },
);

async function addTerminalTab() {
  const tab = createTabState(activeTab.value?.cwd || '');
  termTabs.value.push(tab);
  activeTabId.value = tab.id;
  await initDesktopShell(tab);
  await nextTick();
  inputRef.value?.focus();
}

async function closeTerminalTab(tabId: string) {
  if (termTabs.value.length <= 1) return;
  if (isDesktop && bridge?.terminalKill) {
    await bridge.terminalKill({ sessionId: tabId });
  }
  const idx = termTabs.value.findIndex((t) => t.id === tabId);
  termTabs.value = termTabs.value.filter((t) => t.id !== tabId);
  if (activeTabId.value === tabId) {
    const next = termTabs.value[Math.max(0, idx - 1)] || termTabs.value[0];
    activeTabId.value = next.id;
  }
}

async function restartShell() {
  const tab = activeTab.value;
  if (!tab) return;
  tab.outputText = '';
  tab.started = false;
  if (isDesktop && bridge?.terminalKill) {
    await bridge.terminalKill({ sessionId: tab.id });
  }
  await initDesktopShell(tab);
  inputRef.value?.focus();
}

async function pickWorkingDirectory() {
  if (!bridge?.selectFolder) return;
  const tab = activeTab.value;
  if (!tab) return;
  const res = await bridge.selectFolder({
    title: 'Select Terminal Working Directory',
    defaultPath: tab.cwd || undefined,
  });
  if (res.canceled || !res.path) return;
  tab.cwd = res.path;
  await restartShell();
}

async function runBuiltInWebCommand(raw: string) {
  const tab = activeTab.value;
  if (!tab) return;
  appendOutputTo(tab.id, `$ ${raw}\n`);
  const parts = raw.trim().split(/\s+/);
  const cmd = (parts[0] || '').toLowerCase();
  const arg = parts.slice(1).join(' ');

  if (cmd === 'clear' || cmd === 'cls') {
    tab.outputText = '';
    return;
  }
  if (cmd === 'help') {
    appendOutputTo(
      tab.id,
      [
        'Built-in Web Terminal commands:',
        '  help             Show this help message',
        '  clear / cls      Clear terminal output',
        '  env              List active environment variables',
        '  date             Show current local date/time',
        '  curl <url>       Fetch a GET URL using browser fetch',
        '  (Desktop app runs real PowerShell/Bash commands with ANSI colors)',
        '',
      ].join('\n'),
    );
    return;
  }
  if (cmd === 'date') {
    appendOutputTo(tab.id, `${new Date().toString()}\n`);
    return;
  }
  if (cmd === 'env') {
    const activeEnv = ws.environments.find(
      (e) => e.id === ws.activeEnvId,
    );
    if (!activeEnv) {
      appendOutputTo(tab.id, 'No active environment selected.\n');
      return;
    }
    const vars = activeEnv.variables || [];
    appendOutputTo(tab.id, `Environment: ${activeEnv.name}\n`);
    for (const v of vars) {
      appendOutputTo(tab.id, `  ${v.key}=${v.value}\n`);
    }
    return;
  }
  if (cmd === 'curl' && arg) {
    try {
      const res = await fetch(arg);
      const body = await res.text();
      appendOutputTo(
        tab.id,
        `HTTP ${res.status} ${res.statusText}\n${body.slice(0, 2000)}\n`,
      );
    } catch (err) {
      appendOutputTo(
        tab.id,
        `Error: ${err instanceof Error ? err.message : 'Request failed'}\n`,
      );
    }
    return;
  }
  appendOutputTo(
    tab.id,
    `Command "${cmd}" is not available in Web mode. Use Api-Open Desktop for local OS shell commands.\n`,
  );
}

async function submitCommand() {
  const raw = commandInput.value;
  if (!raw.trim()) return;
  const tab = activeTab.value;
  if (!tab) return;

  const updatedHistory = [
    raw,
    ...commandHistory.value.filter((h) => h !== raw),
  ].slice(0, 100);
  commandHistory.value = updatedHistory;
  try {
    localStorage.setItem(HISTORY_STORAGE_KEY, JSON.stringify(updatedHistory));
  } catch {
    // ignore quota errors
  }
  historyIndex.value = -1;
  commandInput.value = '';

  if (isDesktop && bridge?.terminalWrite) {
    if (!tab.started) {
      await initDesktopShell(tab);
    }
    appendOutputTo(tab.id, `> ${raw}\n`);
    await bridge.terminalWrite({ sessionId: tab.id, input: `${raw}\n` });
    return;
  }

  await runBuiltInWebCommand(raw);
}

function handleInputKeydown(e: KeyboardEvent) {
  if (e.key === 'ArrowUp') {
    e.preventDefault();
    if (!commandHistory.value.length) return;
    const nextIdx = Math.min(
      commandHistory.value.length - 1,
      historyIndex.value + 1,
    );
    historyIndex.value = nextIdx;
    commandInput.value = commandHistory.value[nextIdx] || '';
  } else if (e.key === 'ArrowDown') {
    e.preventDefault();
    if (historyIndex.value <= 0) {
      historyIndex.value = -1;
      commandInput.value = '';
    } else {
      historyIndex.value -= 1;
      commandInput.value = commandHistory.value[historyIndex.value] || '';
    }
  } else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'l') {
    e.preventDefault();
    if (activeTab.value) activeTab.value.outputText = '';
  } else if (
    (e.ctrlKey || e.metaKey) &&
    e.key.toLowerCase() === 'c' &&
    !window.getSelection()?.toString()
  ) {
    if (isDesktop && bridge?.terminalWrite && activeTab.value) {
      bridge.terminalWrite({ sessionId: activeTab.value.id, input: '\x03' });
    }
  }
}

function startResize(e: MouseEvent) {
  e.preventDefault();
  const startY = e.clientY;
  const startH = drawerHeight.value;
  const maxH = Math.max(240, window.innerHeight - 40);
  isResizing.value = true;
  document.body.style.userSelect = 'none';
  document.body.style.cursor = 'ns-resize';

  const onMove = (ev: MouseEvent) => {
    const delta = startY - ev.clientY;
    drawerHeight.value = Math.round(
      Math.min(maxH, Math.max(140, startH + delta)),
    );
  };
  const onUp = () => {
    isResizing.value = false;
    document.body.style.userSelect = '';
    document.body.style.cursor = '';
    window.removeEventListener('mousemove', onMove);
    window.removeEventListener('mouseup', onUp);
  };
  window.addEventListener('mousemove', onMove);
  window.addEventListener('mouseup', onUp);
}

function toggleMaximize() {
  const expanded = Math.round(window.innerHeight * 0.72);
  drawerHeight.value =
    drawerHeight.value >= expanded - 20 ? 280 : expanded;
}

const quickCommands = computed(() =>
  isDesktop
    ? ['git status', 'git branch', 'ls', 'node -v', 'npm test']
    : ['help', 'env', 'date', 'clear'],
);

async function runQuickCommand(cmd: string) {
  commandInput.value = cmd;
  await submitCommand();
  inputRef.value?.focus();
}

onUnmounted(() => {
  cleanupData?.();
  cleanupExit?.();
});
</script>

<template>
  <el-drawer
    :model-value="visible"
    direction="btt"
    :size="`${drawerHeight}px`"
    class="terminal-drawer"
    @update:model-value="emit('update:visible', $event)"
  >
    <template #header>
      <div
        class="term-resize-handle"
        :class="{ active: isResizing }"
        title="Drag to resize terminal height"
        @mousedown="startResize"
      />
      <div class="term-header-row">
        <div class="term-header-left">
          <span class="term-status-dot" :class="{ active: activeTab?.started || !isDesktop }" />
          <span class="term-title">&gt;_ Terminal</span>
          <span class="term-shell-badge">{{ activeTab?.shellLabel }}</span>
          <span
            v-if="activeTab?.cwd"
            class="term-cwd"
            :title="activeTab.cwd"
          >
            {{ activeTab.cwd }}
          </span>
          <div class="term-tabs">
            <button
              v-for="t in termTabs"
              :key="t.id"
              type="button"
              class="term-tab-pill"
              :class="{ active: t.id === activeTabId }"
              @click="activeTabId = t.id"
            >
              <span>{{ t.title }}</span>
              <el-icon
                v-if="termTabs.length > 1"
                class="term-tab-close"
                @click.stop="closeTerminalTab(t.id)"
              >
                <Close />
              </el-icon>
            </button>
            <button
              type="button"
              class="term-tab-add"
              title="New Terminal Tab"
              @click="addTerminalTab"
            >
              <el-icon><Plus /></el-icon>
            </button>
          </div>
        </div>
        <div class="term-actions">
          <el-button
            v-if="isDesktop"
            size="small"
            plain
            title="Select Working Directory"
            @click="pickWorkingDirectory"
          >
            <el-icon style="margin-right: 4px"><FolderOpened /></el-icon>
            Folder
          </el-button>
          <el-button
            size="small"
            plain
            @click="if (activeTab) activeTab.outputText = '';"
          >
            Clear
          </el-button>
          <el-button size="small" plain @click="restartShell">Restart</el-button>
          <el-button
            size="small"
            plain
            title="Toggle Maximize / Restore"
            @click="toggleMaximize"
          >
            {{ drawerHeight > 420 ? 'Restore' : 'Maximize' }}
          </el-button>
        </div>
      </div>
    </template>

    <div class="term-body" @click="inputRef?.focus()">
      <pre ref="outputPreRef" class="term-output"><span
        v-for="(seg, idx) in renderedSegments"
        :key="idx"
        :style="{
          color: seg.color || undefined,
          fontWeight: seg.bold ? '700' : undefined,
          opacity: seg.dim ? 0.72 : undefined,
        }"
      >{{ seg.text }}</span></pre>
      <div class="term-quick-bar" @click.stop>
        <span class="term-quick-label">Quick:</span>
        <button
          v-for="cmd in quickCommands"
          :key="cmd"
          type="button"
          class="term-quick-chip"
          @click="runQuickCommand(cmd)"
        >
          {{ cmd }}
        </button>
      </div>
      <form class="term-input-row" @submit.prevent="submitCommand">
        <span class="term-prompt">
          {{ isDesktop ? 'PS' : '$' }}
          <span v-if="activeTab?.cwd" class="term-prompt-cwd">
            {{ activeTab.cwd.split(/[/\\]/).filter(Boolean).pop() || activeTab.cwd }}
          </span>
          <span class="term-prompt-arrow">&gt;</span>
        </span>
        <input
          ref="inputRef"
          v-model="commandInput"
          type="text"
          class="term-input"
          :placeholder="
            isDesktop
              ? 'Type a shell command (e.g. git status, npm run dev, ls)...'
              : 'Type help, env, curl <url>, or clear...'
          "
          autocomplete="off"
          spellcheck="false"
          @keydown="handleInputKeydown"
        />
      </form>
    </div>
  </el-drawer>
</template>

<style scoped>
:deep(.el-drawer__header) {
  margin-bottom: 0;
  padding: 8px 14px;
  border-bottom: 1px solid var(--ao-border);
  background: var(--ao-surface);
}
:deep(.el-drawer__body) {
  padding: 0;
  display: flex;
  flex-direction: column;
  min-height: 0;
}
.term-resize-handle {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  height: 5px;
  cursor: ns-resize;
}
.term-resize-handle:hover,
.term-resize-handle.active {
  background: var(--ao-accent, #ff6c37);
}
.term-header-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  width: 100%;
  flex-wrap: wrap;
}
.term-header-left {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex-wrap: wrap;
}
.term-actions {
  display: flex;
  align-items: center;
  gap: 6px;
}
.term-status-dot {
  width: 8px;
  height: 8px;
  border-radius: 999px;
  background: #71717a;
}
.term-status-dot.active {
  background: #10b981;
  box-shadow: 0 0 8px rgba(16, 185, 129, 0.55);
}
.term-title {
  font-weight: 700;
  font-size: 13px;
  font-family: 'Cascadia Code', Consolas, Monaco, monospace;
}
.term-shell-badge {
  padding: 2px 8px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 600;
  background: rgba(255, 108, 55, 0.14);
  color: var(--ao-accent, #ff6c37);
}
.term-cwd {
  max-width: 240px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  padding: 2px 8px;
  border-radius: 5px;
  background: var(--ao-surface-2);
  font-size: 11.5px;
  color: var(--ao-text-muted);
  font-family: 'Cascadia Code', Consolas, Monaco, monospace;
}
.term-tabs {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  margin-left: 4px;
}
.term-tab-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 9px;
  font-size: 11.5px;
  border-radius: 6px;
  border: 1px solid transparent;
  background: var(--ao-surface-2);
  color: var(--ao-text-muted);
  cursor: pointer;
}
.term-tab-pill.active {
  background: var(--el-color-primary-light-9);
  border-color: var(--el-color-primary);
  color: var(--el-color-primary);
  font-weight: 600;
}
.term-tab-close {
  font-size: 11px;
  opacity: 0.7;
}
.term-tab-close:hover {
  opacity: 1;
}
.term-tab-add {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border-radius: 6px;
  border: 1px dashed var(--ao-border);
  background: transparent;
  color: var(--ao-text-muted);
  cursor: pointer;
}
.term-tab-add:hover {
  border-color: var(--el-color-primary);
  color: var(--el-color-primary);
}
.term-body {
  display: flex;
  flex-direction: column;
  flex: 1;
  height: 100%;
  min-height: 0;
  background: #141414;
  color: #e4e4e7;
  overflow: hidden;
  box-shadow: inset 0 2px 10px rgba(0, 0, 0, 0.28);
  font-family: 'Cascadia Code', Consolas, Monaco, 'Courier New', monospace;
  font-size: 13px;
}
.term-output {
  flex: 1;
  min-height: 0;
  margin: 0;
  padding: 12px 16px;
  overflow-y: auto;
  white-space: pre-wrap;
  word-break: break-word;
  line-height: 1.6;
}
.term-quick-bar {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  padding: 6px 14px;
  border-top: 1px solid rgba(255, 255, 255, 0.06);
  background: #181818;
}
.term-quick-label {
  font-size: 11px;
  color: #71717a;
  margin-right: 2px;
}
.term-quick-chip {
  padding: 2px 8px;
  border-radius: 999px;
  border: 1px solid rgba(255, 255, 255, 0.1);
  background: rgba(255, 255, 255, 0.04);
  color: #d4d4d8;
  font-family: inherit;
  font-size: 11px;
  cursor: pointer;
  transition: background 0.15s ease, border-color 0.15s ease, color 0.15s ease;
}
.term-quick-chip:hover {
  background: rgba(255, 108, 55, 0.16);
  border-color: rgba(255, 108, 55, 0.5);
  color: #ff8c61;
}
.term-input-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 14px;
  border-top: 1px solid rgba(255, 255, 255, 0.08);
  background: #1b1b1b;
}
.term-prompt {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: #10b981;
  font-weight: 700;
  flex-shrink: 0;
}
.term-prompt-cwd {
  color: #ff8c61;
  font-weight: 600;
}
.term-prompt-arrow {
  color: #a1a1aa;
}
.term-input {
  flex: 1;
  min-width: 0;
  background: transparent;
  border: none;
  outline: none;
  color: #fafafa;
  caret-color: #ff6c37;
  font-family: inherit;
  font-size: inherit;
}
</style>
