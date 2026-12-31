<script setup lang="ts">
import InlinePageContainer from '../InlinePageContainer.vue';
import { computed, ref, watch } from 'vue';
import { modKeyLabel } from '../../utils/platform';
import {
  Connection,
  CopyDocument,
  Delete,
  Download,
  Grid,
  Plus,
  Search,
  VideoPlay,
} from '@element-plus/icons-vue';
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
const SAVED_CONNS_KEY = 'api-open:local-db-conns';
const QUERY_HIST_KEY = 'api-open:local-db-history';

type DbKind = 'postgres' | 'mysql' | 'sqlite';

interface SavedConnection {
  id: string;
  label: string;
  url: string;
}

function loadJson<T>(key: string, fallback: T): T {
  try {
    const raw = localStorage.getItem(key);
    return raw ? (JSON.parse(raw) as T) : fallback;
  } catch {
    return fallback;
  }
}

const connectionUrl = ref(localStorage.getItem(LOCAL_DB_KEY) || '');
const connMode = ref<'form' | 'uri'>('form');
const dbType = ref<DbKind>('postgres');
const dbHost = ref('localhost');
const dbPort = ref('5432');
const dbName = ref('postgres');
const dbUser = ref('postgres');
const dbPass = ref('');
const sqlitePath = ref('');

