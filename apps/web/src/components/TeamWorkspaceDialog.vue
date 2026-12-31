<script setup lang="ts">
import InlinePageContainer from './InlinePageContainer.vue';
import { ref, watch } from 'vue';
import { CopyDocument, Delete } from '@element-plus/icons-vue';
import { ElMessage } from 'element-plus';
import {
  v2WorkspaceApi,
  type PullRequestDto,
  type WorkspaceApiKeyDto,
} from '../api/v2Features';
import { useConsoleStore } from '../stores/console';
import { useWorkspaceStore } from '../stores/workspace';
import type { WorkspaceRole } from '../types/workspace';

const props = defineProps<{
  visible: boolean;
}>();

const emit = defineEmits<{
  (e: 'update:visible', val: boolean): void;
}>();

const ws = useWorkspaceStore();
const consoleStore = useConsoleStore();
const activeTab = ref<'members' | 'apikeys' | 'prs' | 'audit'>('members');

const apiKeys = ref<WorkspaceApiKeyDto[]>([]);
const newKeyName = ref('');
const newKeyRole = ref('EDITOR');
const createdPlainKey = ref('');
const creatingKey = ref(false);

const pullRequests = ref<PullRequestDto[]>([]);
const forkSourceId = ref('');
const prSourceId = ref('');
const prTargetId = ref('');
const prTitle = ref('');
const prBusy = ref(false);

async function loadV2TeamData() {
  if (!ws.accessToken || !ws.activeWorkspaceId) return;
  try {
    const [keys, prs] = await Promise.all([
      v2WorkspaceApi.listApiKeys(ws.accessToken, ws.activeWorkspaceId),
      v2WorkspaceApi.listPullRequests(ws.accessToken, ws.activeWorkspaceId),
    ]);
    apiKeys.value = keys;
    pullRequests.value = prs;
  } catch {
    // ignore if offline or V1 backend
  }
}

async function handleCreateApiKey() {
  if (!ws.accessToken || !ws.activeWorkspaceId || !newKeyName.value.trim()) return;
  creatingKey.value = true;
  try {
    const res = await v2WorkspaceApi.createApiKey(ws.accessToken, ws.activeWorkspaceId, {
      name: newKeyName.value.trim(),
      role: newKeyRole.value,
    });
    createdPlainKey.value = res.token;
    newKeyName.value = '';
    apiKeys.value.unshift(res.apiKey);
    ElMessage.success('API Key created — copy it now, it will not be shown again');
  } catch (err) {
    ElMessage.error(err instanceof Error ? err.message : 'Failed to create API key');
  } finally {
    creatingKey.value = false;
  }
}

async function handleDeleteApiKey(id: string) {
  if (!ws.accessToken) return;
  await v2WorkspaceApi.deleteApiKey(ws.accessToken, id);
  apiKeys.value = apiKeys.value.filter((k) => k.id !== id);
  ElMessage.success('API Key revoked');
}

async function handleForkCollection() {
  if (!ws.accessToken || !forkSourceId.value) return;
  prBusy.value = true;
  try {
    const forked = await v2WorkspaceApi.forkCollection(ws.accessToken, forkSourceId.value);
    if (ws.activeWorkspaceId) await ws.loadWorkspaceData(ws.activeWorkspaceId);
    prSourceId.value = forked.id;
    ElMessage.success(`Forked collection: ${forked.name}`);
  } catch (err) {
    ElMessage.error(err instanceof Error ? err.message : 'Fork failed');
  } finally {
    prBusy.value = false;
  }
}

async function handleCreatePullRequest() {
  if (!ws.accessToken || !ws.activeWorkspaceId || !prSourceId.value || !prTargetId.value || !prTitle.value.trim()) {
    return;
  }
  prBusy.value = true;
  try {
    const pr = await v2WorkspaceApi.createPullRequest(ws.accessToken, ws.activeWorkspaceId, {
      sourceCollectionId: prSourceId.value,
      targetCollectionId: prTargetId.value,
      title: prTitle.value.trim(),
    });
    pullRequests.value.unshift(pr);
    prTitle.value = '';
    ElMessage.success('Pull Request opened');
  } catch (err) {
    ElMessage.error(err instanceof Error ? err.message : 'Failed to open PR');
  } finally {
    prBusy.value = false;
  }
}

async function handleMergePullRequest(id: string) {
  if (!ws.accessToken) return;
  prBusy.value = true;
  try {
    const res = await v2WorkspaceApi.mergePullRequest(ws.accessToken, id);
    pullRequests.value = pullRequests.value.map((p) => (p.id === id ? res.pullRequest : p));
    if (ws.activeWorkspaceId) await ws.loadWorkspaceData(ws.activeWorkspaceId);
    ElMessage.success(`Merged ${res.mergedRequests} request(s) into target collection`);
  } catch (err) {
    ElMessage.error(err instanceof Error ? err.message : 'Merge failed');
  } finally {
    prBusy.value = false;
  }
}

