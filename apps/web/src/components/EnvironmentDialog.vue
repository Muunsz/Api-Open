<script setup lang="ts">
import InlinePageContainer from "./InlinePageContainer.vue";
import { computed, ref, watch } from "vue";
import type { EnvVariable } from "@api-open/shared";
import {
  Check,
  Delete,
  Download,
  Lock,
  Plus,
  Search,
  Unlock,
  Upload,
} from "@element-plus/icons-vue";
import { ElMessage } from "element-plus";
import { downloadBlobFile } from "../services/exportService";
import { useWorkspaceStore } from "../stores/workspace";

const props = defineProps<{
  visible: boolean;
  initialEnvId?: string;
}>();

const emit = defineEmits<{
  (e: "update:visible", val: boolean): void;
}>();

const ws = useWorkspaceStore();
const newEnvName = ref("");
const editingEnvId = ref("");
const deletingEnv = ref(false);
const savingVars = ref(false);
const varSearch = ref("");
const editingEnvVars = ref<EnvVariable[]>([]);
const envFileInput = ref<HTMLInputElement | null>(null);

function uid(): string {
  return Math.random().toString(36).slice(2, 10);
}

const filteredEnvVars = computed(() => {
  const q = varSearch.value.trim().toLowerCase();
  if (!q) return editingEnvVars.value;
  return editingEnvVars.value.filter(
    (v) =>
      v.key.toLowerCase().includes(q) || v.value.toLowerCase().includes(q),
  );
});

const isEditingActiveEnv = computed(
  () => Boolean(editingEnvId.value) && ws.activeEnvId === editingEnvId.value,
);

async function handleImportEnvFile(e: Event) {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  try {
    const text = await file.text();
    let envName =
      file.name.replace(/\.(postman_environment\.json|json|env)$/i, "") ||
      "Imported Env";
    let vars: EnvVariable[] = [];

    if (file.name.endsWith(".json")) {
      const parsed = JSON.parse(text) as {
        name?: string;
        values?: Array<{
          key?: string;
          value?: string;
          enabled?: boolean;
          type?: string;
        }>;
      };
      if (parsed.name) envName = parsed.name;
      if (Array.isArray(parsed.values)) {
        vars = parsed.values
          .filter((v) => v.key)
          .map((v) => ({
            id: uid(),
            key: String(v.key),
            value: String(v.value ?? ""),
            isSecret: v.type === "secret",
            enabled: v.enabled !== false,
          }));
      }
    } else {
      for (const rawLine of text.split(/\r?\n/)) {
        const line = rawLine.trim();
        if (!line || line.startsWith("#")) continue;
        const eqIdx = line.indexOf("=");
        if (eqIdx <= 0) continue;
        const key = line.slice(0, eqIdx).trim();
        let val = line.slice(eqIdx + 1).trim();
        if (
          (val.startsWith('"') && val.endsWith('"')) ||
          (val.startsWith("'") && val.endsWith("'"))
        ) {
          val = val.slice(1, -1);
        }
        vars.push({
          id: uid(),
          key,
          value: val,
          isSecret: /secret|token|password|key/i.test(key),
          enabled: true,
        });
      }
    }

    await ws.createEnvironment(envName, vars);
    if (ws.activeEnvId) selectEnvForEdit(ws.activeEnvId);
    ElMessage.success(`Imported "${envName}" (${vars.length} variables)`);
  } catch (err) {
    ElMessage.error(err instanceof Error ? err.message : "Import failed");
  } finally {
    input.value = "";
  }
}

function exportCurrentEnv(format: "postman" | "dotenv") {
  const found = ws.environments.find((e) => e.id === editingEnvId.value);
  if (!found) return;
  const safeName = found.name.replace(/[^a-zA-Z0-9_-]/g, "_");
  if (format === "dotenv") {
    const content = editingEnvVars.value
      .filter((v) => v.enabled && v.key.trim())
      .map((v) => `${v.key.trim()}=${JSON.stringify(v.value ?? "")}`)
      .join("\n");
    downloadBlobFile(`${content}\n`, `${safeName}.env`, "text/plain");
    return;
  }
  const postmanEnv = {
    id: found.id,
    name: found.name,
    values: editingEnvVars.value.map((v) => ({
      key: v.key,
      value: v.value,
      type: v.isSecret ? "secret" : "default",
      enabled: v.enabled,
    })),
    _postman_variable_scope: "environment",
  };
  downloadBlobFile(
    JSON.stringify(postmanEnv, null, 2),
    `${safeName}.postman_environment.json`,
    "application/json",
  );
}