function syncFormFromUrl(rawUrl: string) {
  const trimmed = rawUrl.trim();
  if (!trimmed) return;
  const lower = trimmed.toLowerCase();
  if (lower.startsWith('sqlite:')) {
    dbType.value = 'sqlite';
    sqlitePath.value = trimmed.replace(/^sqlite:\/\/\/?/i, '');
    return;
  }
  try {
    const u = new URL(trimmed);
    if (u.protocol.startsWith('mysql')) {
      dbType.value = 'mysql';
      dbPort.value = u.port || '3306';
    } else {
      dbType.value = 'postgres';
      dbPort.value = u.port || '5432';
    }
    dbHost.value = u.hostname || 'localhost';
    dbName.value = u.pathname.replace(/^\//, '') || '';
    dbUser.value = decodeURIComponent(u.username || '');
    dbPass.value = decodeURIComponent(u.password || '');
  } catch {
    // ignore partial URLs while typing
  }
}

function buildUrlFromForm(): string {
  if (dbType.value === 'sqlite') {
    const p = sqlitePath.value.trim().replace(/\\/g, '/');
    return p ? `sqlite:///${p.replace(/^\/+/, '')}` : '';
  }
  const proto = dbType.value === 'mysql' ? 'mysql' : 'postgresql';
  const user = encodeURIComponent(dbUser.value.trim() || (dbType.value === 'mysql' ? 'root' : 'postgres'));
  const pass = dbPass.value ? `:${encodeURIComponent(dbPass.value)}` : '';
  const host = dbHost.value.trim() || 'localhost';
  const port = dbPort.value.trim() || (dbType.value === 'mysql' ? '3306' : '5432');
  const name = dbName.value.trim();
  return `${proto}://${user}${pass}@${host}:${port}/${name}`;
}

syncFormFromUrl(connectionUrl.value);

function selectDbType(next: DbKind) {
  dbType.value = next;
  if (next === 'postgres') {
    if (!dbPort.value || dbPort.value === '3306') dbPort.value = '5432';
    if (!dbUser.value || dbUser.value === 'root') dbUser.value = 'postgres';
    if (!dbName.value) dbName.value = 'postgres';
  } else if (next === 'mysql') {
    if (!dbPort.value || dbPort.value === '5432') dbPort.value = '3306';
    if (!dbUser.value || dbUser.value === 'postgres') dbUser.value = 'root';
  }
  if (connMode.value === 'form') {
    connectionUrl.value = buildUrlFromForm();
  }
}

watch([dbHost, dbPort, dbName, dbUser, dbPass, sqlitePath], () => {
  if (connMode.value === 'form') {
    connectionUrl.value = buildUrlFromForm();
  }
});

function toggleConnMode() {
  if (connMode.value === 'form') {
    connectionUrl.value = buildUrlFromForm();
    connMode.value = 'uri';
  } else {
    syncFormFromUrl(connectionUrl.value);
    connMode.value = 'form';
  }
}

const savedConns = ref<SavedConnection[]>(loadJson<SavedConnection[]>(SAVED_CONNS_KEY, []));
const queryHistory = ref<string[]>(loadJson<string[]>(QUERY_HIST_KEY, []));
const sql = ref('SELECT now() AS current_time;');
const running = ref(false);
const testingConn = ref(false);
const loadingTables = ref(false);
const showConnFields = ref(true);
const editorHeight = ref(150);
const isResizingEditor = ref(false);
const tableNames = ref<string[]>([]);

function startEditorResize(e: MouseEvent) {
  e.preventDefault();
  const startY = e.clientY;
  const startH = editorHeight.value;
  isResizingEditor.value = true;
  document.body.style.userSelect = 'none';
  document.body.style.cursor = 'ns-resize';

  const onMove = (ev: MouseEvent) => {
    const next = startH + (ev.clientY - startY);
    editorHeight.value = Math.round(Math.min(440, Math.max(84, next)));
  };
  const onUp = () => {
    isResizingEditor.value = false;
    document.body.style.userSelect = '';
    document.body.style.cursor = '';
    window.removeEventListener('mousemove', onMove);
    window.removeEventListener('mouseup', onUp);
  };
  window.addEventListener('mousemove', onMove);
  window.addEventListener('mouseup', onUp);
}
const rows = ref<Array<Record<string, unknown>>>([]);
const durationMs = ref<number | null>(null);
const resultSearch = ref('');
const lastError = ref<string | null>(null);

const effectiveUrl = computed(() =>
  connMode.value === 'form' ? buildUrlFromForm() : connectionUrl.value.trim(),
);

const columns = computed(() => {
  if (!rows.value.length) return [];
  return Object.keys(rows.value[0]);
});

const filteredRows = computed(() => {
  const q = resultSearch.value.trim().toLowerCase();
  if (!q) return rows.value;
  return rows.value.filter((row) =>
    Object.values(row).some((val) => String(val ?? '').toLowerCase().includes(q)),
  );
});

function inferConnLabel(rawUrl: string): string {
  try {
    const u = new URL(rawUrl);
    const db = u.pathname.replace(/^\//, '') || 'db';
    return `${u.protocol.replace(':', '')}://${u.host}/${db}`;
  } catch {
    return rawUrl.slice(0, 36);
  }
}

function saveCurrentConnection() {
  const url = effectiveUrl.value;
  if (!url) {
    ElMessage.warning('Lengkapi detail koneksi terlebih dahulu');
    return;
  }
  if (savedConns.value.some((c) => c.url === url)) {
    ElMessage.info('Koneksi ini sudah tersimpan');
    return;
  }
  savedConns.value.unshift({
    id: `${Date.now()}`,
    label: inferConnLabel(url),
    url,
  });
  savedConns.value = savedConns.value.slice(0, 12);
  localStorage.setItem(SAVED_CONNS_KEY, JSON.stringify(savedConns.value));
  ElMessage.success('Koneksi disimpan');
}

function applySavedConnection(url: string) {
  connectionUrl.value = url;
  syncFormFromUrl(url);
}

function removeSavedConnection(id: string) {
  savedConns.value = savedConns.value.filter((c) => c.id !== id);
  localStorage.setItem(SAVED_CONNS_KEY, JSON.stringify(savedConns.value));
}

function applySnippet(kind: 'tables' | 'select' | 'count' | 'version') {
  if (kind === 'tables') {
    if (dbType.value === 'mysql') {
      sql.value = 'SHOW TABLES;';
    } else if (dbType.value === 'sqlite') {
      sql.value = "SELECT name FROM sqlite_master WHERE type='table' ORDER BY name;";
    } else {
      sql.value =
        "SELECT table_schema, table_name\nFROM information_schema.tables\nWHERE table_schema = 'public'\nORDER BY table_name;";
    }
  } else if (kind === 'select') {
    sql.value = 'SELECT *\nFROM table_name\nLIMIT 50;';
  } else if (kind === 'count') {
    sql.value = 'SELECT COUNT(*) AS total\nFROM table_name;';
  } else {
    sql.value = dbType.value === 'sqlite' ? 'SELECT sqlite_version() AS version;' : 'SELECT version();';
  }
}

async function testConnection() {
  const url = effectiveUrl.value;
  if (!url) {
    ElMessage.warning('Lengkapi koneksi database terlebih dahulu');
    return;
  }
  testingConn.value = true;
  lastError.value = null;
  try {
    const res = await executeDbQuery(url, 'SELECT 1 AS ok;');
    localStorage.setItem(LOCAL_DB_KEY, url);
    ElMessage.success(`Terhubung ke ${dbType.value.toUpperCase()} (${res.durationMs} ms)`);
  } catch (err) {
    lastError.value = err instanceof Error ? err.message : 'Koneksi gagal';
    ElMessage.error(lastError.value);
  } finally {
    testingConn.value = false;
  }
}

async function loadTables() {
  const url = effectiveUrl.value;
  if (!url) {
    ElMessage.warning('Lengkapi koneksi database terlebih dahulu');
    return;
  }
  loadingTables.value = true;
  lastError.value = null;
  try {
    const q =
      dbType.value === 'mysql'
        ? 'SHOW TABLES;'
        : dbType.value === 'sqlite'
          ? "SELECT name FROM sqlite_master WHERE type='table' ORDER BY name;"
          : "SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' ORDER BY table_name;";
    const res = await executeDbQuery(url, q);
    const list = (res.rows as Array<Record<string, unknown>>)
      .map((r) => String(Object.values(r)[0] ?? '').trim())
      .filter(Boolean);
    tableNames.value = list;
    if (!list.length) {
      ElMessage.info('Tidak ada tabel ditemukan');
    } else {
      ElMessage.success(`Ditemukan ${list.length} tabel`);
    }
  } catch (err) {
    lastError.value = err instanceof Error ? err.message : 'Gagal memuat daftar tabel';
    ElMessage.error(lastError.value);
  } finally {
    loadingTables.value = false;
  }
}

function previewTable(table: string) {
  const quoted = dbType.value === 'mysql' ? `\`${table}\`` : `"${table}"`;
  sql.value = `SELECT *\nFROM ${quoted}\nLIMIT 50;`;
  void runQuery();
}

async function runQuery() {
  if (!sql.value.trim()) return;
  const cleanUrl = effectiveUrl.value;
  if (!cleanUrl) {
    ElMessage.warning('Lengkapi koneksi database terlebih dahulu');
    return;
  }
  running.value = true;
  lastError.value = null;
  try {
    const cleanSql = sql.value.trim();
    localStorage.setItem(LOCAL_DB_KEY, cleanUrl);
    queryHistory.value = [
      cleanSql,
      ...queryHistory.value.filter((q) => q !== cleanSql),
    ].slice(0, 12);
    localStorage.setItem(QUERY_HIST_KEY, JSON.stringify(queryHistory.value));

    const res = await executeDbQuery(cleanUrl, sql.value);
    rows.value = res.rows as Array<Record<string, unknown>>;
    durationMs.value = res.durationMs;
    ElMessage.success(`Returned ${rows.value.length} row(s) in ${res.durationMs}ms`);
  } catch (err) {
    lastError.value = err instanceof Error ? err.message : 'Query failed';
    ElMessage.error(lastError.value);
  } finally {
    running.value = false;
  }
}

async function copyResultsJson() {
  await navigator.clipboard.writeText(JSON.stringify(filteredRows.value, null, 2));
  ElMessage.success('Copied results as JSON');
}

function exportResultsCsv() {
  if (!columns.value.length) return;
  const escapeCsv = (val: unknown) => {
    const str = val == null ? '' : typeof val === 'object' ? JSON.stringify(val) : String(val);
    return /[",\n\r]/.test(str) ? `"${str.replace(/"/g, '""')}"` : str;
  };
  const lines = [
    columns.value.map(escapeCsv).join(','),
    ...filteredRows.value.map((r) => columns.value.map((c) => escapeCsv(r[c])).join(',')),
  ];
  const blob = new Blob([lines.join('\n')], { type: 'text/csv;charset=utf-8' });
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = `query-result-${Date.now()}.csv`;
  a.click();
  URL.revokeObjectURL(a.href);
}
</script>

<template>
  <InlinePageContainer
    :visible="visible"
    title="Local Database SQL Client (Desktop)"
    subtitle="Pilih jenis database lokal, sambungkan, jelajahi tabel, dan jalankan SQL"
    @update:visible="emit('update:visible', $event)"
  >
    <div
      class="db-page-root"
      @keydown.ctrl.enter.prevent="runQuery"
      @keydown.meta.enter.prevent="runQuery"
    >
      <!-- Connection Builder Card -->
      <div class="db-card db-conn-card">
        <div class="db-conn-top">
          <div class="db-type-pills" role="tablist" aria-label="Database Type">
            <button
              type="button"
              class="db-type-pill"
              :class="{ active: dbType === 'postgres' }"
              @click="selectDbType('postgres')"
            >
              PostgreSQL
            </button>
            <button
              type="button"
              class="db-type-pill"
              :class="{ active: dbType === 'mysql' }"
              @click="selectDbType('mysql')"
            >
              MySQL / MariaDB
            </button>
            <button
              type="button"
              class="db-type-pill"
              :class="{ active: dbType === 'sqlite' }"
              @click="selectDbType('sqlite')"
            >
              SQLite File
            </button>
          </div>

          <div class="db-snippet-group">
            <el-button size="small" plain @click="showConnFields = !showConnFields">
              {{ showConnFields ? 'Ringkas' : 'Atur Koneksi' }}
            </el-button>
            <el-button v-if="showConnFields" size="small" plain @click="toggleConnMode">
              {{ connMode === 'form' ? 'Paste URL Manual' : 'Mode Form Mudah' }}
            </el-button>
            <el-button
              size="small"
              plain
              :icon="Connection"
              :loading="testingConn"
              @click="testConnection"
            >
              Test Koneksi
            </el-button>
            <el-button
              size="small"
              plain
              :icon="Grid"
              :loading="loadingTables"
              @click="loadTables"
            >
              Lihat Tabel
            </el-button>
            <el-button
              size="small"
              plain
              :icon="Plus"
              @click="saveCurrentConnection"
            >
              Simpan
            </el-button>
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
        </div>

        <!-- Guided Form Mode -->
        <div v-if="showConnFields && connMode === 'form'">
          <div v-if="dbType === 'sqlite'" class="db-form-sqlite">
            <el-input
              v-model="sqlitePath"
              size="default"
              placeholder="Contoh: C:/data/bengkel.sqlite atau /home/user/app.db"
              clearable
            >
              <template #prepend>File Path</template>
            </el-input>
          </div>
          <div v-else class="db-form-grid">
            <el-input v-model="dbHost" size="default" placeholder="localhost">
              <template #prepend>Host</template>
            </el-input>
            <el-input v-model="dbPort" size="default" :placeholder="dbType === 'mysql' ? '3306' : '5432'">
              <template #prepend>Port</template>
            </el-input>
            <el-input v-model="dbName" size="default" placeholder="nama_database">
              <template #prepend>Database</template>
            </el-input>
            <el-input v-model="dbUser" size="default" :placeholder="dbType === 'mysql' ? 'root' : 'postgres'">
              <template #prepend>User</template>
            </el-input>
            <el-input v-model="dbPass" size="default" show-password placeholder="(opsional)">
              <template #prepend>Password</template>
            </el-input>
          </div>
        </div>

        <!-- Raw URI Mode -->
        <div v-else-if="showConnFields" class="db-conn-row">
          <el-input
            v-model="connectionUrl"
            size="default"
            show-password
            placeholder="postgresql://postgres:pass@localhost:5432/mydb | mysql://root@localhost:3306/mydb | sqlite:///C:/path/db.sqlite"
            clearable
            style="flex: 1"
          />
        </div>

        <!-- Saved Connections + Loaded Tables -->
        <div v-if="savedConns.length" class="db-saved-row">
          <span class="db-muted-label">Tersimpan:</span>
          <div v-for="c in savedConns" :key="c.id" class="db-saved-chip">
            <button
              type="button"
              class="db-chip-btn"
              :class="{ active: effectiveUrl === c.url }"
              @click="applySavedConnection(c.url)"
            >
              {{ c.label }}
            </button>
            <button
              type="button"
              class="db-chip-del"
              title="Hapus koneksi"
              @click="removeSavedConnection(c.id)"
            >
              <el-icon><Delete /></el-icon>
            </button>
          </div>
        </div>

        <div v-if="tableNames.length" class="db-saved-row">
          <span class="db-muted-label">Tabel ({{ tableNames.length }}):</span>
          <el-button
            v-for="tbl in tableNames"
            :key="tbl"
            size="small"
            plain
            type="primary"
            style="height: 24px; padding: 0 8px; margin-left: 0"
            @click="previewTable(tbl)"
          >
            {{ tbl }}
          </el-button>
        </div>
      </div>

      <!-- SQL Editor Card -->
      <div class="db-card db-editor-card">
        <div class="db-editor-toolbar">
          <div class="db-snippet-group">
            <span class="db-muted-label">Template Cepat:</span>
            <el-button size="small" plain @click="applySnippet('tables')">List Tables</el-button>
            <el-button size="small" plain @click="applySnippet('select')">SELECT *</el-button>
            <el-button size="small" plain @click="applySnippet('count')">COUNT(*)</el-button>
            <el-button size="small" plain @click="applySnippet('version')">Version</el-button>
          </div>
          <div class="db-snippet-group">
            <el-select
              v-if="queryHistory.length"
              model-value=""
              size="small"
              placeholder="Riwayat Query..."
              style="width: 180px"
              @update:model-value="(val: string) => { if (val) sql = val; }"
            >
              <el-option
                v-for="(q, idx) in queryHistory"
                :key="idx"
                :label="q.replace(/\s+/g, ' ').slice(0, 48)"
                :value="q"
              />
            </el-select>
            <el-tag size="small" type="info" effect="plain">{{ modKeyLabel }}+Enter</el-tag>
          </div>
        </div>

        <div class="db-editor-box" :style="{ height: `${editorHeight}px` }">
          <CodeEditor
            v-model="sql"
            language="text"
            :rows="5"
            placeholder="SELECT * FROM ..."
          />
        </div>
      </div>

      <div
        class="db-split-resizer"
        :class="{ active: isResizingEditor }"
        title="Seret atas/bawah untuk atur ukuran editor & hasil"
        @mousedown="startEditorResize"
        @dblclick="editorHeight = editorHeight > 180 ? 136 : 260"
      />

      <!-- Error Banner -->
      <el-alert
        v-if="lastError"
        :title="lastError"
        type="error"
        show-icon
        closable
        @close="lastError = null"
      />

      <!-- Results Card -->
      <div class="db-card db-results-card">
        <div class="db-results-head">
          <div class="db-snippet-group">
            <span class="db-section-title">Hasil Query</span>
            <el-tag v-if="durationMs !== null" size="small" type="success" effect="plain">
              {{ filteredRows.length }} baris • {{ durationMs }} ms
            </el-tag>
          </div>
          <div v-if="rows.length" class="db-snippet-group">
            <el-input
              v-model="resultSearch"
              size="small"
              clearable
              :prefix-icon="Search"
              placeholder="Cari di hasil..."
              style="width: 180px"
            />
            <el-button size="small" :icon="CopyDocument" @click="copyResultsJson">
              JSON
            </el-button>
            <el-button size="small" :icon="Download" @click="exportResultsCsv">
              CSV
            </el-button>
          </div>
        </div>

        <div v-if="rows.length" class="db-table-wrap">
          <el-table :data="filteredRows" size="default" border stripe height="100%">
            <el-table-column
              v-for="col in columns"
              :key="col"
              :prop="col"
              :label="col"
              min-width="140"
              show-overflow-tooltip
            />
          </el-table>
        </div>
        <div v-else class="db-empty-wrap">
          <el-empty
            :description="durationMs !== null ? 'Query berhasil — 0 baris dikembalikan' : `Pilih database di atas, klik Lihat Tabel atau tulis query lalu tekan Run SQL (${modKeyLabel}+Enter)`"
            :image-size="52"
          />
        </div>
      </div>
    </div>
  </InlinePageContainer>
</template>

<style scoped>
.db-page-root {
  height: 100%;
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-height: 0;
}
.db-card {
  padding: 12px 14px;
  border-radius: 10px;
  border: 1px solid var(--ao-border);
  background: var(--ao-surface-2);
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
}
.db-conn-card,
.db-editor-card {
  flex-shrink: 0;
}
.db-conn-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
}
.db-type-pills {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px;
  border-radius: 8px;
  border: 1px solid var(--ao-border);
  background: var(--ao-surface);
}
.db-type-pill {
  border: none;
  border-radius: 6px;
  padding: 5px 11px;
  background: transparent;
  color: var(--ao-text-muted);
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  transition: background-color 0.14s ease, color 0.14s ease;
}
.db-type-pill:hover {
  color: var(--ao-text);
}
.db-type-pill.active {
  background: var(--el-color-primary);
  color: #ffffff;
}
.db-form-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(175px, 1fr));
  gap: 8px;
}
.db-form-sqlite {
  display: flex;
}
.db-conn-row {
  display: flex;
  gap: 8px;
  align-items: center;
  flex-wrap: wrap;
}
.db-saved-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}
.db-muted-label {
  font-size: 11.5px;
  font-weight: 600;
  color: var(--ao-text-muted);
}
.db-saved-chip {
  display: inline-flex;
  align-items: center;
  border: 1px solid var(--ao-border);
  border-radius: 6px;
  overflow: hidden;
  background: var(--ao-surface);
}
.db-chip-btn {
  border: none;
  background: transparent;
  color: var(--ao-text);
  font-size: 11.5px;
  padding: 3px 8px;
  cursor: pointer;
}
.db-chip-btn.active {
  color: var(--el-color-primary);
  font-weight: 600;
}
.db-chip-del {
  border: none;
  border-left: 1px solid var(--ao-border);
  background: transparent;
  color: var(--ao-text-muted);
  padding: 3px 6px;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
}
.db-chip-del:hover {
  color: var(--el-color-danger);
}
.db-editor-toolbar,
.db-results-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
}
.db-snippet-group {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}
.db-snippet-group .el-button + .el-button {
  margin-left: 0;
}
.db-editor-box {
  min-height: 84px;
  max-height: 440px;
  border: 1px solid var(--ao-border);
  border-radius: 8px;
  overflow: hidden;
  display: flex;
  flex-direction: column;
}
.db-editor-box :deep(.ao-code-editor) {
  height: 100%;
  border: none;
  border-radius: 0;
}
.db-editor-box :deep(.ao-code-textarea) {
  resize: none;
}
.db-split-resizer {
  height: 8px;
  margin: -6px 0;
  cursor: ns-resize;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}
.db-split-resizer::after {
  content: '';
  width: 48px;
  height: 3px;
  border-radius: 999px;
  background: var(--ao-border);
  transition: background-color 0.15s ease;
}
.db-split-resizer:hover::after,
.db-split-resizer.active::after {
  background: var(--el-color-primary);
}
.db-results-card {
  flex: 1;
  min-height: 200px;
}
.db-section-title {
  font-size: 13px;
  font-weight: 700;
  color: var(--ao-text);
}
.db-table-wrap {
  flex: 1;
  min-height: 0;
  overflow: hidden;
  border-radius: 6px;
}
.db-empty-wrap {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
}
</style>
