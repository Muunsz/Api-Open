<script setup lang="ts">
import InlinePageContainer from '../InlinePageContainer.vue';
import { computed, ref } from 'vue';
import { Download, FolderOpened, Refresh, Upload } from '@element-plus/icons-vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import { scanJsonPayloadForSecrets } from '../../utils/secretScanner';
import { exportPostmanCollection } from '../../utils/postmanConverter';
import type { CollectionExportFormat } from '../../services/exportService';
import { importFromGitRepo } from '../../services/proxyService';
import { useWorkspaceStore } from '../../stores/workspace';
import {
  readCollectionsFromFileList,
  readCollectionsFromLocalFolder,
  syncWorkspaceToLocalFolder,
} from '../../utils/gitSync';

defineProps<{
  visible: boolean;
}>();

const emit = defineEmits<{
  (e: 'update:visible', val: boolean): void;
}>();

const ws = useWorkspaceStore();
const activeTab = ref<'native' | 'git' | 'folder'>('native');

interface DesktopGitBridge {
  isDesktop?: boolean;
  selectFolder?: (opts?: { title?: string; defaultPath?: string }) => Promise<{
    canceled: boolean;
    path: string | null;
  }>;
  gitExec?: (payload: { cwd: string; args: string[] }) => Promise<{
    ok: boolean;
    code?: number;
    stdout: string;
    stderr: string;
  }>;
  gitSyncWrite?: (payload: {
    folderPath: string;
    files: Array<{ name: string; content: string }>;
  }) => Promise<{ ok: boolean; written?: number; error?: string }>;
  gitSyncRead?: (payload: { folderPath: string }) => Promise<{
    ok: boolean;
    files: Array<{ name: string; content: string }>;
    error?: string;
  }>;
}

const desktopBridge = (
  window as unknown as { apiOpenDesktop?: DesktopGitBridge }
).apiOpenDesktop;
const hasNativeGit = computed(() =>
  Boolean(desktopBridge?.isDesktop && desktopBridge?.gitExec),
);

const localRepoPath = ref(localStorage.getItem('api-open:native-git-path') || '');
const currentBranch = ref('');
const branches = ref<string[]>([]);
const gitStatusText = ref('');
const gitCommitMsg = ref('chore: sync Api-Open collections');
const gitSubfolder = ref('collections');
const syncNativeEnvs = ref(true);
const nativeMaskSecrets = ref(true);
const nativeBusy = ref(false);
const nativeLog = ref('');

async function refreshNativeGitStatus() {
  if (!hasNativeGit.value || !desktopBridge?.gitExec || !localRepoPath.value) {
    return;
  }
  nativeBusy.value = true;
  try {
    const branchRes = await desktopBridge.gitExec({
      cwd: localRepoPath.value,
      args: ['rev-parse', '--abbrev-ref', 'HEAD'],
    });
    currentBranch.value = branchRes.ok ? branchRes.stdout.trim() : '';

    const listRes = await desktopBridge.gitExec({
      cwd: localRepoPath.value,
      args: ['branch', '--format=%(refname:short)'],
    });
    branches.value = listRes.ok
      ? listRes.stdout
          .split(/\r?\n/)
          .map((s) => s.trim())
          .filter(Boolean)
      : [];

    const stRes = await desktopBridge.gitExec({
      cwd: localRepoPath.value,
      args: ['status', '--short'],
    });
    gitStatusText.value = stRes.ok
      ? stRes.stdout.trim() || 'Working tree clean'
      : stRes.stderr || 'Not a git repository';
  } finally {
    nativeBusy.value = false;
  }
}

async function selectNativeRepoFolder() {
  if (!desktopBridge?.selectFolder) return;
  const res = await desktopBridge.selectFolder({
    title: 'Select Local Git Repository Folder',
    defaultPath: localRepoPath.value || undefined,
  });
  if (res.canceled || !res.path) return;
  localRepoPath.value = res.path;
  localStorage.setItem('api-open:native-git-path', res.path);
  await refreshNativeGitStatus();
}