function selectEnvForEdit(envId: string) {
  editingEnvId.value = envId;
  const found = ws.environments.find((e) => e.id === envId);
  editingEnvVars.value = found ? found.variables.map((v) => ({ ...v })) : [];
}

watch(
  () => [props.visible, props.initialEnvId, ws.environments] as const,
  ([vis, initId, envs]) => {
    if (!vis) return;
    if (!envs.length) {
      editingEnvId.value = "";
      editingEnvVars.value = [];
      return;
    }
    const targetId =
      initId && envs.some((e) => e.id === initId)
        ? initId
        : editingEnvId.value && envs.some((e) => e.id === editingEnvId.value)
          ? editingEnvId.value
          : ws.activeEnvId && envs.some((e) => e.id === ws.activeEnvId)
            ? ws.activeEnvId
            : envs[0].id;
    selectEnvForEdit(targetId);
  },
  { immediate: true, deep: true },
);

async function handleCreateEnv() {
  if (!newEnvName.value.trim()) return;
  await ws.createEnvironment(newEnvName.value.trim(), []);
  newEnvName.value = "";
  if (ws.activeEnvId) selectEnvForEdit(ws.activeEnvId);
}

function addEnvVarRow() {
  editingEnvVars.value.push({
    id: uid(),
    key: "",
    value: "",
    isSecret: false,
    enabled: true,
  });
}

function removeEnvVarRow(id: string) {
  editingEnvVars.value = editingEnvVars.value.filter((v) => v.id !== id);
}

async function handleDeleteEnv() {
  if (!editingEnvId.value) return;
  deletingEnv.value = true;
  try {
    await ws.deleteEnvironment(editingEnvId.value);
    ElMessage.success("Environment deleted");
    emit("update:visible", false);
  } catch (err) {
    ElMessage.error(
      err instanceof Error ? err.message : "Failed to delete environment",
    );
  } finally {
    deletingEnv.value = false;
  }
}

async function saveEnvVars() {
  if (!editingEnvId.value) return;
  savingVars.value = true;
  try {
    await ws.updateEnvironment(editingEnvId.value, {
      variables: editingEnvVars.value,
    });
    ElMessage.success("Environment variables saved");
    emit("update:visible", false);
  } catch (err) {
    ElMessage.error(
      err instanceof Error
        ? err.message
        : "Failed to save environment variables",
    );
  } finally {
    savingVars.value = false;
  }
}
</script>

