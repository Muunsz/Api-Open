<script setup lang="ts">
import InlinePageContainer from '../InlinePageContainer.vue';
import { ref } from 'vue';
import { Delete, Plus, VideoPlay } from '@element-plus/icons-vue';
import { ElMessage } from 'element-plus';
import { useTabsStore } from '../../stores/tabs';
import { useWorkspaceStore } from '../../stores/workspace';
import CodeEditor from '../CodeEditor.vue';

defineProps<{
  visible: boolean;
}>();

const emit = defineEmits<{
  (e: 'update:visible', val: boolean): void;
}>();

const ws = useWorkspaceStore();
const tabsStore = useTabsStore();

const schemaName = ref('');
const editorHeight = ref(240);
const isResizingSchema = ref(false);

function startSchemaResize(e: MouseEvent) {
  e.preventDefault();
  const startY = e.clientY;
  const startH = editorHeight.value;
  isResizingSchema.value = true;
  document.body.style.userSelect = 'none';
  document.body.style.cursor = 'ns-resize';

  const onMove = (ev: MouseEvent) => {
    editorHeight.value = Math.round(Math.min(520, Math.max(120, startH + (ev.clientY - startY))));
  };
  const onUp = () => {
    isResizingSchema.value = false;
    document.body.style.userSelect = '';
    document.body.style.cursor = '';
    window.removeEventListener('mousemove', onMove);
    window.removeEventListener('mouseup', onUp);
  };
  window.addEventListener('mousemove', onMove);
  window.addEventListener('mouseup', onUp);
}
const schemaJson = ref(
  JSON.stringify(
    {
      type: 'object',
      properties: {
        id: { type: 'integer', example: 1 },
        name: { type: 'string', example: 'Api-Open' },
        active: { type: 'boolean', example: true },
      },
    },
    null,
    2,
  ),
);

function addSchema() {
  if (!schemaName.value.trim()) {
    ElMessage.warning('Enter schema name');
    return;
  }
  try {
    JSON.parse(schemaJson.value);
  } catch {
    ElMessage.error('Schema must be valid JSON');
    return;
  }
  ws.schemas.push({
    id: Math.random().toString(36).slice(2, 10),
    name: schemaName.value.trim(),
    jsonSchema: schemaJson.value,
  });
  schemaName.value = '';
  ElMessage.success('Schema saved');
}

function generateMockAndOpen(rawSchema: string, name: string) {
  try {
    const parsed = JSON.parse(rawSchema) as {
      properties?: Record<string, { type?: string; example?: unknown }>;
    };
    const mock: Record<string, unknown> = {};
    for (const [k, v] of Object.entries(parsed.properties ?? {})) {
      mock[k] =
        v.example !== undefined
          ? v.example
          : v.type === 'integer' || v.type === 'number'
            ? 0
            : v.type === 'boolean'
              ? false
              : '';
    }
    tabsStore.addTab({
      name: `${name} Request`,
      method: 'POST',
      url: '{{base_url}}/' + name.toLowerCase(),
      body: { mode: 'raw', raw: JSON.stringify(mock, null, 2), rawType: 'json' },
    });
    emit('update:visible', false);
  } catch {
    ElMessage.error('Invalid schema JSON');
  }
}
</script>

<template>
  <InlinePageContainer
    :visible="visible"
    title="Data Schemas & Reusable DTO Models"
    subtitle="Define and reuse JSON schemas across your workspace"
    @update:visible="emit('update:visible', $event)"
  >
    <div class="schema-page-root">
      <div class="schema-card schema-editor-card">
        <div class="schema-toolbar">
          <el-input
            v-model="schemaName"
            size="default"
            placeholder="Model Name (e.g. User, Order, ErrorResponse)"
            style="flex: 1; min-width: 180px; max-width: 340px"
          />
          <el-button size="default" type="primary" :icon="Plus" @click="addSchema">
            Save Model
          </el-button>
        </div>

        <div class="schema-editor-box" :style="{ height: `${editorHeight}px` }">
          <CodeEditor v-model="schemaJson" language="json" :rows="7" />
        </div>
      </div>

      <div
        class="schema-split-resizer"
        :class="{ active: isResizingSchema }"
        title="Seret atas/bawah untuk atur ukuran editor schema"
        @mousedown="startSchemaResize"
      />

      <div class="schema-card schema-list-card">
        <div class="schema-list-head">
          <strong>Saved Models</strong>
          <el-tag size="small" type="info" effect="plain">{{ ws.schemas.length }}</el-tag>
        </div>

        <div v-if="ws.schemas.length" class="schema-list-scroll">
          <div
            v-for="(s, idx) in ws.schemas"
            :key="s.id"
            class="schema-item-card"
          >
            <div style="min-width: 0">
              <strong style="font-size: 13px">{{ s.name }}</strong>
            </div>
            <div style="display: flex; gap: 6px; flex-shrink: 0">
              <el-button
                size="small"
                type="primary"
                plain
                :icon="VideoPlay"
                @click="generateMockAndOpen(s.jsonSchema, s.name)"
              >
                Use in Request
              </el-button>
              <el-button
                size="small"
                type="danger"
                link
                :icon="Delete"
                @click="ws.schemas.splice(idx, 1)"
              />
            </div>
          </div>
        </div>
        <el-empty v-else description="Belum ada model schema tersimpan" :image-size="48" />
      </div>
    </div>
  </InlinePageContainer>
</template>

<style scoped>
.schema-page-root {
  height: 100%;
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-height: 0;
}
.schema-card {
  padding: 12px 14px;
  border-radius: 10px;
  border: 1px solid var(--ao-border);
  background: var(--ao-surface-2);
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
}
.schema-editor-card {
  flex-shrink: 0;
}
.schema-toolbar {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  align-items: center;
}
.schema-editor-box {
  min-height: 120px;
  max-height: 520px;
  border: 1px solid var(--ao-border);
  border-radius: 8px;
  overflow: hidden;
  display: flex;
  flex-direction: column;
}
.schema-editor-box :deep(.ao-code-editor) {
  height: 100%;
  border: none;
  border-radius: 0;
}
.schema-editor-box :deep(.ao-code-textarea) {
  resize: none;
}
.schema-split-resizer {
  height: 8px;
  margin: -6px 0;
  cursor: ns-resize;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}
.schema-split-resizer::after {
  content: '';
  width: 48px;
  height: 3px;
  border-radius: 999px;
  background: var(--ao-border);
}
.schema-split-resizer:hover::after,
.schema-split-resizer.active::after {
  background: var(--el-color-primary);
}
.schema-list-card {
  flex: 1;
  min-height: 140px;
}
.schema-list-head {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}
.schema-list-scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
  gap: 8px;
  align-content: start;
}
.schema-item-card {
  padding: 10px 12px;
  border: 1px solid var(--ao-border);
  border-radius: 8px;
  background: var(--ao-surface);
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
}
</style>
