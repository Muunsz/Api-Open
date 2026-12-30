<script setup lang="ts">
import InlinePageContainer from '../InlinePageContainer.vue';
import { computed, onUnmounted, ref, watch } from 'vue';
import { CopyDocument, Delete, Refresh } from '@element-plus/icons-vue';
import { ElMessage } from 'element-plus';
import { API_BASE } from '../../services/httpClient';

interface WebhookEventItem {
  id: string;
  method: string;
  headers: Record<string, string>;
  query: Record<string, unknown>;
  body: string;
  timestamp: string;
}

const props = defineProps<{
  visible: boolean;
}>();

const emit = defineEmits<{
  (e: 'update:visible', val: boolean): void;
}>();

const binId = ref(
  localStorage.getItem('api_open_webhook_bin_id') ||
    `bin-${Math.random().toString(36).slice(2, 10)}`,
);
localStorage.setItem('api_open_webhook_bin_id', binId.value);

const webhookUrl = computed(() => `${API_BASE}/proxy/webhook/${binId.value}`);
const events = ref<WebhookEventItem[]>([]);
const loading = ref(false);
let pollTimer: number | null = null;

async function fetchEvents() {
  loading.value = true;
  try {
    const res = await fetch(`${API_BASE}/proxy/webhook/${binId.value}/events`);
    if (res.ok) {
      events.value = (await res.json()) as WebhookEventItem[];
    }
  } finally {
    loading.value = false;
  }
}

async function clearEvents() {
  await fetch(`${API_BASE}/proxy/webhook/${binId.value}/events`, { method: 'DELETE' });
  events.value = [];
}

async function copyUrl() {
  await navigator.clipboard.writeText(webhookUrl.value);
  ElMessage.success('Webhook URL copied');
}

watch(
  () => props.visible,
  (vis) => {
    if (vis) {
      fetchEvents();
      pollTimer = window.setInterval(fetchEvents, 3000);
    } else if (pollTimer !== null) {
      window.clearInterval(pollTimer);
      pollTimer = null;
    }
  },
);

onUnmounted(() => {
  if (pollTimer !== null) window.clearInterval(pollTimer);
});
</script>

<template>
  <InlinePageContainer
    :visible="visible"
    title="Webhook Receiver / Request Bin"
    subtitle="Capture and inspect incoming webhook payloads in real time"
    @update:visible="emit('update:visible', $event)"
  >
    <div
      style="
        display: flex;
        flex-wrap: wrap;
        gap: 8px;
        padding: 12px 14px;
        border-radius: 10px;
        border: 1px solid var(--ao-border);
        background: var(--ao-surface-2);
        align-items: center;
      "
    >
      <el-tag size="small" type="success" effect="plain" style="flex-shrink: 0">Live 3s</el-tag>
      <el-input :model-value="webhookUrl" readonly size="default" style="flex: 1 1 200px; min-width: 140px" />
      <div style="display: inline-flex; align-items: center; gap: 6px; flex-wrap: wrap; flex-shrink: 0">
        <el-button size="default" :icon="CopyDocument" @click="copyUrl">Copy URL</el-button>
        <el-button size="default" :icon="Refresh" :loading="loading" @click="fetchEvents">Refresh</el-button>
        <el-button size="default" type="danger" plain :icon="Delete" @click="clearEvents">Clear</el-button>
      </div>
    </div>

    <div
      v-if="!events.length"
      style="
        flex: 1;
        display: flex;
        align-items: center;
        justify-content: center;
        border: 1px dashed var(--ao-border);
        border-radius: 10px;
        padding: 24px;
      "
    >
      <el-empty description="Waiting for incoming webhooks (auto-polling every 3s)..." :image-size="56" />
    </div>

    <div v-else style="flex: 1; min-height: 0; display: flex; flex-direction: column; gap: 10px; overflow: auto">
      <div
        v-for="ev in events"
        :key="ev.id"
        style="
          border: 1px solid var(--ao-border);
          border-radius: 10px;
          padding: 12px 14px;
          background: var(--ao-surface-2);
        "
      >
        <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 8px">
          <el-tag size="small" type="primary">{{ ev.method }}</el-tag>
          <span style="font-size: 11.5px; color: var(--ao-text-muted)">{{ new Date(ev.timestamp).toLocaleString() }}</span>
        </div>
        <pre
          v-if="ev.body"
          style="
            margin: 0;
            padding: 10px 12px;
            border-radius: 8px;
            background: var(--ao-code-bg);
            border: 1px solid var(--ao-border);
            font-size: 12px;
            white-space: pre-wrap;
            max-height: 220px;
            overflow: auto;
          "
        >{{ ev.body }}</pre>
        <div v-else style="font-size: 12px; color: var(--ao-text-muted)">(Empty body)</div>
      </div>
    </div>
  </InlinePageContainer>
</template>
