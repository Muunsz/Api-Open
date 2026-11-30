<script setup lang="ts">
import { nextTick, onUnmounted, ref, watch } from 'vue';
import { useTabsStore } from '../stores/tabs';
import { useWorkspaceStore } from '../stores/workspace';

const props = defineProps<{
  visible: boolean;
}>();

const emit = defineEmits<{
  (e: 'update:visible', val: boolean): void;
}>();

interface TerminalBridge {
  isDesktop?: boolean;
  terminalStart?: (opts?: { cwd?: string }) => Promise<{
    ok: boolean;
    shell: string;
    cwd: string;
  }>;
  terminalWrite?: (input: string) => Promise<{ ok: boolean; error?: string }>;
  terminalKill?: () => Promise<{ ok: boolean }>;
  onTerminalData?: (
    cb: (payload: { text: string; stream: 'stdout' | 'stderr' }) => void,
  ) => () => void;
  onTerminalExit?: (
    cb: (payload: { code: number | null }) => void,
  ) => () => void;
}

const bridge = (window as unknown as { apiOpenDesktop?: TerminalBridge })
  .apiOpenDesktop;
const isDesktop = Boolean(bridge?.isDesktop && bridge?.terminalStart);

const ws = useWorkspaceStore();
const tabsStore = useTabsStore();

const drawerHeight = ref(280);
const isResizing = ref(false);
const shellLabel = ref(isDesktop ? 'Starting...' : 'Web Console Shell');
const shellStarted = ref(false);
const outputText = ref('');
const commandInput = ref('');
const commandHistory = ref<string[]>([]);
const historyIndex = ref(-1);
const outputPreRef = ref<HTMLElement | null>(null);
const inputRef = ref<HTMLInputElement | null>(null);

let cleanupData: (() => void) | null = null;
let cleanupExit: (() => void) | null = null;

function appendOutput(text: string) {
  outputText.value += text;
  if (outputText.value.length > 120_000) {
    outputText.value = outputText.value.slice(-100_000);
  }
  nextTick(() => {
    if (outputPreRef.value) {
      outputPreRef.value.scrollTop = outputPreRef.value.scrollHeight;
    }
  });
}

async function initDesktopShell() {
  if (!isDesktop || !bridge?.terminalStart) {
    if (!outputText.value) {
      appendOutput(
        'Api-Open Web Terminal (type "help" for built-in commands).\nFull OS PowerShell/Bash shell is available in Api-Open Desktop (Electron).\n\n',
      );
    }
    return;
  }

  if (!cleanupData && bridge.onTerminalData) {
    cleanupData = bridge.onTerminalData((payload) => {
      appendOutput(payload.text);
    });
  }
  if (!cleanupExit && bridge.onTerminalExit) {
    cleanupExit = bridge.onTerminalExit((payload) => {
      shellStarted.value = false;
      appendOutput(`\n[Process exited with code ${payload.code ?? 0}]\n`);
    });
  }

  const res = await bridge.terminalStart();
  if (res.ok) {
    shellLabel.value = `${res.shell} (${res.cwd})`;
    shellStarted.value = true;
    appendOutput(`[${res.shell} session started in ${res.cwd}]\n`);
  }
}

watch(
  () => props.visible,
  async (vis) => {
    if (vis) {
      if (!shellStarted.value) {
        await initDesktopShell();
      }
      nextTick(() => inputRef.value?.focus());
    }
  },
);

async function restartShell() {
  outputText.value = '';
  if (isDesktop && bridge?.terminalKill) {
    await bridge.terminalKill();
  }
  shellStarted.value = false;
  await initDesktopShell();
  nextTick(() => inputRef.value?.focus());
}

