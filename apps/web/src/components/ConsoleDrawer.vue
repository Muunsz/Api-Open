<script setup lang="ts">
import SplitBottomContainer from './SplitBottomContainer.vue';
import { computed, ref, watch } from 'vue';
import { Search } from '@element-plus/icons-vue';
import { useConsoleStore } from '../stores/console';

const props = defineProps<{
  visible: boolean;
}>();

const emit = defineEmits<{
  (e: 'update:visible', val: boolean): void;
}>();

const consoleStore = useConsoleStore();
const consoleDrawerHeight = ref(280);
const isResizingConsole = ref(false);
const logSearch = ref('');
const logTypeFilter = ref<'all' | 'http' | 'script' | 'error'>('all');

const filteredLogs = computed(() => {
  const q = logSearch.value.trim().toLowerCase();
  return consoleStore.logs.filter((entry) => {
    if (logTypeFilter.value !== 'all' && entry.type !== logTypeFilter.value) {
      return false;
    }
    if (!q) return true;
    return entry.message.toLowerCase().includes(q);
  });
});

watch(
  () => props.visible,
  (vis) => {
    if (vis) {
      consoleStore.syncFromDb();
    }
  }
);

function startConsoleDrawerResize(e: MouseEvent) {
  e.preventDefault();
  const startY = e.clientY;
  const startHeight = consoleDrawerHeight.value;
  const maxHeight = Math.max(240, window.innerHeight - 40);
  isResizingConsole.value = true;
  document.body.style.userSelect = 'none';
  document.body.style.cursor = 'ns-resize';

  const onMove = (ev: MouseEvent) => {
    const delta = startY - ev.clientY;
    consoleDrawerHeight.value = Math.round(
      Math.min(maxHeight, Math.max(140, startHeight + delta)),
    );
  };
  const onUp = () => {
    isResizingConsole.value = false;
    document.body.style.userSelect = '';
    document.body.style.cursor = '';
    window.removeEventListener('mousemove', onMove);
    window.removeEventListener('mouseup', onUp);
  };
  window.addEventListener('mousemove', onMove);
  window.addEventListener('mouseup', onUp);
}

function toggleConsoleDrawerMaximize() {
  const expanded = Math.round(window.innerHeight * 0.72);
  consoleDrawerHeight.value =
    consoleDrawerHeight.value >= expanded - 20 ? 280 : expanded;
}
</script>

<template>
  <SplitBottomContainer
    :visible="visible"
    title="Console & Email Logs"
    :initial-height="280"
    @update:visible="emit('update:visible', $event)"
  >

    <el-tabs class="console-tabs">
      <el-tab-pane :label="`Activity & HTTP (${consoleStore.logs.length})`">
        <div
          style="
            display: flex;
            justify-content: space-between;
            align-items: center;
            flex-wrap: wrap;
            gap: 8px;
            margin-bottom: 8px;
          "
        >
          <div style="display: inline-flex; align-items: center; gap: 6px; flex-wrap: wrap">
            <el-input
              v-model="logSearch"
              size="small"
              clearable
              :prefix-icon="Search"
              placeholder="Filter logs..."
              style="width: 180px"
            />
            <el-select v-model="logTypeFilter" size="small" style="width: 100px">
              <el-option label="All" value="all" />
              <el-option label="HTTP" value="http" />
              <el-option label="Script" value="script" />
              <el-option label="Error" value="error" />
            </el-select>
          </div>
          <el-button
            size="small"
            plain
            type="danger"
            @click="consoleStore.clearLogs"
          >
            Clear
          </el-button>
        </div>
        <div
          v-if="filteredLogs.length"
          style="
            display: flex;
            flex-direction: column;
            gap: 5px;
            font-family: Consolas, Monaco, monospace;
            font-size: 12px;
          "
        >
          <div
            v-for="entry in filteredLogs"
            :key="entry.id"
            style="
              display: flex;
              gap: 8px;
              align-items: center;
              padding: 6px 10px;
              border-radius: 6px;
              border: 1px solid var(--ao-border);
              background: var(--ao-surface-2);
            "
          >
            <span style="opacity: 0.6; white-space: nowrap">
              {{ entry.timestamp.slice(11, 19) }}
            </span>
            <el-tag
              size="small"
              :type="
                entry.type === 'error'
                  ? 'danger'
                  : entry.type === 'http'
                    ? 'success'
                    : entry.type === 'script'
                      ? 'warning'
                      : 'info'
              "
            >
              {{ entry.type.toUpperCase() }}
            </el-tag>
            <span style="word-break: break-all">{{ entry.message }}</span>
          </div>
        </div>
        <el-empty v-else description="Console is empty" :image-size="48" />
      </el-tab-pane>

      <el-tab-pane :label="`Email Logs (${consoleStore.emailLogs.length})`">
        <div
          v-if="consoleStore.emailLogs.length"
          style="
            display: flex;
            flex-direction: column;
            gap: 4px;
            font-family: monospace;
            font-size: 12px;
          "
        >
          <div
            v-for="em in consoleStore.emailLogs"
            :key="em.id"
            style="
              display: flex;
              gap: 8px;
              align-items: center;
              padding: 4px 6px;
              border-radius: 4px;
              background: var(--ao-surface-2);
            "
          >
            <span style="opacity: 0.6; white-space: nowrap">
              {{ em.createdAt.slice(11, 19) }}
            </span>
            <el-tag
              size="small"
              :type="em.status === 'sent' ? 'success' : 'danger'"
            >
              {{ em.status.toUpperCase() }}
            </el-tag>
            <el-tag size="small" type="info">{{ em.category }}</el-tag>
            <span style="word-break: break-all">
              {{ em.to }} — {{ em.subject }}{{ em.error ? ` (${em.error})` : '' }}
            </span>
          </div>
        </div>
        <el-empty v-else description="No email logs yet" :image-size="48" />
      </el-tab-pane>
    </el-tabs>
  </SplitBottomContainer>
</template>

<style scoped>
.console-drawer-resizer {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  height: 7px;
  cursor: ns-resize;
  z-index: 10;
  display: flex;
  align-items: center;
  justify-content: center;
  transition: background 0.15s;
}
.console-drawer-resizer::after {
  content: '';
  width: 44px;
  height: 3px;
  border-radius: 999px;
  background: var(--ao-border);
  transition: background 0.15s;
}
.console-drawer-resizer:hover {
  background: color-mix(in srgb, var(--ao-accent) 12%, transparent);
}
.console-drawer-resizer:hover::after {
  background: var(--ao-accent);
}
</style>
