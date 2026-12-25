<script setup lang="ts">
import { computed, ref } from 'vue';
import type { KeyValueItem } from '@api-open/shared';
import { Delete, Edit, Grid, Plus } from '@element-plus/icons-vue';

const props = defineProps<{
  rows: KeyValueItem[];
  keyPlaceholder?: string;
  valuePlaceholder?: string;
}>();

const bulkMode = ref(false);
const bulkText = ref('');

const activeCount = computed(
  () => props.rows.filter((r) => r.enabled && (r.key.trim() || r.value.trim())).length,
);

const hasContent = computed(
  () =>
    props.rows.length > 1 ||
    props.rows.some((r) => r.key.trim() || r.value.trim() || r.description?.trim()),
);

function makeRow(partial?: Partial<KeyValueItem>): KeyValueItem {
  return {
    id: Math.random().toString(36).slice(2, 10),
    key: '',
    value: '',
    description: '',
    enabled: true,
    ...partial,
  };
}

function addRow() {
  props.rows.push(makeRow());
}

function clearAllRows() {
  props.rows.splice(0, props.rows.length, makeRow());
  if (bulkMode.value) bulkText.value = '';
}

function removeRow(index: number) {
  if (props.rows.length === 1) {
    props.rows[0].key = '';
    props.rows[0].value = '';
    props.rows[0].description = '';
    props.rows[0].enabled = true;
    return;
  }
  props.rows.splice(index, 1);
}

function rowsToBulkText(): string {
  return props.rows
    .filter((r) => r.key.trim() || r.value.trim())
    .map((r) => `${r.enabled ? '' : '// '}${r.key}:${r.value}`)
    .join('\n');
}

function applyBulkTextToRows(text: string) {
  const lines = text.split(/\r?\n/);
  const parsed: KeyValueItem[] = [];
  for (const rawLine of lines) {
    const trimmed = rawLine.trim();
    if (!trimmed) continue;
    let enabled = true;
    let content = rawLine;
    if (trimmed.startsWith('//')) {
      enabled = false;
      content = trimmed.slice(2).replace(/^\s+/, '');
    }
    const colonIdx = content.indexOf(':');
    const key =
      colonIdx >= 0 ? content.slice(0, colonIdx).trim() : content.trim();
    const value = colonIdx >= 0 ? content.slice(colonIdx + 1).trim() : '';
    parsed.push(makeRow({ key, value, enabled }));
  }
  if (!parsed.length) {
    parsed.push(makeRow());
  }
  props.rows.splice(0, props.rows.length, ...parsed);
}

function toggleBulkMode() {
  if (!bulkMode.value) {
    bulkText.value = rowsToBulkText();
    bulkMode.value = true;
  } else {
    applyBulkTextToRows(bulkText.value);
    bulkMode.value = false;
  }
}

function rowClassName({ row }: { row: KeyValueItem }) {
  return row.enabled ? 'kv-row-enabled' : 'kv-row-disabled';
}
</script>

<template>
  <div class="kv-table">
    <div class="kv-toolbar">
      <div class="kv-toolbar-left">
        <span class="kv-count-pill">
          {{ activeCount }} active
        </span>
        <el-button
          v-if="!bulkMode"
          size="small"
          plain
          :icon="Plus"
          @click="addRow"
        >
          Add Row
        </el-button>
        <el-button
          v-if="hasContent"
          size="small"
          text
          type="danger"
          :icon="Delete"
          @click="clearAllRows"
        >
          Clear
        </el-button>
      </div>
      <div class="kv-toolbar-right">
        <el-button
          plain
          size="small"
          :type="bulkMode ? 'primary' : 'default'"
          :icon="bulkMode ? Grid : Edit"
          @click="toggleBulkMode"
        >
          {{ bulkMode ? 'Key-Value Edit' : 'Bulk Edit' }}
        </el-button>
      </div>
    </div>

    <el-input
      v-if="bulkMode"
      v-model="bulkText"
      type="textarea"
      :rows="8"
      class="kv-bulk-input"
      placeholder="Rows are separated by new lines&#10;Keys and values are separated by :&#10;Prepend // to any row you want to add but keep disabled"
      @input="applyBulkTextToRows(bulkText)"
    />

    <div v-else class="kv-table-shell">
      <el-table
        :data="rows"
        size="small"
        border
        style="width: 100%"
        :row-class-name="rowClassName"
      >
        <el-table-column width="42" align="center">
          <template #default="{ row }">
            <el-checkbox v-model="row.enabled" />
          </template>
        </el-table-column>
        <el-table-column label="Key" min-width="140">
          <template #default="{ row }">
            <el-input
              v-model="row.key"
              size="small"
              class="kv-mono-input"
              :placeholder="keyPlaceholder ?? 'Key'"
            />
          </template>
        </el-table-column>
        <el-table-column label="Value" min-width="160">
          <template #default="{ row }">
            <el-input
              v-model="row.value"
              size="small"
              class="kv-mono-input"
              :placeholder="valuePlaceholder ?? 'Value'"
            />
          </template>
        </el-table-column>
        <el-table-column label="Description" min-width="130">
          <template #default="{ row }">
            <el-input
              v-model="row.description"
              size="small"
              placeholder="Description"
            />
          </template>
        </el-table-column>
        <el-table-column width="46" align="center">
          <template #default="{ $index }">
            <el-button
              class="kv-del-btn"
              :icon="Delete"
              link
              type="danger"
              title="Remove row"
              @click="removeRow($index)"
            />
          </template>
        </el-table-column>
      </el-table>
    </div>
  </div>
