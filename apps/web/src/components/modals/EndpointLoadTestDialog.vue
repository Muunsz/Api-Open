<script setup lang="ts">
import InlinePageContainer from '../InlinePageContainer.vue';
import { computed, ref, watch } from 'vue';
import { VideoPlay, CircleClose } from '@element-plus/icons-vue';
import { ElMessage } from 'element-plus';

const props = defineProps<{
  visible: boolean;
  initialMethod?: string;
  initialUrl?: string;
  initialHeaders?: Record<string, string>;
  initialBody?: string;
}>();

const emit = defineEmits<{
  (e: 'update:visible', val: boolean): void;
}>();

const method = ref('GET');
const targetUrl = ref('');
const totalRequests = ref(100);
const concurrency = ref(10);
const delayMs = ref(0);
const headersJson = ref('{}');
const bodyText = ref('');

const running = ref(false);
const completed = ref(0);
const successCount = ref(0);
const errorCount = ref(0);
const elapsedMs = ref(0);
const latencies = ref<number[]>([]);
const statusCounts = ref<Record<string, number>>({});
const recentErrors = ref<string[]>([]);

let abortCtrl: AbortController | null = null;
let cancelled = false;

watch(
  () => props.visible,
  (val) => {
    if (val) {
      if (props.initialMethod) method.value = props.initialMethod.toUpperCase();
      if (props.initialUrl) targetUrl.value = props.initialUrl;
      if (props.initialHeaders) {
        headersJson.value = JSON.stringify(props.initialHeaders, null, 2);
      }
      if (typeof props.initialBody === 'string') {
        bodyText.value = props.initialBody;
      }
    }
  },
  { immediate: true },
);

const progressPercent = computed(() =>
  totalRequests.value > 0
    ? Math.min(100, Math.round((completed.value / totalRequests.value) * 100))
    : 0,
);

const metrics = computed(() => {
  const sorted = [...latencies.value].sort((a, b) => a - b);
  const count = sorted.length;
  const sum = sorted.reduce((acc, v) => acc + v, 0);
  const pick = (pct: number) =>
    count ? sorted[Math.min(count - 1, Math.floor(count * pct))] : 0;
  const rps =
    elapsedMs.value > 0
      ? Number(((completed.value / elapsedMs.value) * 1000).toFixed(1))
      : 0;
  return {
    min: count ? sorted[0] : 0,
    avg: count ? Math.round(sum / count) : 0,
    p50: pick(0.5),
    p95: pick(0.95),
    p99: pick(0.99),
    max: count ? sorted[count - 1] : 0,
    rps,
  };
});

function stopSpamTest() {
  cancelled = true;
  abortCtrl?.abort();
}

async function startSpamTest() {
  const url = targetUrl.value.trim();
  if (!url) {
    ElMessage.warning('Masukkan target URL endpoint terlebih dahulu');
    return;
  }
  let parsedHeaders: Record<string, string> = {};
  try {
    parsedHeaders = headersJson.value.trim()
      ? (JSON.parse(headersJson.value) as Record<string, string>)
      : {};
  } catch {
    ElMessage.error('Format Headers JSON tidak valid');
    return;
  }

  running.value = true;
  cancelled = false;
  abortCtrl = new AbortController();
  completed.value = 0;
  successCount.value = 0;
  errorCount.value = 0;
  elapsedMs.value = 0;
  latencies.value = [];
  statusCounts.value = {};
  recentErrors.value = [];

  const total = Math.max(1, Math.min(5000, Number(totalRequests.value) || 1));
  const workers = Math.max(1, Math.min(50, Number(concurrency.value) || 1));
  const waitMs = Math.max(0, Number(delayMs.value) || 0);
  let nextIndex = 0;
  const startedAt = performance.now();

  const runWorker = async () => {
    while (!cancelled) {
      const idx = nextIndex++;
      if (idx >= total) break;

      const reqStart = performance.now();
      try {
        const res = await fetch(url, {
          method: method.value,
          headers: parsedHeaders,
          body:
            method.value === 'GET' || method.value === 'HEAD'
              ? undefined
              : bodyText.value || undefined,
          signal: abortCtrl?.signal,
        });
        await res.arrayBuffer().catch(() => {});
        const ms = Math.round(performance.now() - reqStart);
        latencies.value.push(ms);
        const codeKey = String(res.status);
        statusCounts.value[codeKey] = (statusCounts.value[codeKey] || 0) + 1;
        if (res.ok) successCount.value += 1;
        else errorCount.value += 1;
      } catch (err) {
        if (!cancelled) {
          const ms = Math.round(performance.now() - reqStart);
          latencies.value.push(ms);
          errorCount.value += 1;
          statusCounts.value.ERR = (statusCounts.value.ERR || 0) + 1;
          if (recentErrors.value.length < 5) {
            recentErrors.value.push(
              err instanceof Error ? err.message : 'Request failed',
            );
          }
        }
      } finally {
        completed.value += 1;
        elapsedMs.value = Math.round(performance.now() - startedAt);
      }

      if (waitMs > 0 && !cancelled) {
        await new Promise((r) => setTimeout(r, waitMs));
      }
    }
  };

  await Promise.all(
    Array.from({ length: Math.min(workers, total) }, () => runWorker()),
  );
  elapsedMs.value = Math.round(performance.now() - startedAt);
  running.value = false;
  ElMessage.success(
    `Load test selesai: ${successCount.value} sukses, ${errorCount.value} error (${metrics.value.rps} req/s)`,
  );
}
</script>