async function handleClosePullRequest(id: string) {
  if (!ws.accessToken) return;
  await v2WorkspaceApi.closePullRequest(ws.accessToken, id);
  pullRequests.value = pullRequests.value.map((p) =>
    p.id === id ? { ...p, status: 'CLOSED' } : p,
  );
  ElMessage.info('Pull Request closed');
}

async function copySecretKey(val: string) {
  await navigator.clipboard.writeText(val);
  ElMessage.success('Copied to clipboard');
}

watch(
  () => props.visible,
  (vis) => {
    if (vis) {
      ws.ensureMembersLoaded();
      consoleStore.syncFromDb();
      createdPlainKey.value = '';
      void loadV2TeamData();
    }
  },
);
const newTeamName = ref('');
const inviteEmail = ref('');
const inviteRole = ref<WorkspaceRole>('EDITOR');
const inviting = ref(false);

async function handleCreateTeam() {
  if (!newTeamName.value.trim()) return;
  await ws.createTeamWorkspace(newTeamName.value);
  newTeamName.value = '';
  ElMessage.success('Team workspace created');
}

async function handleInviteMember() {
  if (!inviteEmail.value.trim()) return;
  inviting.value = true;
  try {
    const res = await ws.inviteMember(inviteEmail.value, inviteRole.value);
    inviteEmail.value = '';
    if (res.addedImmediately) {
      ElMessage.success('Member role updated in workspace');
    } else if (res.pendingAcceptance) {
      ElMessage.success(
        res.notified
          ? 'Invitation sent! Waiting for them to accept in the app.'
          : 'Invitation created! They will see it to accept once they sign in.',
      );
    } else {
      ElMessage.warning(
        'Account with this email is not registered yet. Ask them to sign up first.',
      );
    }
  } catch (err) {
    ElMessage.error(err instanceof Error ? err.message : 'Invite failed');
  } finally {
    inviting.value = false;
  }
}
</script>