</template>

<style scoped>
.kv-table {
  width: 100%;
  min-width: 0;
}
.kv-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 8px;
}
.kv-toolbar-left,
.kv-toolbar-right {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.kv-count-pill {
  display: inline-flex;
  align-items: center;
  height: 24px;
  padding: 0 8px;
  border-radius: 6px;
  border: 1px solid var(--ao-border);
  background: var(--ao-surface-2);
  color: var(--ao-text-muted);
  font-size: 11px;
  font-weight: 600;
}
.kv-table-shell {
  width: 100%;
  border: 1px solid var(--ao-border);
  border-radius: 8px;
  overflow-x: auto;
  overflow-y: hidden;
  background: var(--ao-surface-1);
}
.kv-bulk-input :deep(textarea) {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12.5px;
  line-height: 1.6;
  border-radius: 8px;
}
.kv-table-shell :deep(.el-table) {
  --el-table-border-color: var(--ao-border);
  --el-table-header-bg-color: var(--ao-surface-2);
  background: transparent;
}
.kv-table-shell :deep(.el-table--border::before),
.kv-table-shell :deep(.el-table--border::after),
.kv-table-shell :deep(.el-table__inner-wrapper::before),
.kv-table-shell :deep(.el-table__border-left-patch) {
  display: none;
}
.kv-table-shell :deep(.el-table .cell) {
  padding: 0 6px;
  text-overflow: clip;
}
.kv-table-shell :deep(.el-table th.el-table__cell) {
  font-size: 11px;
  font-weight: 600;
  text-transform: uppercase;
  letter-spacing: 0.04em;
  color: var(--ao-text-muted);
  padding: 7px 6px;
  border-right: 1px solid var(--ao-border);
  border-bottom: 1px solid var(--ao-border);
}
.kv-table-shell :deep(.el-table td.el-table__cell) {
  padding: 3px 6px;
  border-right: 1px solid var(--ao-border);
  border-bottom: 1px solid var(--ao-border);
}
.kv-table-shell :deep(.el-table th.el-table__cell:last-child),
.kv-table-shell :deep(.el-table td.el-table__cell:last-child) {
  border-right: none;
}
.kv-table-shell :deep(.el-table tr:last-child td.el-table__cell) {
  border-bottom: none;
}
.kv-table-shell :deep(.el-table td.el-table__cell:focus-within) {
  background: color-mix(in srgb, var(--el-color-primary) 7%, transparent);
}
.kv-table-shell :deep(.el-table .el-input__wrapper),
.kv-table-shell :deep(.el-table .el-input__wrapper:hover),
.kv-table-shell :deep(.el-table .el-input__wrapper.is-focus) {
  box-shadow: none !important;
  background-color: transparent !important;
  padding-left: 4px;
  padding-right: 4px;
}
.kv-mono-input :deep(.el-input__inner) {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
}
.kv-del-btn {
  opacity: 0.55;
  transition: opacity 0.15s ease;
}
.kv-del-btn:hover {
  opacity: 1;
}
.kv-table-shell :deep(.kv-row-disabled td:not(:first-child):not(:last-child)) {
  opacity: 0.42;
  transition: opacity 0.15s ease;
}
.kv-table-shell :deep(.kv-row-enabled td) {
  opacity: 1;
  transition: opacity 0.15s ease;
}
</style>
