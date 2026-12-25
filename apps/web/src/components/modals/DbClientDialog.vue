<script setup lang="ts">
import InlinePageContainer from '../InlinePageContainer.vue';
import { computed, ref } from 'vue';
import { VideoPlay } from '@element-plus/icons-vue';
import { ElMessage } from 'element-plus';
import { executeDbQuery } from '../../services/proxyService';
import CodeEditor from '../CodeEditor.vue';

defineProps<{
  visible: boolean;
}>();

const emit = defineEmits<{
  (e: 'update:visible', val: boolean): void;
}>();

const LOCAL_DB_KEY = 'api-open:local-db-url';
const connectionUrl = ref(localStorage.getItem(LOCAL_DB_KEY) || '');
const sql = ref('SELECT now() AS current_time;');
const running = ref(false);
const rows = ref<Array<Record<string, unknown>>>([]);
const durationMs = ref<number | null>(null);

const columns = computed(() => {
  if (!rows.value.length) return [];
  return Object.keys(rows.value[0]);
});

async function runQuery() {
  if (!sql.value.trim()) return;
  if (!connectionUrl.value.trim()) {
    ElMessage.warning('Masukkan URL database lokal terlebih dahulu (postgresql://, mysql://, atau sqlite://)');
    return;
  }
  running.value = true;
  try {
    localStorage.setItem(LOCAL_DB_KEY, connectionUrl.value.trim());
    const res = await executeDbQuery(connectionUrl.value.trim(), sql.value);
    rows.value = res.rows as Array<Record<string, unknown>>;
    durationMs.value = res.durationMs;
    ElMessage.success(`Returned ${rows.value.length} row(s) in ${res.durationMs}ms`);
  } catch (err) {
    ElMessage.error(err instanceof Error ? err.message : 'Query failed');
  } finally {
    running.value = false;
  }
}
</script>

<template>
  <InlinePageContainer
    :visible="visible"
    title="Local Database SQL Client (Desktop)"
    subtitle="Query local PostgreSQL, MySQL, or SQLite databases directly"
    @update:visible="emit('update:visible', $event)"
  >
    <div style="display: flex; flex-direction: column; gap: 10px">
      <div style="display: flex; gap: 8px; align-items: center">
        <el-input
          v-model="connectionUrl"
          size="small"
          placeholder="postgresql://postgres:pass@localhost:5432/mydb | mysql://root@localhost:3306/mydb | sqlite:///C:/path/db.sqlite"
          clearable
        />
        <el-button
          size="small"
          type="primary"
          :icon="VideoPlay"
          :loading="running"
          @click="runQuery"
        >
          Run SQL
        </el-button>
      </div>

      <CodeEditor
        v-model="sql"
        language="text"
        :rows="5"
        placeholder="SELECT * FROM ..."
      />

      <div v-if="durationMs !== null" style="font-size: 12px; color: var(--ao-text-muted)">
        {{ rows.length }} row(s) • {{ durationMs }} ms
      </div>

      <el-table v-if="rows.length" :data="rows" size="small" border max-height="280">
        <el-table-column
          v-for="col in columns"
          :key="col"
          :prop="col"
          :label="col"
          min-width="130"
        />
      </el-table>
    </div>
  </InlinePageContainer>
</template>