async function switchGitBranch(targetBranch: string) {
  if (!desktopBridge?.gitExec || !localRepoPath.value || !targetBranch) return;
  nativeBusy.value = true;
  try {
    const res = await desktopBridge.gitExec({
      cwd: localRepoPath.value,
      args: ['checkout', targetBranch],
    });
    nativeLog.value = (res.stdout + '\n' + res.stderr).trim();
    if (res.ok) {
      ElMessage.success(`Switched to branch ${targetBranch}`);
      await refreshNativeGitStatus();
    } else {
      ElMessage.error(res.stderr || 'Branch switch failed');
    }
  } finally {
    nativeBusy.value = false;
  }
}

async function syncCollectionsToRepo() {
  if (!desktopBridge?.gitSyncWrite || !localRepoPath.value) return;
  nativeBusy.value = true;
  try {
    const files = ws.collectionTree
      .filter((node) => Boolean(node.collection))
      .map((node) => {
        const col = node.collection!;
        const safeName =
          col.name.replace(/[^a-zA-Z0-9._-]+/g, '-').replace(/^-|-$/g, '') ||
          col.id;
        const content = exportPostmanCollection(node);
        return { name: `${safeName}.postman_collection.json`, content };
      });
    const sub = gitSubfolder.value.trim().replace(/^[/\\]+|[/\\]+$/g, '');
    const targetFolder = sub
      ? `${localRepoPath.value}/${sub}`
      : localRepoPath.value;
    const res = await desktopBridge.gitSyncWrite({
      folderPath: targetFolder,
      files,
    });

    let envsWritten = 0;
    if (res.ok && syncNativeEnvs.value && ws.environments.length) {
      const envFiles = ws.environments.map((env) => {
        const safeName =
          env.name.replace(/[^a-zA-Z0-9._-]+/g, '-').replace(/^-|-$/g, '') ||
          env.id;
        const values = (env.variables || []).map((v) => ({
          key: v.key,
          value:
            nativeMaskSecrets.value && v.isSecret ? '{{SECRET_MASKED}}' : v.value,
          enabled: v.enabled !== false,
          type: v.isSecret ? 'secret' : 'default',
        }));
        return {
          name: `${safeName}.postman_environment.json`,
          content: JSON.stringify(
            {
              id: env.id,
              name: env.name,
              values,
              _postman_variable_scope: 'environment',
            },
            null,
            2,
          ),
        };
      });
      const envRes = await desktopBridge.gitSyncWrite({
        folderPath: `${localRepoPath.value}/environments`,
        files: envFiles,
      });
      if (envRes.ok) envsWritten = envRes.written ?? envFiles.length;
    }

    if (res.ok) {
      const envSuffix = envsWritten ? ` & ${envsWritten} environment(s)` : '';
      ElMessage.success(
        `Synced ${res.written ?? files.length} collection(s)${envSuffix} to ${localRepoPath.value}`,
      );
      await refreshNativeGitStatus();
    } else {
      ElMessage.error(res.error || 'Sync failed');
    }
  } finally {
    nativeBusy.value = false;
  }
}