async function runBuiltInWebCommand(cmd: string) {
  const trimmed = cmd.trim();
  appendOutput(`$ ${trimmed}\n`);
  if (!trimmed) return;

  if (trimmed === 'clear' || trimmed === 'cls') {
    outputText.value = '';
    return;
  }
  if (trimmed === 'help') {
    appendOutput(
      'Built-in Web commands:\n  help            Show available commands\n  clear / cls     Clear terminal output\n  env             Show active environment variables\n  date            Show current timestamp\n  curl <url>      Perform quick GET request\n',
    );
    return;
  }
  if (trimmed === 'date') {
    appendOutput(`${new Date().toString()}\n`);
    return;
  }
  if (trimmed === 'env') {
    const vars = {
      ...ws.activeVariablesMap,
      ...tabsStore.runtimeEnvOverrides,
    };
    const keys = Object.keys(vars);
    if (!keys.length) {
      appendOutput('(No active environment variables)\n');
    } else {
      appendOutput(keys.map((k) => `${k}=${vars[k]}`).join('\n') + '\n');
    }
    return;
  }
  if (trimmed.startsWith('curl ')) {
    const target = trimmed.slice(5).trim();
    try {
      const res = await fetch(target);
      const body = await res.text();
      appendOutput(`HTTP ${res.status} ${res.statusText}\n${body.slice(0, 4000)}\n`);
    } catch (err) {
      appendOutput(`Error: ${err instanceof Error ? err.message : 'Request failed'}\n`);
    }
    return;
  }

  appendOutput(
    `Unknown web command "${trimmed}". Full shell commands require Api-Open Desktop (Electron).\n`,
  );
}

async function submitCommand() {
  const raw = commandInput.value;
  if (!raw.trim() && !isDesktop) return;

  if (raw.trim()) {
    commandHistory.value = [
      raw,
      ...commandHistory.value.filter((c) => c !== raw),
    ].slice(0, 50);
    historyIndex.value = -1;
  }

  commandInput.value = '';

  if (isDesktop && bridge?.terminalWrite) {
    if (!shellStarted.value) {
      await initDesktopShell();
    }
    appendOutput(`> ${raw}\n`);
    await bridge.terminalWrite(`${raw}\n`);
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
    outputText.value = '';
  } else if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'c' && !window.getSelection()?.toString()) {
    if (isDesktop && bridge?.terminalWrite) {
      bridge.terminalWrite('\x03');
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
        <div style="display: flex; align-items: center; gap: 10px">
          <span class="term-title">&gt;_ Terminal</span>
          <el-tag size="small" effect="plain">{{ shellLabel }}</el-tag>
        </div>
        <div style="display: flex; align-items: center; gap: 6px">
          <el-button size="small" plain @click="outputText = ''">Clear</el-button>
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
      <pre ref="outputPreRef" class="term-output">{{ outputText }}</pre>
      <form class="term-input-row" @submit.prevent="submitCommand">
        <span class="term-prompt">{{ isDesktop ? 'PS>' : '$' }}</span>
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
.term-resize-handle {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  height: 6px;
  cursor: ns-resize;
}
.term-resize-handle:hover,
.term-resize-handle.active {
  background: var(--el-color-primary);
}
.term-header-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  width: 100%;
}
.term-title {
  font-weight: 700;
  font-size: 13.5px;
  font-family: Consolas, Monaco, monospace;
}
.term-body {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  background: #0b0f17;
  color: #e2e8f0;
  border-radius: 8px;
  border: 1px solid var(--ao-border);
  overflow: hidden;
  font-family: Consolas, Monaco, 'Courier New', monospace;
  font-size: 12.5px;
}
.term-output {
  flex: 1;
  min-height: 0;
  margin: 0;
  padding: 10px 12px;
  overflow-y: auto;
  white-space: pre-wrap;
  word-break: break-word;
  line-height: 1.5;
}
.term-input-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  border-top: 1px solid rgba(148, 163, 184, 0.16);
  background: rgba(15, 23, 42, 0.75);
}
.term-prompt {
  color: #38bdf8;
  font-weight: 700;
  flex-shrink: 0;
}
.term-input {
  flex: 1;
  min-width: 0;
  background: transparent;
  border: none;
  outline: none;
  color: #f8fafc;
  font-family: inherit;
  font-size: inherit;
}
</style>