<template>
  <InlinePageContainer
    :visible="visible"
    title="Manage Environments"
    subtitle="Create, import, and manage environment variables across your workspace"
    @update:visible="emit('update:visible', $event)"
  >
    <div class="env-page-root">
      <!-- Top Bar: Create / Import & Select Environment -->
      <div class="env-card env-toolbar-card">
        <div class="env-bar-group">
          <el-select
            v-if="ws.environments.length"
            v-model="editingEnvId"
            size="small"
            style="width: 190px"
            @change="selectEnvForEdit"
          >
            <el-option
              v-for="env in ws.environments"
              :key="env.id"
              :label="env.name"
              :value="env.id"
            />
          </el-select>
          <el-tag
            v-if="isEditingActiveEnv"
            size="small"
            type="success"
            effect="light"
          >
            <el-icon style="margin-right: 3px"><Check /></el-icon> Active
          </el-tag>
          <el-button
            v-else-if="editingEnvId"
            size="small"
            plain
            @click="ws.activeEnvId = editingEnvId"
          >
            Set Active
          </el-button>
          <el-button
            v-if="editingEnvId && ws.currentUserRole === 'OWNER'"
            size="small"
            :type="
              ws.protectedEnvIds.includes(editingEnvId) ? 'warning' : 'default'
            "
            plain
            :icon="ws.protectedEnvIds.includes(editingEnvId) ? Unlock : Lock"
            @click="ws.toggleEnvProtection(editingEnvId)"
          >
            {{
              ws.protectedEnvIds.includes(editingEnvId)
                ? "Unlock"
                : "Lock"
            }}
          </el-button>
          <el-button
            v-if="editingEnvId"
            size="small"
            type="danger"
            plain
            :icon="Delete"
            :loading="deletingEnv"
            @click="handleDeleteEnv"
          >
            Delete
          </el-button>
        </div>

        <div class="env-bar-group">
          <el-input
            v-model="newEnvName"
            size="small"
            placeholder="New environment..."
            style="width: 170px"
            @keyup.enter="handleCreateEnv"
          />
          <el-button
            size="small"
            type="primary"
            :icon="Plus"
            @click="handleCreateEnv"
          >
            Create
          </el-button>
          <el-button size="small" :icon="Upload" @click="envFileInput?.click()">
            Import
          </el-button>
          <input
            ref="envFileInput"
            type="file"
            accept=".env,.json,application/json,text/plain"
            style="display: none"
            @change="handleImportEnvFile"
          />
        </div>
      </div>

      <!-- Variables Table Card -->
      <div v-if="ws.environments.length" class="env-card env-table-card">
        <div class="env-table-head">
          <div class="env-bar-group">
            <span class="env-section-title">Variables</span>
            <el-tag size="small" type="info" effect="plain">
              {{ editingEnvVars.length }}
            </el-tag>
          </div>
          <div class="env-bar-group">
            <el-input
              v-model="varSearch"
              size="small"
              clearable
              :prefix-icon="Search"
              placeholder="Filter variables..."
              style="width: 180px"
            />
            <el-button size="small" plain :icon="Plus" @click="addEnvVarRow">
              Add Variable
            </el-button>
          </div>
        </div>

        <div class="env-table-wrap">
          <el-table
            :data="filteredEnvVars"
            size="default"
            border
            style="width: 100%"
            empty-text="No variables yet. Click Add Variable to create one."
          >
            <el-table-column width="52" align="center">
              <template #default="{ row }">
                <el-checkbox v-model="row.enabled" />
              </template>
            </el-table-column>
            <el-table-column label="Variable" min-width="160">
              <template #default="{ row }">
                <el-input
                  v-model="row.key"
                  size="default"
                  class="code-area"
                  placeholder="base_url"
                />
              </template>
            </el-table-column>
            <el-table-column label="Value" min-width="220">
              <template #default="{ row }">
                <el-input
                  v-model="row.value"
                  size="default"
                  class="code-area"
                  :type="row.isSecret ? 'password' : 'text'"
                  :show-password="Boolean(row.isSecret)"
                  placeholder="https://api.example.com"
                />
              </template>
            </el-table-column>
            <el-table-column label="Secret" width="76" align="center">
              <template #default="{ row }">
                <el-checkbox v-model="row.isSecret" />
              </template>
            </el-table-column>
            <el-table-column label="" width="64" align="center">
              <template #default="{ row }">
                <el-button
                  size="small"
                  text
                  type="danger"
                  :icon="Delete"
                  title="Remove variable"
                  @click="removeEnvVarRow(row.id)"
                />
              </template>
            </el-table-column>
          </el-table>
        </div>

        <div class="env-footer-bar">
          <div class="env-bar-group">
            <el-button
              size="default"
              :icon="Download"
              @click="exportCurrentEnv('dotenv')"
            >
              Export .env
            </el-button>
            <el-button
              size="default"
              :icon="Download"
              @click="exportCurrentEnv('postman')"
            >
              Export Postman Env
            </el-button>
          </div>
          <el-button
            size="default"
            type="primary"
            :loading="savingVars"
            @click="saveEnvVars"
          >
            Save Variables
          </el-button>
        </div>
      </div>

      <div v-else class="env-card env-empty-card">
        <el-empty
          description="No environments in this workspace yet. Create one above or import a .env / Postman file."
          :image-size="64"
        />
      </div>
    </div>
  </InlinePageContainer>
</template>

<style scoped>
.env-page-root {
  height: 100%;
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
  container-type: inline-size;
}
.env-card {
  padding: 12px 14px;
  border-radius: 8px;
  border: 1px solid var(--ao-border);
  background: var(--ao-surface-2);
  min-width: 0;
}
.env-toolbar-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px;
  flex-shrink: 0;
}
.env-bar-group {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  min-width: 0;
}
.env-bar-group :deep(.el-button + .el-button) {
  margin-left: 0 !important;
}
.env-bar-group :deep(.el-select),
.env-bar-group :deep(.el-input) {
  max-width: 100%;
}
@container (max-width: 520px) {
  .env-toolbar-card {
    flex-direction: column;
    align-items: stretch;
  }
  .env-bar-group {
    width: 100%;
  }
}
.env-table-card {
  flex: 0 1 auto;
  max-height: calc(100% - 64px);
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 14px 16px;
}
.env-table-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
  flex-shrink: 0;
}
.env-section-title {
  font-size: 13.5px;
  font-weight: 700;
  color: var(--ao-text);
}
.env-table-wrap {
  flex: 0 1 auto;
  overflow: auto;
  border-radius: 6px;
}
.env-table-wrap :deep(.el-table td.el-table__cell) {
  padding: 6px 0;
}
.env-footer-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
  padding-top: 10px;
  border-top: 1px solid var(--ao-border);
  flex-shrink: 0;
}
.env-empty-card {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
}
</style>