async function importCollectionsFromRepo() {
  if (!desktopBridge?.gitSyncRead || !localRepoPath.value) return;
  nativeBusy.value = true;
  try {
    const sub = gitSubfolder.value.trim().replace(/^[/\\]+|[/\\]+$/g, '');
    const targetFolder = sub
      ? `${localRepoPath.value}/${sub}`
      : localRepoPath.value;
    const res = await desktopBridge.gitSyncRead({ folderPath: targetFolder });
    if (!res.ok) {
      ElMessage.error(res.error || 'Failed to read repo folder');
      return;
    }
    let imported = 0;
    for (const f of res.files) {
      try {
        await ws.importUniversalCollection(f.content, f.name);
        imported += 1;
      } catch {
        // skip non-collection JSON files
      }
    }

    let importedEnvs = 0;
    if (syncNativeEnvs.value) {
      const envRes = await desktopBridge.gitSyncRead({
        folderPath: `${localRepoPath.value}/environments`,
      });
      if (envRes.ok) {
        for (const f of envRes.files) {
          try {
            const parsed = JSON.parse(f.content) as {
              name?: string;
              values?: Array<{
                key?: string;
                value?: string;
                enabled?: boolean;
                type?: string;
              }>;
            };
            if (!parsed?.name || !Array.isArray(parsed.values)) continue;
            const vars = parsed.values
              .filter((v) => v?.key)
              .map((v, idx) => ({
                id: `${Date.now()}-${idx}`,
                key: String(v.key),
                value: String(v.value ?? ''),
                enabled: v.enabled !== false,
                isSecret: v.type === 'secret',
              }));
            await ws.createEnvironment(parsed.name, vars);
            importedEnvs += 1;
          } catch {
            // skip invalid environment JSON
          }
        }
      }
    }

    const envMsg = importedEnvs ? ` & ${importedEnvs} environment(s)` : '';
    ElMessage.success(`Imported ${imported} collection(s)${envMsg} from repo`);
  } finally {
    nativeBusy.value = false;
  }
}

async function runNativeGitCommitAndPush() {
  if (!desktopBridge?.gitExec || !localRepoPath.value) return;
  const msg = gitCommitMsg.value.trim() || 'chore: sync Api-Open collections';
  nativeBusy.value = true;
  try {
    const addRes = await desktopBridge.gitExec({
      cwd: localRepoPath.value,
      args: ['add', '.'],
    });
    if (!addRes.ok) {
      nativeLog.value = addRes.stderr;
      ElMessage.error(addRes.stderr || 'git add failed');
      return;
    }
    const commitRes = await desktopBridge.gitExec({
      cwd: localRepoPath.value,
      args: ['commit', '-m', msg],
    });
    const pushRes = await desktopBridge.gitExec({
      cwd: localRepoPath.value,
      args: ['push'],
    });
    nativeLog.value = [
      commitRes.stdout,
      commitRes.stderr,
      pushRes.stdout,
      pushRes.stderr,
    ]
      .filter(Boolean)
      .join('\n')
      .trim();
    if (pushRes.ok) {
      ElMessage.success('Committed & pushed to remote');
    } else {
      ElMessage.warning(pushRes.stderr || 'Push finished with warnings');
    }
    await refreshNativeGitStatus();
  } finally {
    nativeBusy.value = false;
  }
}

async function runNativeGitPull() {
  if (!desktopBridge?.gitExec || !localRepoPath.value) return;
  nativeBusy.value = true;
  try {
    const res = await desktopBridge.gitExec({
      cwd: localRepoPath.value,
      args: ['pull'],
    });
    nativeLog.value = (res.stdout + '\n' + res.stderr).trim();
    if (res.ok) {
      ElMessage.success('Pulled latest changes');
      await refreshNativeGitStatus();
    } else {
      ElMessage.error(res.stderr || 'git pull failed');
    }
  } finally {
    nativeBusy.value = false;
  }
}

async function runNativeGitDiff() {
  if (!desktopBridge?.gitExec || !localRepoPath.value) return;
  nativeBusy.value = true;
  try {
    const res = await desktopBridge.gitExec({
      cwd: localRepoPath.value,
      args: ['diff', '--stat'],
    });
    nativeLog.value =
      (res.stdout + '\n' + res.stderr).trim() || 'No unstaged changes';
  } finally {
    nativeBusy.value = false;
  }
}

// Git Repo Import
const repoUrl = ref('');
const branch = ref('');
const subPath = ref('');
const fetchingGit = ref(false);
const gitFiles = ref<Array<{ path: string; name: string; content: string }>>([]);

// Local Folder Sync
const exportFormat = ref<CollectionExportFormat | 'bru-tree'>('postman');
const maskSecrets = ref(true);
const dirInputRef = ref<HTMLInputElement | null>(null);
const importingFolder = ref(false);

