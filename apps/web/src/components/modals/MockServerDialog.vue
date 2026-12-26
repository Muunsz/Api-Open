<script setup lang="ts">
import InlinePageContainer from '../InlinePageContainer.vue';
import { computed, defineAsyncComponent, ref, watch } from 'vue';
import { CopyDocument, Delete, Plus, VideoPlay } from '@element-plus/icons-vue';
import { ElMessage } from 'element-plus';
import { API_BASE } from '../../services/httpClient';
import { v2WorkspaceApi, type GrpcMockRuleDto } from '../../api/v2Features';
import {
  useWorkspaceStore,
  type ApiRequestDto,
  type CollectionDto,
  type CollectionTreeNode,
} from '../../stores/workspace';

const props = defineProps<{
  visible: boolean;
  collection: CollectionDto | null;
}>();

const emit = defineEmits<{
  (e: 'update:visible', val: boolean): void;
}>();

const ws = useWorkspaceStore();
const EndpointLoadTestDialog = defineAsyncComponent(() => import('./EndpointLoadTestDialog.vue'));
const spamVisible = ref(false);
const spamTarget = ref<{ method: string; url: string }>({ method: 'GET', url: '' });

function openSpamEndpoint(ep: { method: string; fullUrl: string; path: string }) {
  const url = localMockUrl.value
    ? `${localMockUrl.value}${ep.path === '/' ? '' : ep.path}`
    : ep.fullUrl;
  spamTarget.value = { method: ep.method, url };
  spamVisible.value = true;
}

const delayMs = ref(0);
const overrideStatus = ref<number | undefined>(undefined);
const exampleName = ref('');
const testingId = ref<string | null>(null);
const previewStatus = ref<number | null>(null);
const previewBody = ref('');

interface LocalMockBridge {
  isDesktop?: boolean;
  localMockStart?: (payload: {
    port?: number;
    endpoints: Array<{
      method: string;
      path: string;
      statusCode?: number;
      body?: string;
    }>;
  }) => Promise<{ ok: boolean; url?: string; error?: string }>;
  localMockStop?: () => Promise<{ ok: boolean }>;
}

const mockBridge = (window as unknown as { apiOpenDesktop?: LocalMockBridge })
  .apiOpenDesktop;
const hasLocalMock = computed(() =>
  Boolean(mockBridge?.isDesktop && mockBridge?.localMockStart),
);
const localMockPort = ref(4010);
const localMockUrl = ref('');
const localMockBusy = ref(false);

const mockTab = ref<'http' | 'grpc'>('http');
const grpcRules = ref<GrpcMockRuleDto[]>([]);
const grpcLoading = ref(false);
const grpcSaving = ref(false);
const grpcNewService = ref('helloworld.Greeter');
const grpcNewMethod = ref('SayHello');
const grpcNewStatus = ref('OK');
const grpcNewResponse = ref('{\n  "message": "Hello from gRPC Mock"\n}');
const grpcInvokeService = ref('helloworld.Greeter');
const grpcInvokeMethod = ref('SayHello');
const grpcInvokeResult = ref('');

const activeWorkspaceId = computed(
  () => ws.activeWorkspaceId || props.collection?.workspaceId || 'default',
);

async function loadGrpcRules() {
  grpcLoading.value = true;
  try {
    grpcRules.value = await v2WorkspaceApi.listGrpcMockRules(activeWorkspaceId.value);
  } catch {
    grpcRules.value = [];
  } finally {
    grpcLoading.value = false;
  }
}

watch(
  () => [props.visible, mockTab.value] as const,
  ([vis, tab]) => {
    if (vis && tab === 'grpc') {
      void loadGrpcRules();
    }
  },
);