<template>
  <InlinePageContainer
    :visible="visible"
    title="Team Workspaces, Roles & Audit Trail"
    subtitle="Manage workspace members, roles, invitations, and activity logs"
    @update:visible="emit('update:visible', $event)"
  >
    <el-tabs v-model="activeTab">
      <el-tab-pane label="Members & Roles" name="members">
        <div class="team-card">
          <div class="env-create-row">
            <el-input
              v-model="newTeamName"
              size="default"
              placeholder="New team workspace name"
              class="team-flex-input"
            />
            <el-button size="default" type="primary" @click="handleCreateTeam">
              Create Team Workspace
            </el-button>
          </div>

          <div class="team-section-divider">
            <span>Invite Member to Current Workspace</span>
          </div>
          <div class="env-create-row" style="margin-bottom: 0">
            <el-input
              v-model="inviteEmail"
              size="default"
              placeholder="teammate@example.com"
              class="team-flex-input"
            />
            <el-select v-model="inviteRole" size="default" style="width: 115px">
              <el-option label="Editor" value="EDITOR" />
              <el-option label="Viewer" value="VIEWER" />
              <el-option label="Owner" value="OWNER" />
            </el-select>
            <el-button
              size="default"
              type="primary"
              :loading="inviting"
              @click="handleInviteMember"
            >
              Send Invite
            </el-button>
          </div>
        </div>

        <div class="team-table-scroll">
          <el-table :data="ws.members" size="default" border style="width: 100%">
          <el-table-column label="Email" prop="user.email" />
          <el-table-column label="Role" width="130">
            <template #default="{ row }">
              <el-select
                v-if="ws.currentUserRole === 'OWNER' && row.userId !== ws.user?.id"
                :model-value="row.role"
                size="small"
                @change="(val: WorkspaceRole) => ws.updateMemberRole(row.id, val)"
              >
                <el-option label="Owner" value="OWNER" />
                <el-option label="Editor" value="EDITOR" />
                <el-option label="Viewer" value="VIEWER" />
              </el-select>
              <span v-else>{{ row.role }}</span>
            </template>
          </el-table-column>
          <el-table-column width="70" align="center">
            <template #default="{ row }">
              <el-button
                v-if="ws.currentUserRole === 'OWNER' && row.userId !== ws.user?.id"
                :icon="Delete"
                link
                type="danger"
                size="small"
                @click="ws.removeMember(row.id)"
              />
            </template>
          </el-table-column>
        </el-table>
        </div>
      </el-tab-pane>

      <el-tab-pane :label="`API Keys (${apiKeys.length})`" name="apikeys">
        <div class="env-create-row">
          <el-input
            v-model="newKeyName"
            size="small"
            placeholder="Service account / CI key name (e.g. GitHub Actions)"
            style="width: 260px"
          />
          <el-select v-model="newKeyRole" size="small" style="width: 110px">
            <el-option label="Editor" value="EDITOR" />
            <el-option label="Viewer" value="VIEWER" />
            <el-option label="Admin" value="ADMIN" />
          </el-select>
          <el-button size="small" type="primary" :loading="creatingKey" @click="handleCreateApiKey">
            Create API Key
          </el-button>
        </div>

        <el-alert
          v-if="createdPlainKey"
          type="success"
          show-icon
          style="margin-bottom: 10px"
          :title="`New API Key: ${createdPlainKey}`"
          @close="createdPlainKey = ''"
        >
          <template #default>
            <div style="display: flex; align-items: center; gap: 8px; margin-top: 4px">
              <span style="font-size: 12px">Use header <code>X-API-Key</code> or <code>Authorization: Bearer</code>.</span>
              <el-button size="small" :icon="CopyDocument" @click="copySecretKey(createdPlainKey)">
                Copy Key
              </el-button>
            </div>
          </template>
        </el-alert>

        <el-table :data="apiKeys" size="small" border>
          <el-table-column prop="name" label="Name" />
          <el-table-column prop="keyPrefix" label="Key Prefix" width="160" />
          <el-table-column prop="role" label="Role" width="90" />
          <el-table-column width="60" align="center">
            <template #default="{ row }">
              <el-button :icon="Delete" link type="danger" size="small" @click="handleDeleteApiKey(row.id)" />
            </template>
          </el-table-column>
        </el-table>
      </el-tab-pane>

      <el-tab-pane :label="`Pull Requests (${pullRequests.length})`" name="prs">
        <div class="env-create-row">
          <el-select v-model="forkSourceId" size="small" placeholder="Collection to Fork" style="width: 190px">
            <el-option v-for="c in ws.collectionTree" :key="c.id" :label="c.label" :value="c.id" />
          </el-select>
          <el-button size="small" plain :loading="prBusy" @click="handleForkCollection">
            Fork Collection
          </el-button>
        </div>

        <div class="env-create-row">
          <el-select v-model="prSourceId" size="small" placeholder="Source (Fork)" style="width: 160px">
            <el-option v-for="c in ws.collectionTree" :key="c.id" :label="c.label" :value="c.id" />
          </el-select>
          <el-select v-model="prTargetId" size="small" placeholder="Target Collection" style="width: 160px">
            <el-option v-for="c in ws.collectionTree" :key="c.id" :label="c.label" :value="c.id" />
          </el-select>
          <el-input v-model="prTitle" size="small" placeholder="PR title..." style="width: 170px" />
          <el-button size="small" type="primary" :loading="prBusy" @click="handleCreatePullRequest">
            Open PR
          </el-button>
        </div>

        <el-table :data="pullRequests" size="small" border max-height="260">
          <el-table-column prop="title" label="Title" />
          <el-table-column prop="authorEmail" label="Author" width="160" />
          <el-table-column label="Status" width="95">
            <template #default="{ row }">
              <el-tag size="small" :type="row.status === 'OPEN' ? 'primary' : row.status === 'MERGED' ? 'success' : 'info'">
                {{ row.status }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="Actions" width="145" align="center">
            <template #default="{ row }">
              <template v-if="row.status === 'OPEN'">
                <el-button size="small" type="success" link @click="handleMergePullRequest(row.id)">
                  Merge
                </el-button>
                <el-button size="small" type="danger" link @click="handleClosePullRequest(row.id)">
                  Close
                </el-button>
              </template>
            </template>
          </el-table-column>
        </el-table>
      </el-tab-pane>

      <el-tab-pane :label="`Audit Trail (${ws.auditLogs.length + consoleStore.logs.length})`" name="audit">
        <el-table :data="[...ws.auditLogs.map((a) => ({ id: a.id, type: 'AUDIT', message: `${a.actor}: ${a.action} (${a.target})`, timestamp: a.timestamp })), ...consoleStore.logs.slice(0, 50)]" size="small" border max-height="320">
          <el-table-column prop="type" label="Type" width="85" />
          <el-table-column prop="message" label="Activity" />
          <el-table-column label="Time" width="140">
            <template #default="{ row }">{{ row.timestamp.slice(11, 19) }}</template>
          </el-table-column>
        </el-table>
      </el-tab-pane>
    </el-tabs>
  </InlinePageContainer>
</template>

<style scoped>
.team-card {
  padding: 14px 16px;
  border-radius: 10px;
  border: 1px solid var(--ao-border);
  background: var(--ao-surface-2);
  margin-bottom: 12px;
  container-type: inline-size;
}
.team-section-divider {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 14px 0 12px;
  padding-top: 12px;
  border-top: 1px solid var(--ao-border);
  font-size: 12px;
  font-weight: 600;
  color: var(--ao-text-muted);
}
.env-create-row {
  display: flex;
  gap: 8px;
  align-items: center;
  margin-bottom: 10px;
  flex-wrap: wrap;
}
.env-create-row :deep(.el-button + .el-button) {
  margin-left: 0;
}
.team-flex-input {
  flex: 1 1 180px;
  min-width: 0;
  max-width: 280px;
}
.team-table-scroll {
  width: 100%;
  overflow-x: auto;
}
@container (max-width: 440px) {
  .team-flex-input {
    max-width: 100%;
    flex-basis: 100%;
  }
}
</style>