async function fetchGitFiles() {
  if (!repoUrl.value.trim()) {
    ElMessage.warning('Enter a GitHub repository URL or raw file URL');
    return;
  }
  fetchingGit.value = true;
  try {
    gitFiles.value = await importFromGitRepo(
      repoUrl.value,
      branch.value || undefined,
      subPath.value || undefined,
    );
    if (!gitFiles.value.length) {
      ElMessage.warning('No collection/OpenAPI files found in repository');
    } else {
      ElMessage.success(`Found ${gitFiles.value.length} file(s)`);
    }
  } catch (err) {
    ElMessage.error(err instanceof Error ? err.message : 'Git fetch failed');
  } finally {
    fetchingGit.value = false;
  }
}

async function importSelectedGitFiles() {
  if (!gitFiles.value.length) return;
  fetchingGit.value = true;
  let imported = 0;
  try {
    for (const f of gitFiles.value) {
      try {
        await ws.importUniversalCollection(f.content, f.name);
        imported++;
      } catch {
        // skip non-collection JSON/YAML files
      }
    }
    ElMessage.success(`Imported ${imported} collection(s) from Git`);
    if (imported > 0) emit('update:visible', false);
  } finally {
    fetchingGit.value = false;
  }
}

async function exportToLocalFolder() {
  try {
    if (!maskSecrets.value) {
      const findings = scanJsonPayloadForSecrets(
        JSON.stringify(ws.collectionTree),
        'Collections',
      );
      if (findings.length) {
        try {
          await ElMessageBox.confirm(
            `Detected ${findings.length} potential secret(s) (e.g. ${findings[0].pattern}: ${findings[0].preview}). Export anyway without masking?`,
            'Secret Scanner Warning',
            {
              confirmButtonText: 'Export Anyway',
              cancelButtonText: 'Cancel',
              type: 'warning',
            },
          );
        } catch {
          return;
        }
      }
    }
    const res = await syncWorkspaceToLocalFolder(
      ws.collectionTree,
      ws.environments,
      exportFormat.value,
      maskSecrets.value,
    );
    ElMessage.success(
      `Exported ${res.filesWritten} file(s) to folder "${res.folderName}"`,
    );
  } catch (err) {
    ElMessage.error(err instanceof Error ? err.message : 'Folder export failed');
  }
}

async function importFilesArray(
  files: Array<{ path: string; name: string; content: string }>,
) {
  importingFolder.value = true;
  let imported = 0;
  try {
    for (const f of files) {
      try {
        await ws.importUniversalCollection(f.content, f.name);
        imported++;
      } catch {
        // skip unrelated files
      }
    }
    ElMessage.success(`Imported ${imported} collection(s) from folder`);
    if (imported > 0) emit('update:visible', false);
  } finally {
    importingFolder.value = false;
  }
}

async function importFromLocalFolderPicker() {
  try {
    const files = await readCollectionsFromLocalFolder();
    await importFilesArray(files);
  } catch (err) {
    if (err instanceof Error && err.message.includes('File System Access')) {
      dirInputRef.value?.click();
    } else {
      ElMessage.error(err instanceof Error ? err.message : 'Folder import failed');
    }
  }
}

async function handleDirectoryFallbackChange(e: Event) {
  const input = e.target as HTMLInputElement;
  if (!input.files?.length) return;
  const files = await readCollectionsFromFileList(input.files);
  await importFilesArray(files);
  input.value = '';
}
</script>