function addGrpcRule() {
  const service = grpcNewService.value.trim();
  const method = grpcNewMethod.value.trim();
  if (!service || !method) {
    ElMessage.warning('Service dan Method wajib diisi');
    return;
  }
  let parsed: unknown = {};
  try {
    parsed = JSON.parse(grpcNewResponse.value || '{}');
  } catch {
    ElMessage.error('Response JSON tidak valid');
    return;
  }
  grpcRules.value.push({
    id: `${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
    service,
    method,
    status: grpcNewStatus.value || 'OK',
    response: parsed,
  });
}

function removeGrpcRule(id: string) {
  grpcRules.value = grpcRules.value.filter((r) => r.id !== id);
}

async function saveGrpcRules() {
  grpcSaving.value = true;
  try {
    const res = await v2WorkspaceApi.saveGrpcMockRules(
      activeWorkspaceId.value,
      grpcRules.value,
    );
    ElMessage.success(`Tersimpan ${res.count} gRPC mock rule`);
  } catch (err) {
    ElMessage.error(err instanceof Error ? err.message : 'Gagal menyimpan gRPC mock');
  } finally {
    grpcSaving.value = false;
  }
}

async function invokeGrpcRule() {
  try {
    const res = await v2WorkspaceApi.invokeGrpcMock(
      activeWorkspaceId.value,
      grpcInvokeService.value.trim(),
      grpcInvokeMethod.value.trim(),
    );
    grpcInvokeResult.value = JSON.stringify(res, null, 2);
  } catch (err) {
    grpcInvokeResult.value = err instanceof Error ? err.message : 'gRPC invoke failed';
  }
}

async function startOfflineLocalMock() {
  if (!mockBridge?.localMockStart) return;
  localMockBusy.value = true;
  try {
    const rawList = collectRequests(props.collection).map((req) => {
      const firstExample = Array.isArray(req.examples) ? req.examples[0] : null;
      return {
        method: req.method,
        path: normalizePath(req.url || '/'),
        statusCode: firstExample?.statusCode || 200,
        body:
          firstExample?.body ||
          JSON.stringify({ ok: true, mock: req.name, path: normalizePath(req.url || '/') }, null, 2),
      };
    });
    const res = await mockBridge.localMockStart({
      port: localMockPort.value,
      endpoints: rawList,
    });
    if (res.ok && res.url) {
      localMockUrl.value = res.url;
      ElMessage.success(`Offline Mock Server running at ${res.url}`);
    } else {
      ElMessage.error(res.error || 'Failed to start local mock server');
    }
  } finally {
    localMockBusy.value = false;
  }
}

async function stopOfflineLocalMock() {
  if (!mockBridge?.localMockStop) return;
  await mockBridge.localMockStop();
  localMockUrl.value = '';
  ElMessage.info('Offline Mock Server stopped');
}

function findNodeById(
  nodes: CollectionTreeNode[],
  id: string,
): CollectionTreeNode | null {
  for (const n of nodes) {
    if (n.collection?.id === id) return n;
    const found = findNodeById(n.children || [], id);
    if (found) return found;
  }
  return null;
}

function collectNodeRequests(node: CollectionTreeNode | null): ApiRequestDto[] {
  if (!node) return [];
  const list: ApiRequestDto[] = [...(node.collection?.requests || [])];
  for (const child of node.children || []) {
    list.push(...collectNodeRequests(child));
  }
  return list;
}

function collectRequests(col: CollectionDto | null): ApiRequestDto[] {
  if (!col) return [];
  const node = findNodeById(ws.collectionTree, col.id);
  if (node) return collectNodeRequests(node);
  return [...(col.requests || [])];
}

function normalizePath(rawUrl: string): string {
  const cleaned = rawUrl.split('?')[0].split('#')[0].trim();
  const afterHost = cleaned.replace(/^(https?:\/\/[^/]+|\{\{[^}]+\}\})/i, '');
  if (!afterHost) return '/';
  return afterHost.startsWith('/') ? afterHost : `/${afterHost}`;
}

const baseMockUrl = computed(() =>
  props.collection ? `${API_BASE}/mock/${props.collection.id}` : '',
);

const endpoints = computed(() =>
  collectRequests(props.collection).map((req) => {
    const path = normalizePath(req.url || '/');
    const fullUrl = `${baseMockUrl.value}${path === '/' ? '' : path}`;
    return {
      id: req.id,
      name: req.name,
      method: req.method,
      path,
      fullUrl,
      exampleCount: Array.isArray(req.examples) ? req.examples.length : 0,
    };
  }),
);

async function copyText(text: string, label: string) {
  await navigator.clipboard.writeText(text);
  ElMessage.success(`${label} copied`);
}

async function testEndpoint(ep: { id: string; method: string; fullUrl: string }) {
  testingId.value = ep.id;
  previewStatus.value = null;
  previewBody.value = '';
  try {
    const headers: Record<string, string> = {};
    if (delayMs.value > 0) headers['x-mock-delay'] = String(delayMs.value);
    if (overrideStatus.value) headers['x-mock-status'] = String(overrideStatus.value);
    if (exampleName.value.trim()) {
      headers['x-mock-response-name'] = exampleName.value.trim();
    }
    const res = await fetch(ep.fullUrl, {
      method: ep.method,
      headers,
    });
    previewStatus.value = res.status;
    previewBody.value = await res.text();
  } catch (err) {
    previewBody.value = err instanceof Error ? err.message : 'Mock request failed';
  } finally {
    testingId.value = null;
  }
}
</script>

<template>
  <InlinePageContainer
    :visible="visible"
    :title="`Mock Server — ${collection?.name || ''}`"
    subtitle="Simulate API responses and run endpoint load tests"
    @update:visible="emit('update:visible', $event)"
  >
    <el-tabs v-model="mockTab">
      <el-tab-pane label="HTTP Mock" name="http">
        <div style="display: flex; flex-direction: column; gap: 12px">
      <div
        style="
          display: flex;
          align-items: center;
          gap: 8px;
          padding: 10px 12px;
          border-radius: 8px;
          border: 1px solid var(--ao-border);
          background: var(--ao-surface-2);
        "
      >
        <span style="font-size: 12px; font-weight: 600; flex-shrink: 0">
          Base URL:
        </span>
        <code style="flex: 1; font-size: 12px; overflow-wrap: anywhere">
          {{ baseMockUrl }}
        </code>
        <el-button
          size="small"
          :icon="CopyDocument"
          @click="copyText(baseMockUrl, 'Mock Base URL')"
        >
          Copy
        </el-button>
      </div>

      <div
        v-if="hasLocalMock"
        style="
          display: flex;
          align-items: center;
          justify-content: space-between;
          gap: 8px;
          flex-wrap: wrap;
          padding: 8px 12px;
          border-radius: 8px;
          border: 1px solid var(--ao-border);
          background: var(--ao-surface-2);
          font-size: 12px;
        "
      >
        <div style="display: flex; align-items: center; gap: 8px">
          <strong>Offline Local Mock (Desktop):</strong>
          <el-input-number v-model="localMockPort" :min="1024" :max="65535" size="small" style="width: 110px" />
          <code v-if="localMockUrl">{{ localMockUrl }}</code>
        </div>
        <div style="display: flex; gap: 6px">
          <el-button size="small" type="primary" :loading="localMockBusy" @click="startOfflineLocalMock">
            {{ localMockUrl ? 'Restart' : 'Start Local' }}
          </el-button>
          <el-button v-if="localMockUrl" size="small" plain @click="stopOfflineLocalMock">
            Stop
          </el-button>
        </div>
      </div>

      <div style="display: flex; gap: 10px; flex-wrap: wrap; align-items: center">
        <div style="display: flex; align-items: center; gap: 6px; font-size: 12px">
          <span>Delay (ms):</span>
          <el-input-number v-model="delayMs" :min="0" :max="10000" :step="100" size="small" style="width: 110px" />
        </div>
        <div style="display: flex; align-items: center; gap: 6px; font-size: 12px">
          <span>Status Override:</span>
          <el-input-number v-model="overrideStatus" :min="100" :max="599" size="small" placeholder="Auto" style="width: 110px" />
        </div>
        <el-input
          v-model="exampleName"
          size="small"
          placeholder="Example name (optional)"
          style="width: 190px"
        />
      </div>

      <div
        style="
          max-height: 240px;
          overflow-y: auto;
          border: 1px solid var(--ao-border);
          border-radius: 8px;
        "
      >
        <div
          v-if="!endpoints.length"
          style="padding: 16px; text-align: center; font-size: 12.5px; color: var(--ao-text-muted)"
        >
          No requests in this collection yet. Save a request with an Example response to serve mocks.
        </div>
        <div
          v-for="ep in endpoints"
          :key="ep.id"
          style="
            display: flex;
            align-items: center;
            justify-content: space-between;
            gap: 8px;
            padding: 8px 12px;
            border-bottom: 1px solid var(--ao-border);
          "
        >
          <div style="min-width: 0; flex: 1">
            <div style="display: flex; align-items: center; gap: 8px">
              <el-tag size="small" effect="plain">{{ ep.method }}</el-tag>
              <code style="font-size: 12px; font-weight: 600">{{ ep.path }}</code>
              <el-tag v-if="ep.exampleCount" size="small" type="success" effect="plain">
                {{ ep.exampleCount }} example(s)
              </el-tag>
            </div>
            <div style="font-size: 11px; color: var(--ao-text-muted); margin-top: 2px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap">
              {{ ep.name }}
            </div>
          </div>
          <div style="display: flex; gap: 6px; flex-shrink: 0">
            <el-button
              size="small"
              plain
              :icon="CopyDocument"
              @click="copyText(ep.fullUrl, 'Endpoint URL')"
            />
            <el-button
              size="small"
              type="primary"
              plain
              :loading="testingId === ep.id"
              :icon="VideoPlay"
              @click="testEndpoint(ep)"
            >
              Test
            </el-button>
            <el-button
              size="small"
              type="warning"
              plain
              @click="openSpamEndpoint(ep)"
            >
              Spam
            </el-button>
          </div>
        </div>
      </div>

      <div
        v-if="previewBody || previewStatus !== null"
        style="
          border: 1px solid var(--ao-border);
          border-radius: 8px;
          padding: 10px 12px;
          background: var(--ao-surface-2);
        "
      >
        <div style="display: flex; justify-content: space-between; margin-bottom: 6px; font-size: 12px; font-weight: 600">
          <span>Mock Response Preview</span>
          <el-tag v-if="previewStatus !== null" size="small" :type="previewStatus < 400 ? 'success' : 'danger'">
            HTTP {{ previewStatus }}
          </el-tag>
        </div>
        <pre style="margin: 0; max-height: 160px; overflow-y: auto; font-size: 12px; white-space: pre-wrap">{{ previewBody }}</pre>
      </div>
        </div>
      </el-tab-pane>

      <el-tab-pane label="gRPC Mock" name="grpc">
        <div style="display: flex; flex-direction: column; gap: 12px">
          <div style="font-size: 12px; color: var(--ao-text-muted)">
            Simulasi endpoint gRPC berbasis rule (Service &amp; Method) pada backend Go / Desktop.
          </div>

          <div
            style="
              display: grid;
              grid-template-columns: 1fr 1fr 120px auto;
              gap: 8px;
              align-items: center;
            "
          >
            <el-input v-model="grpcNewService" size="small" placeholder="Service (e.g. helloworld.Greeter)" />
            <el-input v-model="grpcNewMethod" size="small" placeholder="Method (e.g. SayHello)" />
            <el-select v-model="grpcNewStatus" size="small">
              <el-option label="OK" value="OK" />
              <el-option label="NOT_FOUND" value="NOT_FOUND" />
              <el-option label="INVALID_ARGUMENT" value="INVALID_ARGUMENT" />
              <el-option label="UNAUTHENTICATED" value="UNAUTHENTICATED" />
              <el-option label="INTERNAL" value="INTERNAL" />
            </el-select>
            <el-button size="small" type="primary" :icon="Plus" @click="addGrpcRule">
              Add Rule
            </el-button>
          </div>

          <el-input
            v-model="grpcNewResponse"
            type="textarea"
            :rows="3"
            placeholder='{"message": "Hello"}'
          />

          <div style="display: flex; justify-content: space-between; align-items: center">
            <span style="font-size: 12px; font-weight: 600">
              Active Rules ({{ grpcRules.length }})
            </span>
            <el-button size="small" type="success" :loading="grpcSaving" @click="saveGrpcRules">
              Save Rules
            </el-button>
          </div>

          <el-table v-loading="grpcLoading" :data="grpcRules" size="small" border>
            <el-table-column prop="service" label="Service" min-width="160" />
            <el-table-column prop="method" label="Method" min-width="120" />
            <el-table-column prop="status" label="Status" width="130" />
            <el-table-column label="Action" width="80" align="center">
              <template #default="{ row }">
                <el-button
                  size="small"
                  type="danger"
                  text
                  :icon="Delete"
                  @click="removeGrpcRule(row.id)"
                />
              </template>
            </el-table-column>
          </el-table>

          <div
            style="
              border: 1px solid var(--ao-border);
              border-radius: 8px;
              padding: 10px 12px;
              background: var(--ao-surface-2);
              display: flex;
              flex-direction: column;
              gap: 8px;
            "
          >
            <div style="font-size: 12px; font-weight: 600">Test Invoke gRPC Mock</div>
            <div style="display: flex; gap: 8px; align-items: center">
              <el-input v-model="grpcInvokeService" size="small" placeholder="Service" />
              <el-input v-model="grpcInvokeMethod" size="small" placeholder="Method" />
              <el-button size="small" type="primary" :icon="VideoPlay" @click="invokeGrpcRule">
                Invoke
              </el-button>
            </div>
            <pre
              v-if="grpcInvokeResult"
              style="margin: 0; max-height: 150px; overflow-y: auto; font-size: 12px; white-space: pre-wrap"
            >{{ grpcInvokeResult }}</pre>
          </div>
        </div>
      </el-tab-pane>
    </el-tabs>

    <EndpointLoadTestDialog
      v-model:visible="spamVisible"
      :initial-method="spamTarget.method"
      :initial-url="spamTarget.url"
    />
  </InlinePageContainer>
</template>