<template>
  <InlinePageContainer
    :visible="visible"
    title="Endpoint Spam &amp; Load Tester"
    subtitle="Benchmark endpoint latency, RPS, and error rate under concurrent load"
    @update:visible="emit('update:visible', $event)"
  >
    <div style="display: flex; flex-direction: column; gap: 12px">
      <div style="display: flex; gap: 8px; align-items: center">
        <el-select v-model="method" size="small" style="width: 110px">
          <el-option v-for="m in ['GET', 'POST', 'PUT', 'PATCH', 'DELETE']" :key="m" :label="m" :value="m" />
        </el-select>
        <el-input
          v-model="targetUrl"
          size="small"
          placeholder="https://api.example.com/endpoint or http://127.0.0.1:4010/users"
          clearable
        />
        <el-button
          v-if="!running"
          size="small"
          type="primary"
          :icon="VideoPlay"
          @click="startSpamTest"
        >
          Start Spam
        </el-button>
        <el-button
          v-else
          size="small"
          type="danger"
          :icon="CircleClose"
          @click="stopSpamTest"
        >
          Stop
        </el-button>
      </div>

      <div style="display: grid; grid-template-columns: repeat(3, 1fr); gap: 10px">
        <div>
          <div style="font-size: 11.5px; color: var(--ao-text-muted); margin-bottom: 4px">
            Total Requests
          </div>
          <el-input-number v-model="totalRequests" :min="1" :max="5000" :step="25" size="small" style="width: 100%" />
        </div>
        <div>
          <div style="font-size: 11.5px; color: var(--ao-text-muted); margin-bottom: 4px">
            Concurrency (Parallel)
          </div>
          <el-input-number v-model="concurrency" :min="1" :max="50" size="small" style="width: 100%" />
        </div>
        <div>
          <div style="font-size: 11.5px; color: var(--ao-text-muted); margin-bottom: 4px">
            Delay / Req (ms)
          </div>
          <el-input-number v-model="delayMs" :min="0" :max="5000" :step="50" size="small" style="width: 100%" />
        </div>
      </div>

      <el-collapse>
        <el-collapse-item title="Optional Headers &amp; Body" name="payload">
          <div style="display: grid; grid-template-columns: 1fr 1fr; gap: 10px">
            <div>
              <div style="font-size: 11.5px; margin-bottom: 4px">Headers (JSON)</div>
              <el-input v-model="headersJson" type="textarea" :rows="3" size="small" />
            </div>
            <div>
              <div style="font-size: 11.5px; margin-bottom: 4px">Body (Raw)</div>
              <el-input v-model="bodyText" type="textarea" :rows="3" size="small" />
            </div>
          </div>
        </el-collapse-item>
      </el-collapse>

      <el-progress
        v-if="running || completed > 0"
        :percentage="progressPercent"
        :status="errorCount > 0 && !running ? 'warning' : undefined"
      />

      <div
        v-if="completed > 0"
        style="
          display: flex;
          flex-wrap: wrap;
          gap: 8px;
          padding: 10px 12px;
          border-radius: 8px;
          border: 1px solid var(--ao-border);
          background: var(--ao-surface-2);
        "
      >
        <el-tag size="small" type="info">Sent: {{ completed }} / {{ totalRequests }}</el-tag>
        <el-tag size="small" type="success">2xx: {{ successCount }}</el-tag>
        <el-tag size="small" :type="errorCount ? 'danger' : 'info'">Errors: {{ errorCount }}</el-tag>
        <el-tag size="small" type="primary">{{ metrics.rps }} req/s</el-tag>
        <el-tag size="small" effect="plain">Min: {{ metrics.min }}ms</el-tag>
        <el-tag size="small" effect="plain">Avg: {{ metrics.avg }}ms</el-tag>
        <el-tag size="small" type="warning" effect="plain">p95: {{ metrics.p95 }}ms</el-tag>
        <el-tag size="small" type="danger" effect="plain">p99: {{ metrics.p99 }}ms</el-tag>
        <el-tag size="small" effect="plain">Max: {{ metrics.max }}ms</el-tag>
      </div>

      <div v-if="Object.keys(statusCounts).length" style="display: flex; gap: 6px; flex-wrap: wrap; font-size: 12px">
        <span style="color: var(--ao-text-muted)">Status breakdown:</span>
        <el-tag v-for="(cnt, code) in statusCounts" :key="code" size="small" effect="plain">
          {{ code }}: {{ cnt }}
        </el-tag>
      </div>

      <div v-if="recentErrors.length" style="font-size: 11.5px; color: var(--el-color-danger)">
        <div v-for="(e, i) in recentErrors" :key="i">• {{ e }}</div>
      </div>
    </div>
  </InlinePageContainer>
</template>