<template>
  <InlinePageContainer
    :visible="visible"
    title="Git Repository & Local Folder Sync"
    subtitle="Sync collections and environments with Git or local folders"
    @update:visible="emit('update:visible', $event)"
  >
    <el-tabs v-model="activeTab">
      <el-tab-pane label="Native Git (Local Repo)" name="native">
        <div v-if="!hasNativeGit" style="padding: 12px; border-radius: 8px; border: 1px solid var(--ao-border); background: var(--ao-surface-2); font-size: 12.5px">
          Native Git commands (<code>git status</code>, branch switch, commit, pull, push) run directly against your local repository in <strong>Api-Open Desktop (Electron)</strong>. Use <strong>Import from Git Repo</strong> or <strong>Local Folder Sync</strong> in the browser.
        </div>
        <div v-else style="display: flex; flex-direction: column; gap: 12px">
          <div style="display: flex; gap: 8px; align-items: center">
            <el-input
              v-model="localRepoPath"
              size="small"
              readonly
              placeholder="Select a local Git repository folder..."
            />
            <el-button size="small" type="primary" :icon="FolderOpened" @click="selectNativeRepoFolder">
              Select Repo
            </el-button>
            <el-button
              size="small"
              :icon="Refresh"
              :loading="nativeBusy"
              :disabled="!localRepoPath"
              @click="refreshNativeGitStatus"
            />
          </div>

          <div v-if="localRepoPath" style="display: grid; grid-template-columns: 1fr 1fr; gap: 10px">
            <div>
              <div style="font-size: 11.5px; color: var(--ao-text-muted); margin-bottom: 4px">
                Active Branch
              </div>
              <el-select
                :model-value="currentBranch"
                size="small"
                style="width: 100%"
                :disabled="!branches.length || nativeBusy"
                @change="switchGitBranch"
              >
                <el-option v-for="b in branches" :key="b" :label="b" :value="b" />
              </el-select>
            </div>
            <div>
              <div style="font-size: 11.5px; color: var(--ao-text-muted); margin-bottom: 4px">
                Collections Subfolder
              </div>
              <el-input v-model="gitSubfolder" size="small" placeholder="collections" />
            </div>
          </div>

          <div v-if="localRepoPath" style="display: flex; gap: 12px; flex-wrap: wrap; align-items: center">
            <el-checkbox v-model="syncNativeEnvs" size="small">
              Sync Environments (<code>environments/</code>)
            </el-checkbox>
            <el-checkbox v-if="syncNativeEnvs" v-model="nativeMaskSecrets" size="small">
              Mask Secrets (<code>{{ '{' }}{SECRET_MASKED}}</code>)
            </el-checkbox>
          </div>

          <div v-if="localRepoPath" style="display: flex; gap: 8px; flex-wrap: wrap">
            <el-button size="small" type="primary" :loading="nativeBusy" :icon="Upload" @click="syncCollectionsToRepo">
              Sync Workspace → Repo
            </el-button>
            <el-button size="small" plain :loading="nativeBusy" :icon="Download" @click="importCollectionsFromRepo">
              Load Repo → Workspace
            </el-button>
            <el-button size="small" plain :loading="nativeBusy" @click="runNativeGitPull">
              Git Pull
            </el-button>
            <el-button size="small" plain :loading="nativeBusy" @click="runNativeGitDiff">
              Git Diff
            </el-button>
          </div>

          <div v-if="localRepoPath" style="display: flex; gap: 8px">
            <el-input v-model="gitCommitMsg" size="small" placeholder="Commit message..." />
            <el-button size="small" type="success" :loading="nativeBusy" @click="runNativeGitCommitAndPush">
              Commit &amp; Push
            </el-button>
          </div>

          <pre
            v-if="gitStatusText || nativeLog"
            style="margin: 0; padding: 8px 10px; max-height: 140px; overflow-y: auto; border-radius: 6px; border: 1px solid var(--ao-border); background: var(--ao-surface-2); font-size: 11.5px; white-space: pre-wrap"
          >{{ [gitStatusText, nativeLog].filter(Boolean).join('\n\n') }}</pre>
        </div>
      </el-tab-pane>

      <el-tab-pane label="Import from Git Repo" name="git">
        <el-form label-position="top" size="small">
          <el-form-item label="GitHub Repository URL or Raw File URL">
            <el-input
              v-model="repoUrl"
              placeholder="https://github.com/owner/repo or https://github.com/owner/repo/tree/main/collections"
            />
          </el-form-item>
          <div style="display: grid; grid-template-columns: 1fr 1fr; gap: 10px">
            <el-form-item label="Branch (Optional)">
              <el-input v-model="branch" placeholder="main (auto-detected)" />
            </el-form-item>
            <el-form-item label="Subfolder Path (Optional)">
              <el-input v-model="subPath" placeholder="e.g. docs/api or collections" />
            </el-form-item>
          </div>
          <div style="display: flex; gap: 8px">
            <el-button
              type="primary"
              :loading="fetchingGit"
              :icon="Download"
              @click="fetchGitFiles"
            >
              Scan Repository
            </el-button>
            <el-button
              v-if="gitFiles.length"
              type="success"
              :loading="fetchingGit"
              :icon="Upload"
              @click="importSelectedGitFiles"
            >
              Import {{ gitFiles.length }} File(s)
            </el-button>
          </div>
        </el-form>

        <div
          v-if="gitFiles.length"
          style="
            margin-top: 12px;
            max-height: 220px;
            overflow-y: auto;
            border: 1px solid var(--ao-border);
            border-radius: 6px;
            padding: 8px;
          "
        >
          <div
            v-for="f in gitFiles"
            :key="f.path"
            style="font-size: 12px; padding: 4px 6px; border-bottom: 1px solid var(--ao-border)"
          >
            <code>{{ f.path }}</code>
          </div>
        </div>
      </el-tab-pane>

      <el-tab-pane label="Local Folder Sync (Git-Ready)" name="folder">
        <div style="display: flex; flex-direction: column; gap: 14px">
          <div
            style="
              padding: 12px;
              border-radius: 8px;
              border: 1px solid var(--ao-border);
              background: var(--ao-surface-2);
            "
          >
            <div style="font-weight: 600; margin-bottom: 6px">
              Export / Sync Workspace to Local Folder
            </div>
            <div style="display: flex; gap: 10px; flex-wrap: wrap; align-items: center; margin-bottom: 10px">
              <el-select v-model="exportFormat" size="small" style="width: 240px">
                <el-option label="Postman v2.1 (.json)" value="postman" />
                <el-option label="Hoppscotch (.json)" value="hoppscotch" />
                <el-option label="OpenAPI 3.0 (.yaml)" value="openapi-yaml" />
                <el-option label="OpenAPI 3.0 (.json)" value="openapi-json" />
                <el-option label="Insomnia v4 (.json)" value="insomnia" />
                <el-option label="Bruno Nested Folders (.bru)" value="bru-tree" />
                <el-option label="Bruno Bundle (.json)" value="bruno" />
              </el-select>
              <el-checkbox v-model="maskSecrets" size="small">
                Mask Secrets ({{ '{' }}{SECRET_MASKED}}{{ '}' }})
              </el-checkbox>
            </div>
            <el-button
              type="primary"
              size="small"
              :icon="FolderOpened"
              @click="exportToLocalFolder"
            >
              Choose Folder &amp; Export
            </el-button>
          </div>

          <div
            style="
              padding: 12px;
              border-radius: 8px;
              border: 1px solid var(--ao-border);
              background: var(--ao-surface-2);
            "
          >
            <div style="font-weight: 600; margin-bottom: 6px">
              Import Collections from Local Folder
            </div>
            <div style="font-size: 12px; color: var(--ao-text-muted); margin-bottom: 10px">
              Recursively scans a local folder for Postman, Hoppscotch, OpenAPI (JSON/YAML), Insomnia, Thunder Client, Bruno (.bru/.json), and HAR files.
            </div>
            <div style="display: flex; gap: 8px; flex-wrap: wrap">
              <el-button
                size="small"
                type="primary"
                plain
                :loading="importingFolder"
                :icon="Upload"
                @click="importFromLocalFolderPicker"
              >
                Select Folder &amp; Import
              </el-button>
              <el-button
                size="small"
                :loading="importingFolder"
                @click="dirInputRef?.click()"
              >
                Browse Directory (Fallback)
              </el-button>
            </div>
            <input
              ref="dirInputRef"
              type="file"
              webkitdirectory
              multiple
              style="display: none"
              @change="handleDirectoryFallbackChange"
            />
          </div>
        </div>
      </el-tab-pane>
    </el-tabs>
  </InlinePageContainer>
</template>
