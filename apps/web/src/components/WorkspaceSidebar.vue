<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, ref, watch } from "vue";
import {
  ArrowDown,
  ArrowRight,
  Check,
  Clock,
  Collection,
  Connection,
  CopyDocument,
  Delete,
  Document,
  Download,
  Edit,
  Folder,
  FolderAdd,
  Grid,
  Key,
  Loading,
  Monitor,
  MoreFilled,
  Plus,
  Refresh,
  Search,
  Share,
  Upload,
  VideoPlay,
  View,
} from "@element-plus/icons-vue";
import { ElMessage, ElMessageBox, type ElTree } from "element-plus";
import type { CollectionExportFormat } from "../services/exportService";
import { API_BASE } from "../services/httpClient";
import {
  readCollectionsFromLocalFolder,
  syncWorkspaceToLocalFolder,
} from "../utils/gitSync";
import { useConsoleStore } from "../stores/console";
import { useSettingsStore } from "../stores/settings";
import { useTabsStore } from "../stores/tabs";
import {
  type CollectionDto,
  type CollectionTreeNode,
  useWorkspaceStore,
} from "../stores/workspace";

defineProps<{
  workspaceSummary: string;
  addingCollectionId?: string | null;
  activeRightTool?: string | null;
}>();

const emit = defineEmits<{
  (e: "open-curl"): void;
  (e: "share-request"): void;
  (e: "open-snippet"): void;
  (e: "export-all"): void;
  (e: "export-all-format", format: CollectionExportFormat): void;
  (e: "open-new-collection"): void;
  (e: "open-runner", node: CollectionTreeNode): void;
  (e: "open-docs", node: CollectionTreeNode): void;
  (e: "export-collection", node: CollectionTreeNode): void;
  (
    e: "export-openapi",
    node: CollectionTreeNode,
    format: "json" | "yaml",
  ): void;
  (
    e: "export-format",
    node: CollectionTreeNode,
    format: CollectionExportFormat,
  ): void;
  (e: "open-collection-settings", col: CollectionDto): void;
  (e: "open-snapshots", col: CollectionDto): void;
  (e: "open-spec-viewer"): void;
  (e: "open-monitors"): void;
  (e: "open-flows"): void;
  (e: "open-db-client"): void;
  (e: "open-schemas"): void;
  (e: "open-proxy-recorder"): void;
  (e: "open-git-sync"): void;
  (e: "open-env-dialog", envId?: string): void;
  (e: "open-toolbox"): void;
  (e: "open-webhook-bin"): void;
  (e: "open-trash"): void;
  (e: "open-marketplace"): void;
  (e: "open-overview"): void;
  (e: "open-variables"): void;
  (e: "open-auth"): void;
  (
    e: "add-request",
    col: CollectionDto,
    kind: "http" | "graphql" | "grpc" | "ws" | "socketio" | "mqtt" | "sse",
  ): void;
}>();

const ws = useWorkspaceStore();
const store = useTabsStore();
const settings = useSettingsStore();
const consoleStore = useConsoleStore();

const sidebarTab = ref<"collections" | "history">("collections");
const envPopoverOpen = ref(false);
const envFilter = ref("");
const quickNewEnvName = ref("");

const activeEnvName = computed(
  () => ws.environments.find((e) => e.id === ws.activeEnvId)?.name ?? "No Env",
);

const filteredEnvironments = computed(() => {
  const q = envFilter.value.trim().toLowerCase();
  if (!q) return ws.environments;
  return ws.environments.filter((e) => e.name.toLowerCase().includes(q));
});

function selectEnvironment(id: string | null) {
  ws.activeEnvId = id ?? "";
  envPopoverOpen.value = false;
}

async function handleQuickCreateEnv() {
  if (!quickNewEnvName.value.trim()) return;
  try {
    await ws.createEnvironment(quickNewEnvName.value.trim(), []);
    quickNewEnvName.value = "";
    ElMessage.success("Environment created");
  } catch (err) {
    ElMessage.error(
      err instanceof Error ? err.message : "Failed to create environment",
    );
  }
}
const lastHistoryWsId = ref("");
const collectionTreeRef = ref<InstanceType<typeof ElTree> | null>(null);
const expandedTreeKeys = ref<string[]>([]);
const treeSearchQuery = ref("");

function filterTreeNode(value: string, data: CollectionTreeNode): boolean {
  const q = (value || "").trim().toLowerCase();
  if (!q) return true;
  if (data.label.toLowerCase().includes(q)) return true;
  if (data.request?.url && data.request.url.toLowerCase().includes(q))
    return true;
  if (data.request?.method && data.request.method.toLowerCase().includes(q))
    return true;
  return false;
}

watch(treeSearchQuery, (val) => {
  collectionTreeRef.value?.filter(val);
});

const activeTreeNodeKey = computed<string | null>(() => {
  const reqId = store.activeTab?.savedRequestId;
  return reqId ? `req-${reqId}` : null;
});

function findAncestorCollectionIds(
  nodes: CollectionTreeNode[],
  targetId: string,
  trail: string[] = [],
): string[] | null {
  for (const node of nodes) {
    if (node.id === targetId) return trail;
    if (node.children?.length) {
      const nextTrail =
        node.kind === "collection" ? [...trail, node.id] : trail;
      const found = findAncestorCollectionIds(
        node.children,
        targetId,
        nextTrail,
      );
      if (found) return found;
    }
  }
  return null;
}

function handleNodeExpand(data: CollectionTreeNode) {
  if (data.kind === "collection" && !expandedTreeKeys.value.includes(data.id)) {
    expandedTreeKeys.value = [...expandedTreeKeys.value, data.id];
  }
}

function handleNodeCollapse(data: CollectionTreeNode) {
  if (data.kind === "collection") {
    expandedTreeKeys.value = expandedTreeKeys.value.filter(
      (k) => k !== data.id,
    );
  }
}

let lastAutoExpandedKey: string | null = null;

async function syncSidebarToActiveTab() {
  await nextTick();
  const tree = collectionTreeRef.value as unknown as {
    setCurrentKey?: (key?: string | number) => void;
    store?: {
      nodesMap?: Record<
        string,
        { expand?: (cb?: unknown, expandParent?: boolean) => void }
      >;
    };
  } | null;
  if (!tree) return;

  const key = activeTreeNodeKey.value;
  tree.setCurrentKey?.(key ?? undefined);

  if (key && key !== lastAutoExpandedKey) {
    const ancestors = findAncestorCollectionIds(ws.collectionTree, key) ?? [];
    if (ancestors.length) {
      lastAutoExpandedKey = key;
      const merged = new Set(expandedTreeKeys.value);
      for (const id of ancestors) {
        merged.add(id);
        tree.store?.nodesMap?.[id]?.expand?.(undefined, true);
      }
      expandedTreeKeys.value = Array.from(merged);
    }
  } else if (!key) {
    lastAutoExpandedKey = null;
  }
}

watch(
  [activeTreeNodeKey, () => ws.collectionTree],
  () => {
    syncSidebarToActiveTab();
  },
  { immediate: true },
);

watch(sidebarTab, (tab) => {
  if (
    tab === "history" &&
    ws.isAuthenticated &&
    ws.activeWorkspaceId &&
    lastHistoryWsId.value !== ws.activeWorkspaceId
  ) {
    lastHistoryWsId.value = ws.activeWorkspaceId;
    store.syncHistoryFromServer();
  }
});
const sidebarSections = ref<string[]>([]);
const postmanFileInput = ref<HTMLInputElement | null>(null);
const openApiFileInput = ref<HTMLInputElement | null>(null);
const insomniaFileInput = ref<HTMLInputElement | null>(null);
const harFileInput = ref<HTMLInputElement | null>(null);
const universalFileInput = ref<HTMLInputElement | null>(null);
const universalImportTargetParentId = ref<string | undefined>(undefined);
const historySearch = ref("");
const historyMethodFilter = ref("");

const filteredHistory = computed(() => {
  const q = historySearch.value.trim().toLowerCase();
  const m = historyMethodFilter.value;
  return store.history.filter((h) => {
    if (m && h.method !== m) return false;
    if (q && !h.url.toLowerCase().includes(q)) return false;
    return true;
  });
});

const isSidebarVertical = computed(
  () =>
    settings.sidebarPosition === "top" || settings.sidebarPosition === "bottom",
);

function triggerPostmanImport() {
  postmanFileInput.value?.click();
}

function triggerOpenApiImport() {
  openApiFileInput.value?.click();
}

async function handlePostmanFileSelected(e: Event) {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  try {
    const text = await file.text();
    await ws.importPostmanJson(text);
    ElMessage.success("Postman collection imported");
  } catch (err) {
    ElMessage.error(err instanceof Error ? err.message : "Import failed");
  } finally {
    input.value = "";
  }
}

const importTargetDialogVisible = ref(false);
const importTargetMode = ref<"current" | "new">("current");
const importNewWorkspaceName = ref("");
const importingCollection = ref(false);
let pendingImportAction: (() => Promise<void>) | null = null;

function openImportDestinationDialog(
  defaultWsName: string,
  action: () => Promise<void>,
) {
  importTargetMode.value = "current";
  importNewWorkspaceName.value =
    defaultWsName.replace(/\.[^.]+$/, "") || "Imported Workspace";
  pendingImportAction = action;
  importTargetDialogVisible.value = true;
}

async function confirmImportDestination() {
  if (!pendingImportAction) return;
  importingCollection.value = true;
  try {
    if (importTargetMode.value === "new") {
      const wsName =
        importNewWorkspaceName.value.trim() || "Imported Workspace";
      await ws.createTeamWorkspace(wsName);
    }
    await pendingImportAction();
    importTargetDialogVisible.value = false;
    pendingImportAction = null;
  } catch (err) {
    ElMessage.error(err instanceof Error ? err.message : "Import failed");
  } finally {
    importingCollection.value = false;
  }
}

async function handleOpenApiFileSelected(e: Event) {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  const text = await file.text();
  input.value = "";
  openImportDestinationDialog(file.name, async () => {
    await ws.importOpenApiJson(text);
    ElMessage.success("OpenAPI spec imported");
  });
}

async function handleInsomniaFileSelected(e: Event) {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  const text = await file.text();
  input.value = "";
  openImportDestinationDialog(file.name, async () => {
    await ws.importInsomniaJson(text);
    ElMessage.success("Insomnia collection imported");
  });
}

async function handleHarFileSelected(e: Event) {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  const text = await file.text();
  input.value = "";
  openImportDestinationDialog(file.name, async () => {
    await ws.importHarJson(text);
    ElMessage.success("HAR file imported");
  });
}

function triggerUniversalImport(parentId?: string) {
  universalImportTargetParentId.value = parentId;
  universalFileInput.value?.click();
}

async function handleUniversalFileSelected(e: Event) {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  const text = await file.text();
  const fileName = file.name;
  const targetParent = universalImportTargetParentId.value;
  universalImportTargetParentId.value = undefined;
  input.value = "";
  openImportDestinationDialog(fileName, async () => {
    const res = await ws.importUniversalCollection(
      text,
      fileName,
      targetParent,
    );
    ElMessage.success(`Imported "${res.name}" (${res.format})`);
  });
}

const MockServerDialog = defineAsyncComponent(
  () => import("./modals/MockServerDialog.vue"),
);
const isDesktop = Boolean(
  (window as unknown as { apiOpenDesktop?: { isDesktop?: boolean } })
    .apiOpenDesktop?.isDesktop,
);
const mockServerVisible = ref(false);
const mockServerCollection = ref<CollectionDto | null>(null);
const addRequestExpandedId = ref<string | null>(null);
const openDropdownNodeId = ref<string | null>(null);

function handleNodeDropdownVisible(visible: boolean, nodeId: string) {
  if (visible) {
    openDropdownNodeId.value = nodeId;
  } else {
    if (openDropdownNodeId.value === nodeId) {
      openDropdownNodeId.value = null;
    }
    addRequestExpandedId.value = null;
  }
}

function openMockServer(col: CollectionDto) {
  mockServerCollection.value = col;
  mockServerVisible.value = true;
}

async function copyMockUrl(col: CollectionDto) {
  const url = `${API_BASE}/mock/${col.id}`;
  await navigator.clipboard.writeText(url);
  ElMessage.success(`Mock base URL copied: ${url}`);
}

function isPickerAbortError(err: unknown): boolean {
  return (
    Boolean(err && typeof err === "object" && (err as { name?: string }).name === "AbortError") ||
    (err instanceof Error && /aborted/i.test(err.message))
  );
}

async function handleSyncGitFolder() {
  try {
    const res = await syncWorkspaceToLocalFolder(
      ws.collectionTree,
      ws.environments,
    );
    ElMessage.success(
      `Synced ${res.filesWritten} file(s) to "${res.folderName}" (Git-ready)`,
    );
  } catch (err) {
    if (isPickerAbortError(err)) return;
    ElMessage.error(err instanceof Error ? err.message : "Folder sync failed");
  }
}

async function handleImportGitFolder() {
  try {
    const files = await readCollectionsFromLocalFolder();
    let count = 0;
    for (const f of files) {
      try {
        await ws.importUniversalCollection(f.content, f.name);
        count++;
      } catch {
        // skip non-collection files
      }
    }
    ElMessage.success(`Loaded ${count} collection file(s) from folder`);
  } catch (err) {
    if (isPickerAbortError(err)) return;
    ElMessage.error(
      err instanceof Error ? err.message : "Folder import failed",
    );
  }
}

function allowTreeDrop(
  draggingNode: { data: CollectionTreeNode },
  dropNode: { data: CollectionTreeNode },
  type: "prev" | "next" | "inner",
) {
  if (type === "inner" && dropNode.data.kind !== "collection") return false;
  if (
    draggingNode.data.kind === "collection" &&
    dropNode.data.kind === "request"
  ) {
    return false;
  }
  if (
    draggingNode.data.kind === "request" &&
    dropNode.data.kind === "collection" &&
    type !== "inner"
  ) {
    return false;
  }
  return true;
}

async function handleTreeDrop(
  draggingNode: { data: CollectionTreeNode },
  dropNode: { data: CollectionTreeNode },
  dropType: "before" | "after" | "inner",
) {
  const drag = draggingNode.data;
  const drop = dropNode.data;
  if (drag.kind === "request" && drag.request) {
    const targetColId =
      dropType === "inner" && drop.collection
        ? drop.collection.id
        : drop.request?.collectionId;
    if (!targetColId) return;
    const dropOrder = drop.request?.order ?? 0;
    const nextOrder =
      dropType === "inner"
        ? 0
        : dropType === "before"
          ? Math.max(0, dropOrder - 1)
          : dropOrder + 1;
    await ws.moveOrReorderRequest(drag.request.id, targetColId, nextOrder);
  } else if (drag.kind === "collection" && drag.collection) {
    const nextParentId =
      dropType === "inner" && drop.collection
        ? drop.collection.id
        : (drop.collection?.parentId ?? null);
    const dropOrder = drop.collection?.order ?? 0;
    const nextOrder =
      dropType === "inner"
        ? 0
        : dropType === "before"
          ? Math.max(0, dropOrder - 1)
          : dropOrder + 1;
    await ws.moveOrReorderCollection(
      drag.collection.id,
      nextParentId,
      nextOrder,
    );
  }
}

function handleTreeNodeClick(node: CollectionTreeNode) {
  if (node.kind === "request" && node.request) {
    store.openSavedRequest(node.request);
  }
}

const busyNodeId = ref<string | null>(null);

async function handleTreeDelete(node: CollectionTreeNode) {
  if (busyNodeId.value) return;
  busyNodeId.value = node.id;
  try {
    if (node.kind === "collection" && node.collection) {
      await ws.deleteCollection(node.collection.id);
      ElMessage.success("Collection deleted");
    } else if (node.kind === "request" && node.request) {
      await ws.deleteRequest(node.request.id);
      ElMessage.success("Request deleted");
    }
  } finally {
    busyNodeId.value = null;
  }
}

async function handleCreateSubfolder(col: CollectionDto) {
  try {
    const { value } = await ElMessageBox.prompt(
      "Enter sub-folder name",
      `New Sub-folder in "${col.name}"`,
      {
        confirmButtonText: "Create",
        cancelButtonText: "Cancel",
        inputPlaceholder: "Folder name",
      },
    );
    if (!value?.trim()) return;
    await ws.createCollection(value.trim(), col.id);
    ElMessage.success("Sub-folder created");
  } catch {
    // cancelled
  }
}

async function handleRenameNode(node: CollectionTreeNode) {
  try {
    const { value } = await ElMessageBox.prompt("Enter new name", "Rename", {
      confirmButtonText: "Save",
      cancelButtonText: "Cancel",
      inputValue: node.label,
    });
    if (!value?.trim()) return;
    if (node.kind === "collection" && node.collection) {
      await ws.updateCollection(node.collection.id, { name: value.trim() });
    } else if (node.kind === "request" && node.request) {
      await ws.renameRequest(node.request.id, value.trim());
    }
    ElMessage.success("Renamed");
  } catch {
    // cancelled
  }
}

async function handleDuplicateNode(node: CollectionTreeNode) {
  if (node.kind === "collection" && node.collection) {
    await ws.duplicateCollection(node.collection.id);
    ElMessage.success("Collection duplicated");
  } else if (node.kind === "request" && node.request) {
    await ws.duplicateRequest(node.request);
    ElMessage.success("Request duplicated");
  }
}

function statusClass(code?: number): string {
  if (!code) return "status-1xx";
  if (code >= 200 && code < 300) return "status-2xx";
  if (code >= 300 && code < 400) return "status-3xx";
  if (code >= 400 && code < 500) return "status-4xx";
  if (code >= 500) return "status-5xx";
  return "status-1xx";
}

function startSidebarResize(e: MouseEvent) {
  e.preventDefault();
  const startX = e.clientX;
  const startY = e.clientY;
  const startWidth = settings.sidebarWidth;
  const startHeight = settings.sidebarHeight;

  const onMove = (ev: MouseEvent) => {
    if (settings.sidebarPosition === "left") {
      settings.sidebarWidth = Math.min(
        480,
        Math.max(200, startWidth + (ev.clientX - startX)),
      );
    } else if (settings.sidebarPosition === "right") {
      settings.sidebarWidth = Math.min(
        480,
        Math.max(200, startWidth + (startX - ev.clientX)),
      );
    } else if (settings.sidebarPosition === "top") {
      settings.sidebarHeight = Math.min(
        420,
        Math.max(140, startHeight + (ev.clientY - startY)),
      );
    } else {
      settings.sidebarHeight = Math.min(
        420,
        Math.max(140, startHeight + (startY - ev.clientY)),
      );
    }
  };
  const onUp = () => {
    window.removeEventListener("mousemove", onMove);
    window.removeEventListener("mouseup", onUp);
  };
  window.addEventListener("mousemove", onMove);
  window.addEventListener("mouseup", onUp);
}

defineExpose({
  triggerPostmanImport,
  triggerOpenApiImport,
});
</script>

<template>
  <!-- Quick Action Rail (docked next to Sidebar) -->
  <aside class="quick-rail desktop-sidebar">
    <div class="rail-group">
      <el-tooltip
        content="Import cURL (Ctrl+I)"
        placement="right"
        :show-after="250"
      >
        <button type="button" class="rail-btn" @click="emit('open-curl')">
          <el-icon><Upload /></el-icon>
        </button>
      </el-tooltip>
      <el-tooltip
        content="Share Request (Ctrl+U)"
        placement="right"
        :show-after="250"
      >
        <button type="button" class="rail-btn" @click="emit('share-request')">
          <el-icon><Share /></el-icon>
        </button>
      </el-tooltip>
      <el-tooltip content="Code Snippet" placement="right" :show-after="250">
        <button
          type="button"
          class="rail-btn"
          :class="{ active: activeRightTool === 'snippet' }"
          @click="emit('open-snippet')"
        >
          <el-icon><CopyDocument /></el-icon>
        </button>
      </el-tooltip>
    </div>

    <div class="rail-divider" />

    <div class="rail-group">
      <el-tooltip
        content="API Flows (Chaining)"
        placement="right"
        :show-after="250"
      >
        <button
          type="button"
          class="rail-btn"
          :class="{ active: activeRightTool === 'flows' }"
          @click="emit('open-flows')"
        >
          <el-icon><Connection /></el-icon>
        </button>
      </el-tooltip>
      <el-tooltip
        content="Data Schemas / Models"
        placement="right"
        :show-after="250"
      >
        <button
          type="button"
          class="rail-btn"
          :class="{ active: activeRightTool === 'schemas' }"
          @click="emit('open-schemas')"
        >
          <el-icon><Grid /></el-icon>
        </button>
      </el-tooltip>
      <el-tooltip
        v-if="isDesktop"
        content="Local Database SQL Client"
        placement="right"
        :show-after="250"
      >
        <button
          type="button"
          class="rail-btn"
          :class="{ active: activeRightTool === 'db' }"
          @click="emit('open-db-client')"
        >
          <el-icon><Monitor /></el-icon>
        </button>
      </el-tooltip>
      <el-tooltip
        content="Proxy Recorder / Sniffer"
        placement="right"
        :show-after="250"
      >
        <button
          type="button"
          class="rail-btn"
          :class="{ active: activeRightTool === 'recorder' }"
          @click="emit('open-proxy-recorder')"
        >
          <el-icon><Refresh /></el-icon>
        </button>
      </el-tooltip>
    </div>

    <div class="rail-divider" />

    <el-dropdown
      placement="right-start"
      trigger="click"
      @command="
        (cmd: string) => {
          if (cmd === 'toolbox') emit('open-toolbox');
          else if (cmd === 'webhook') emit('open-webhook-bin');
          else if (cmd === 'trash') emit('open-trash');
          else if (cmd === 'plugins') emit('open-marketplace');
        }
      "
    >
      <button
        type="button"
        class="rail-btn"
        :class="{
          active:
            activeRightTool === 'toolbox' ||
            activeRightTool === 'webhook' ||
            activeRightTool === 'trash' ||
            activeRightTool === 'marketplace',
        }"
        title="Developer Tools &amp; Utilities"
      >
        <el-icon><MoreFilled /></el-icon>
      </button>
      <template #dropdown>
        <el-dropdown-menu>
          <el-dropdown-item command="toolbox"
            >Dev Toolbox (JWT / TS / Hash)</el-dropdown-item
          >
          <el-dropdown-item command="webhook"
            >Webhook Receiver / Bin</el-dropdown-item
          >
          <el-dropdown-item command="trash"
            >Trash / Recycle Bin</el-dropdown-item
          >
          <el-dropdown-item command="plugins"
            >Plugins &amp; Themes</el-dropdown-item
          >
        </el-dropdown-menu>
      </template>
    </el-dropdown>
  </aside>

  <el-aside
    v-show="!settings.sidebarHidden"
    :width="isSidebarVertical ? '100%' : `${settings.sidebarWidth}px`"
    :style="isSidebarVertical ? { height: `${settings.sidebarHeight}px` } : {}"
    class="sidebar desktop-sidebar"
  >
    <div class="sidebar-top-bar">
      <button
        type="button"
        class="sidebar-col-btn"
        :class="{ active: sidebarTab === 'collections' }"
        @click="sidebarTab = 'collections'"
      >
        <el-icon><Collection /></el-icon>
        <span>Collections</span>
      </button>

      <div class="sidebar-top-right">
        <button
          type="button"
          class="sidebar-icon-btn"
          :class="{ active: sidebarTab === 'history' }"
          title="History"
          @click="sidebarTab = 'history'"
        >
          <el-icon><Clock /></el-icon>
        </button>

        <el-popover
          v-model:visible="envPopoverOpen"
          placement="bottom-end"
          :width="260"
          trigger="click"
          popper-class="top-switcher-popover"
        >
        <template #reference>
          <button
            type="button"
            class="sidebar-env-pill"
            :class="{ 'is-open': envPopoverOpen }"
            title="Switch Environment"
          >
            <span
              class="env-status-dot"
              :class="{ active: Boolean(ws.activeEnvId) }"
            />
            <span class="sidebar-env-name">{{ activeEnvName }}</span>
            <el-icon class="sidebar-env-caret"><ArrowDown /></el-icon>
          </button>
        </template>
        <div class="switcher-pop">
          <el-input
            v-model="envFilter"
            size="small"
            clearable
            :prefix-icon="Search"
            placeholder="Find environment..."
            class="switcher-search"
          />
          <div class="switcher-list">
            <button
              type="button"
              class="switcher-item"
              :class="{ active: !ws.activeEnvId }"
              @click="selectEnvironment(null)"
            >
              <span class="switcher-item-left">
                <el-icon v-if="!ws.activeEnvId" class="switcher-check"
                  ><Check
                /></el-icon>
                <span v-else class="env-status-dot" />
                <span class="switcher-item-name">No Environment</span>
              </span>
            </button>
            <button
              v-for="env in filteredEnvironments"
              :key="env.id"
              type="button"
              class="switcher-item"
              :class="{ active: ws.activeEnvId === env.id }"
              @click="selectEnvironment(env.id)"
            >
              <span class="switcher-item-left">
                <el-icon v-if="ws.activeEnvId === env.id" class="switcher-check"
                  ><Check
                /></el-icon>
                <span v-else class="env-status-dot" />
                <span class="switcher-item-name">{{ env.name }}</span>
              </span>
              <span class="switcher-item-right">
                <span class="select-opt-count"
                  >{{ env.variables.length }} vars</span
                >
                <el-button
                  size="small"
                  link
                  type="primary"
                  :icon="Edit"
                  title="Edit environment"
                  @click.stop="
                    envPopoverOpen = false;
                    emit('open-env-dialog', env.id);
                  "
                />
              </span>
            </button>
          </div>
          <div class="switcher-footer-stack">
            <div class="switcher-footer">
              <el-input
                v-model="quickNewEnvName"
                size="small"
                placeholder="New environment..."
                @keyup.enter="handleQuickCreateEnv"
              />
              <el-button
                size="small"
                type="primary"
                @click="handleQuickCreateEnv"
              >
                Add
              </el-button>
            </div>
            <el-button
              size="small"
              plain
              style="width: 100%"
              :icon="Edit"
              @click="
                envPopoverOpen = false;
                emit('open-env-dialog');
              "
            >
              Manage Environments
            </el-button>
          </div>
        </div>
      </el-popover>
      </div>
    </div>

    <div
      v-if="sidebarTab === 'collections'"
      class="sidebar-pane-body"
    >
        <template v-if="ws.isAuthenticated">
          <div class="sidebar-toolbar" style="gap: 8px">
            <el-input
              v-model="treeSearchQuery"
              size="small"
              :prefix-icon="Search"
              placeholder="Search collections..."
              clearable
              style="flex: 1; min-width: 0"
            />
            <div
              style="
                display: flex;
                gap: 6px;
                align-items: center;
                flex-shrink: 0;
              "
            >
              <el-dropdown trigger="click">
                <el-button
                  size="small"
                  circle
                  :icon="Upload"
                  title="Import Collection / OpenAPI / cURL"
                />
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item @click="triggerUniversalImport()">
                      Auto-Detect Any Collection
                    </el-dropdown-item>
                    <el-dropdown-item divided @click="triggerPostmanImport">
                      Postman v2.1 (.json)
                    </el-dropdown-item>
                    <el-dropdown-item @click="triggerUniversalImport()">
                      Hoppscotch (.json)
                    </el-dropdown-item>
                    <el-dropdown-item @click="triggerOpenApiImport">
                      OpenAPI / Swagger (.json / .yaml)
                    </el-dropdown-item>
                    <el-dropdown-item @click="insomniaFileInput?.click()">
                      Insomnia v4 (.json)
                    </el-dropdown-item>
                    <el-dropdown-item @click="triggerUniversalImport()">
                      Thunder Client (.json)
                    </el-dropdown-item>
                    <el-dropdown-item @click="triggerUniversalImport()">
                      Bruno Collection (.json)
                    </el-dropdown-item>
                    <el-dropdown-item @click="harFileInput?.click()">
                      Network HAR (.har)
                    </el-dropdown-item>
                    <el-dropdown-item @click="triggerUniversalImport()">
                      SOAP / WSDL (.wsdl / .xml)
                    </el-dropdown-item>
                    <el-dropdown-item divided @click="emit('open-curl')">
                      cURL Command (Ctrl+I)
                    </el-dropdown-item>
                    <el-dropdown-item @click="emit('open-git-sync')">
                      Import from Git Repo / Folder...
                    </el-dropdown-item>
                    <el-dropdown-item @click="handleImportGitFolder">
                      Load from Local Git Folder
                    </el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
              <el-dropdown trigger="click">
                <el-button
                  size="small"
                  circle
                  :icon="Download"
                  title="Export All Collections (Any Format)"
                />
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item @click="emit('open-git-sync')">
                      Git Repo &amp; Local Folder Sync...
                    </el-dropdown-item>
                    <el-dropdown-item @click="handleSyncGitFolder">
                      Quick Sync to Local Git Folder
                    </el-dropdown-item>
                    <el-dropdown-item divided @click="emit('export-all')">
                      Api-Open Bundle (.json)
                    </el-dropdown-item>
                    <el-dropdown-item
                      @click="emit('export-all-format', 'postman')"
                    >
                      Postman v2.1 (.json)
                    </el-dropdown-item>
                    <el-dropdown-item
                      @click="emit('export-all-format', 'hoppscotch')"
                    >
                      Hoppscotch (.json)
                    </el-dropdown-item>
                    <el-dropdown-item
                      @click="emit('export-all-format', 'openapi-json')"
                    >
                      OpenAPI 3.0 (.json)
                    </el-dropdown-item>
                    <el-dropdown-item
                      @click="emit('export-all-format', 'openapi-yaml')"
                    >
                      OpenAPI 3.0 (.yaml)
                    </el-dropdown-item>
                    <el-dropdown-item
                      @click="emit('export-all-format', 'insomnia')"
                    >
                      Insomnia v4 (.json)
                    </el-dropdown-item>
                    <el-dropdown-item
                      @click="emit('export-all-format', 'thunder')"
                    >
                      Thunder Client (.json)
                    </el-dropdown-item>
                    <el-dropdown-item
                      @click="emit('export-all-format', 'bruno')"
                    >
                      Bruno Collection (.json)
                    </el-dropdown-item>
                    <el-dropdown-item
                      divided
                      @click="emit('export-all-format', 'markdown')"
                    >
                      Markdown Docs (.md)
                    </el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
              <el-button
                v-if="ws.canEdit"
                size="small"
                circle
                type="primary"
                plain
                :icon="Plus"
                title="New Collection"
                @click="emit('open-new-collection')"
              />
            </div>
            <input
              ref="postmanFileInput"
              type="file"
              accept=".json,application/json"
              style="display: none"
              @change="handlePostmanFileSelected"
            />
            <input
              ref="openApiFileInput"
              type="file"
              accept=".json,.yaml,.yml,application/json,text/yaml"
              style="display: none"
              @change="handleOpenApiFileSelected"
            />
            <input
              ref="insomniaFileInput"
              type="file"
              accept=".json,application/json"
              style="display: none"
              @change="handleInsomniaFileSelected"
            />
            <input
              ref="harFileInput"
              type="file"
              accept=".har,.json,application/json"
              style="display: none"
              @change="handleHarFileSelected"
            />
            <input
              ref="universalFileInput"
              type="file"
              accept=".json,.yaml,.yml,.har,.sh,.txt,.bru,.wsdl,.xml,application/json,text/yaml,text/plain,text/xml"
              style="display: none"
              @change="handleUniversalFileSelected"
            />
          </div>
          <div class="sidebar-tree-scroll">
            <div v-if="ws.isBusy && !ws.collectionTree.length" class="sidebar-skeleton-list">
              <div v-for="n in 6" :key="n" class="sidebar-skeleton-row">
                <span class="sk-dot" />
                <span class="sk-bar" :style="{ width: `${55 + (n % 3) * 14}%` }" />
              </div>
            </div>
            <el-empty
              v-else-if="!ws.collectionTree.length"
              description="No collections yet"
              :image-size="54"
            />
            <el-tree
              v-else
              ref="collectionTreeRef"
              :data="ws.collectionTree"
              node-key="id"
              highlight-current
              :filter-node-method="filterTreeNode"
              :draggable="ws.canEdit"
              :allow-drop="allowTreeDrop"
              @node-click="handleTreeNodeClick"
              @node-drop="handleTreeDrop"
              @node-expand="handleNodeExpand"
              @node-collapse="handleNodeCollapse"
            >
              <template #default="{ data }">
                <div
                  class="tree-row"
                  :class="{ 'is-active-node': data.id === activeTreeNodeKey }"
                >
                  <span class="tree-label">
                    <el-icon v-if="data.kind === 'collection'">
                      <Folder />
                    </el-icon>
                    <span
                      v-else
                      class="method-badge"
                      :class="`method-${data.request?.method}`"
                    >
                      {{ data.request?.method }}
                    </span>
                    <span class="tree-text" :title="data.label">{{
                      data.label
                    }}</span>
                    <el-icon
                      v-if="
                        busyNodeId === data.id ||
                        (data.kind === 'collection' &&
                          addingCollectionId === data.collection?.id)
                      "
                      class="is-loading"
                      style="color: var(--el-color-primary); flex-shrink: 0"
                    >
                      <Loading />
                    </el-icon>
                  </span>
                  <span
                    class="tree-actions"
                    :class="{ 'is-menu-open': openDropdownNodeId === data.id }"
                  >
                    <el-button
                      v-if="data.kind === 'collection' && data.collection"
                      :icon="Plus"
                      :loading="addingCollectionId === data.collection.id"
                      :disabled="
                        busyNodeId === data.id ||
                        addingCollectionId === data.collection.id
                      "
                      link
                      size="small"
                      title="Add HTTP Request"
                      @click.stop="emit('add-request', data.collection, 'http')"
                    />
                    <el-button
                      v-if="data.kind === 'collection'"
                      :icon="VideoPlay"
                      link
                      type="success"
                      size="small"
                      title="Run Collection"
                      @click.stop="emit('open-runner', data)"
                    />
                    <el-dropdown
                      trigger="click"
                      placement="bottom-start"
                      @click.stop
                      @visible-change="(v: boolean) => handleNodeDropdownVisible(v, data.id)"
                    >
                      <el-button
                        :icon="MoreFilled"
                        link
                        size="small"
                        title="More Actions"
                        @click.stop
                      />
                      <template #dropdown>
                        <el-dropdown-menu
                          v-if="data.kind === 'collection' && data.collection"
                          class="tree-node-dropdown-menu"
                        >
                          <div class="add-req-submenu-wrap">
                            <div
                              class="add-req-trigger"
                              @click.stop="
                                addRequestExpandedId =
                                  addRequestExpandedId === data.collection.id
                                    ? null
                                    : data.collection.id
                              "
                            >
                              <span
                                style="
                                  display: inline-flex;
                                  align-items: center;
                                  gap: 8px;
                                "
                              >
                                <el-icon><Plus /></el-icon>
                                <span>Add request</span>
                              </span>
                              <el-icon
                                class="add-req-chevron"
                                :class="{
                                  'is-open':
                                    addRequestExpandedId === data.collection.id,
                                }"
                              >
                                <ArrowRight />
                              </el-icon>
                            </div>
                            <div
                              v-show="
                                addRequestExpandedId === data.collection.id
                              "
                              class="add-req-inline-list"
                            >
                              <el-dropdown-item
                                class="add-req-opt"
                                @click="
                                  emit('add-request', data.collection, 'http');
                                  addRequestExpandedId = null;
                                "
                              >
                                <span class="proto-pill proto-http">HTTP</span>
                                <span>HTTP</span>
                              </el-dropdown-item>
                              <el-dropdown-item
                                class="add-req-opt"
                                @click="
                                  emit(
                                    'add-request',
                                    data.collection,
                                    'graphql',
                                  );
                                  addRequestExpandedId = null;
                                "
                              >
                                <span class="proto-pill proto-gql">GQL</span>
                                <span>GraphQL</span>
                              </el-dropdown-item>
                              <el-dropdown-item
                                class="add-req-opt"
                                @click="
                                  emit('add-request', data.collection, 'grpc');
                                  addRequestExpandedId = null;
                                "
                              >
                                <span class="proto-pill proto-grpc">gRPC</span>
                                <span>gRPC</span>
                              </el-dropdown-item>
                              <el-dropdown-item
                                class="add-req-opt"
                                @click="
                                  emit('add-request', data.collection, 'ws');
                                  addRequestExpandedId = null;
                                "
                              >
                                <span class="proto-pill proto-ws">WS</span>
                                <span>WebSocket</span>
                              </el-dropdown-item>
                              <el-dropdown-item
                                class="add-req-opt"
                                @click="
                                  emit(
                                    'add-request',
                                    data.collection,
                                    'socketio',
                                  );
                                  addRequestExpandedId = null;
                                "
                              >
                                <span class="proto-pill proto-sio">IO</span>
                                <span>Socket.IO</span>
                              </el-dropdown-item>
                              <el-dropdown-item
                                class="add-req-opt"
                                @click="
                                  emit('add-request', data.collection, 'mqtt');
                                  addRequestExpandedId = null;
                                "
                              >
                                <span class="proto-pill proto-mqtt">MQTT</span>
                                <span>MQTT</span>
                              </el-dropdown-item>
                              <el-dropdown-item
                                class="add-req-opt"
                                @click="
                                  emit('add-request', data.collection, 'sse');
                                  addRequestExpandedId = null;
                                "
                              >
                                <span class="proto-pill proto-sse">SSE</span>
                                <span>SSE</span>
                              </el-dropdown-item>
                            </div>
                          </div>
                          <el-dropdown-item
                            :icon="FolderAdd"
                            @click="handleCreateSubfolder(data.collection)"
                          >
                            Add folder
                          </el-dropdown-item>
                          <el-dropdown-item
                            divided
                            :icon="VideoPlay"
                            @click="emit('open-runner', data)"
                          >
                            Run
                          </el-dropdown-item>
                          <el-dropdown-item
                            :icon="Collection"
                            @click="
                              emit('open-collection-settings', data.collection)
                            "
                          >
                            Auth &amp; Headers
                          </el-dropdown-item>
                          <el-dropdown-item
                            :icon="Edit"
                            @click="handleRenameNode(data)"
                          >
                            Rename
                          </el-dropdown-item>
                          <el-dropdown-item
                            :icon="CopyDocument"
                            @click="handleDuplicateNode(data)"
                          >
                            Duplicate
                          </el-dropdown-item>
                          <el-dropdown-item
                            divided
                            :icon="Document"
                            @click="emit('open-docs', data)"
                          >
                            View API Docs
                          </el-dropdown-item>
                          <el-dropdown-item
                            :icon="Refresh"
                            @click="emit('open-snapshots', data.collection)"
                          >
                            Version Snapshots
                          </el-dropdown-item>
                          <el-dropdown-item
                            :icon="Monitor"
                            @click="openMockServer(data.collection)"
                          >
                            Mock Server &amp; Endpoints
                          </el-dropdown-item>
                          <el-dropdown-item
                            :icon="CopyDocument"
                            @click="copyMockUrl(data.collection)"
                          >
                            Copy Mock Server URL
                          </el-dropdown-item>
                          <el-dropdown-item
                            :icon="Upload"
                            @click="triggerUniversalImport(data.collection.id)"
                          >
                            Import Into Folder...
                          </el-dropdown-item>
                          <el-dropdown-item
                            divided
                            :icon="Download"
                            @click="emit('export-format', data, 'postman')"
                          >
                            Export Postman (.json)
                          </el-dropdown-item>
                          <el-dropdown-item
                            :icon="Download"
                            @click="emit('export-format', data, 'hoppscotch')"
                          >
                            Export Hoppscotch (.json)
                          </el-dropdown-item>
                          <el-dropdown-item
                            :icon="Download"
                            @click="emit('export-format', data, 'openapi-json')"
                          >
                            Export OpenAPI 3.0 (.json)
                          </el-dropdown-item>
                          <el-dropdown-item
                            :icon="Download"
                            @click="emit('export-format', data, 'openapi-yaml')"
                          >
                            Export OpenAPI 3.0 (.yaml)
                          </el-dropdown-item>
                          <el-dropdown-item
                            :icon="Download"
                            @click="emit('export-format', data, 'insomnia')"
                          >
                            Export Insomnia v4 (.json)
                          </el-dropdown-item>
                          <el-dropdown-item
                            :icon="Download"
                            @click="emit('export-format', data, 'thunder')"
                          >
                            Export Thunder Client (.json)
                          </el-dropdown-item>
                          <el-dropdown-item
                            :icon="Download"
                            @click="emit('export-format', data, 'bruno')"
                          >
                            Export Bruno (.json)
                          </el-dropdown-item>
                          <el-dropdown-item
                            :icon="Download"
                            @click="emit('export-format', data, 'markdown')"
                          >
                            Export Markdown Docs (.md)
                          </el-dropdown-item>
                          <el-dropdown-item
                            divided
                            :icon="Delete"
                            :disabled="busyNodeId === data.id"
                            @click="handleTreeDelete(data)"
                          >
                            {{
                              busyNodeId === data.id ? "Deleting..." : "Delete"
                            }}
                          </el-dropdown-item>
                        </el-dropdown-menu>
                        <el-dropdown-menu v-else>
                          <el-dropdown-item
                            :icon="Edit"
                            @click="handleRenameNode(data)"
                          >
                            Rename
                          </el-dropdown-item>
                          <el-dropdown-item
                            :icon="CopyDocument"
                            @click="handleDuplicateNode(data)"
                          >
                            Duplicate
                          </el-dropdown-item>
                          <el-dropdown-item
                            divided
                            :icon="Delete"
                            :disabled="busyNodeId === data.id"
                            @click="handleTreeDelete(data)"
                          >
                            {{
                              busyNodeId === data.id ? "Deleting..." : "Delete"
                            }}
                          </el-dropdown-item>
                        </el-dropdown-menu>
                      </template>
                    </el-dropdown>
                  </span>
                </div>
              </template>
            </el-tree>
          </div>

          <el-collapse v-model="sidebarSections" class="sidebar-sections">
            <el-collapse-item title="DOCUMENTS" name="documents">
              <el-text size="small" type="info">
                {{ workspaceSummary || "No workspace summary yet." }}
              </el-text>
              <div style="margin-top: 6px">
                <el-button
                  size="small"
                  :icon="Document"
                  @click="emit('open-overview')"
                >
                  Edit README
                </el-button>
              </div>
            </el-collapse-item>

            <el-collapse-item title="SPECS" name="specs">
              <el-text size="small" type="info">
                Import or interactively browse OpenAPI 3.0 Specs
              </el-text>
              <div
                style="
                  margin-top: 6px;
                  display: flex;
                  gap: 6px;
                  flex-wrap: wrap;
                "
              >
                <el-button
                  size="small"
                  :icon="Upload"
                  @click="triggerOpenApiImport"
                >
                  Import
                </el-button>
                <el-button
                  size="small"
                  :icon="View"
                  @click="emit('open-spec-viewer')"
                >
                  View Spec
                </el-button>
              </div>
            </el-collapse-item>

            <el-collapse-item title="LOCAL VAULT" name="vault">
              <el-text size="small" type="info">
                {{ consoleStore.localVault.length }} secret(s) stored locally
              </el-text>
              <div style="margin-top: 6px">
                <el-button
                  size="small"
                  :icon="Key"
                  @click="emit('open-variables')"
                >
                  Open Vault
                </el-button>
              </div>
            </el-collapse-item>

            <el-collapse-item title="MONITORS" name="monitors">
              <el-text size="small" type="info">
                {{ ws.monitors.length }} scheduled monitor(s)
              </el-text>
              <div style="margin-top: 6px">
                <el-button
                  size="small"
                  :icon="VideoPlay"
                  @click="emit('open-monitors')"
                >
                  Manage Monitors
                </el-button>
              </div>
            </el-collapse-item>
          </el-collapse>
        </template>
        <div v-else class="sidebar-signin-wrap">
          <div class="sidebar-signin-card">
            <div class="sidebar-signin-icon">
              <el-icon><Collection /></el-icon>
            </div>
            <div class="sidebar-signin-title">Sync Your Workspace</div>
            <div class="sidebar-signin-desc">
              Sign in to sync collections, environments, and team workspaces across devices.
            </div>
            <el-button
              type="primary"
              size="small"
              style="width: 100%"
              @click="emit('open-auth')"
            >
              Sign In / Create Account
            </el-button>
          </div>
        </div>
      </div>

      <div v-else class="sidebar-pane-body">
        <div class="sidebar-toolbar">
          <el-text size="small" type="info">Recent requests</el-text>
          <el-button
            v-if="store.history.length"
            link
            type="danger"
            size="small"
            :icon="Delete"
            @click="store.clearHistory"
          >
            Clear
          </el-button>
        </div>
        <div style="display: flex; gap: 6px; margin-bottom: 8px">
          <el-input
            v-model="historySearch"
            size="small"
            placeholder="Filter URL..."
            clearable
          />
          <el-select
            v-model="historyMethodFilter"
            size="small"
            placeholder="All"
            clearable
            style="width: 90px"
          >
            <el-option label="GET" value="GET" />
            <el-option label="POST" value="POST" />
            <el-option label="PUT" value="PUT" />
            <el-option label="DELETE" value="DELETE" />
          </el-select>
        </div>
        <el-skeleton
          v-if="ws.loadingData && !filteredHistory.length"
          animated
          :rows="6"
          style="padding: 8px 4px"
        />
        <el-empty
          v-else-if="!filteredHistory.length"
          description="No matching history"
          :image-size="54"
        />
        <div v-else class="history-list">
          <div
            v-for="item in filteredHistory"
            :key="item.id"
            class="history-item"
            @click="
              store.addTab({
                method: item.method,
                url: item.url,
                name: item.url,
              })
            "
          >
            <span class="method-badge" :class="`method-${item.method}`">
              {{ item.method }}
            </span>
            <span class="history-url" :title="item.url">{{ item.url }}</span>
            <span
              v-if="item.statusCode"
              class="status-badge"
              :class="statusClass(item.statusCode)"
              style="margin-left: auto; font-size: 11px; padding: 1px 6px"
            >
              {{ item.statusCode }}
            </span>
          </div>
        </div>
      </div>
  </el-aside>

  <el-dialog
    v-model="importTargetDialogVisible"
    title="Import Collection Destination"
    width="min(92vw, 420px)"
    :close-on-click-modal="!importingCollection"
    :close-on-press-escape="!importingCollection"
    :show-close="!importingCollection"
  >
    <el-radio-group
      v-model="importTargetMode"
      :disabled="importingCollection"
      style="
        display: flex;
        flex-direction: column;
        gap: 10px;
        align-items: flex-start;
      "
    >
      <el-radio value="current">
        Import ke Workspace Ini ({{
          ws.workspaces.find((w) => w.id === ws.activeWorkspaceId)?.name ||
          "Current"
        }})
      </el-radio>
      <el-radio value="new">Buat Workspace Baru &amp; Import</el-radio>
    </el-radio-group>
    <el-input
      v-if="importTargetMode === 'new'"
      v-model="importNewWorkspaceName"
      :disabled="importingCollection"
      size="small"
      placeholder="New workspace name..."
      style="margin-top: 10px"
    />
    <div
      v-if="importingCollection && ws.operationProgress.active"
      style="margin-top: 14px"
    >
      <div
        style="
          display: flex;
          justify-content: space-between;
          font-size: 12px;
          margin-bottom: 6px;
          color: var(--ao-text-muted);
        "
      >
        <span
          style="
            overflow: hidden;
            text-overflow: ellipsis;
            white-space: nowrap;
            max-width: 75%;
          "
        >
          {{ ws.operationProgress.detail || ws.operationProgress.label }}
        </span>
        <span
          >{{ ws.operationProgress.percent }}% ({{
            ws.operationProgress.current
          }}/{{ ws.operationProgress.total }})</span
        >
      </div>
      <el-progress
        :percentage="ws.operationProgress.percent"
        :stroke-width="10"
        :show-text="false"
        striped
        striped-flow
      />
    </div>
    <template #footer>
      <el-button
        size="small"
        :disabled="importingCollection"
        @click="importTargetDialogVisible = false"
        >Cancel</el-button
      >
      <el-button
        size="small"
        type="primary"
        :loading="importingCollection"
        @click="confirmImportDestination"
      >
        {{
          importingCollection
            ? `Importing ${ws.operationProgress.percent}%`
            : "Import"
        }}
      </el-button>
    </template>
  </el-dialog>

  <div
    v-show="!settings.sidebarHidden"
    class="sidebar-resizer desktop-sidebar"
    :class="{ 'is-horizontal': isSidebarVertical }"
    title="Drag to resize sidebar"
    @mousedown="startSidebarResize"
  />

  <MockServerDialog
    v-model:visible="mockServerVisible"
    :collection="mockServerCollection"
  />
</template>

<style scoped>
.quick-rail {
  width: 48px;
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  padding: 12px 6px;
  background: var(--ao-surface);
  border-right: 1px solid var(--ao-border);
}
.rail-group {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
}
.rail-divider {
  width: 22px;
  height: 1px;
  background: var(--ao-border);
  margin: 2px 0;
}
.sidebar-pos-right .quick-rail {
  border-right: none;
  border-left: 1px solid var(--ao-border);
}
.rail-btn {
  width: 34px;
  height: 34px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: 1px solid transparent;
  border-radius: 10px;
  background: transparent;
  color: var(--ao-text-muted);
  font-size: 16px;
  cursor: pointer;
  transition:
    color 0.14s ease,
    border-color 0.14s ease;
}
.rail-btn:hover {
  color: var(--ao-accent);
  border-color: var(--ao-border);
}
.rail-btn.active {
  color: var(--ao-accent);
  background: color-mix(in srgb, var(--ao-accent) 14%, transparent);
}
.sidebar {
  background: color-mix(in srgb, var(--ao-surface) 96%, transparent);
  border-right: 1px solid var(--ao-border);
  padding: 10px 12px;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  flex-shrink: 0;
}
.sidebar-top-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: nowrap;
  gap: 5px;
  border-bottom: 1px solid var(--ao-border);
  margin-bottom: 8px;
  padding: 2px 0 8px;
  flex-shrink: 0;
  min-width: 0;
}
.sidebar-col-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 26px;
  padding: 0 7px;
  flex-shrink: 0;
  border-radius: 6px;
  border: 1px solid var(--ao-border);
  background: var(--ao-surface-2);
  color: var(--ao-text-muted);
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  white-space: nowrap;
  transition:
    color 0.15s ease,
    background-color 0.15s ease,
    border-color 0.15s ease;
}
.sidebar-col-btn:hover {
  color: var(--ao-text);
  background: var(--ao-hover);
}
.sidebar-col-btn.active {
  color: var(--el-color-primary);
  background: color-mix(in srgb, var(--el-color-primary) 12%, transparent);
  border-color: color-mix(in srgb, var(--el-color-primary) 30%, transparent);
}
.sidebar-top-right {
  display: inline-flex;
  align-items: center;
  justify-content: flex-end;
  gap: 4px;
  flex: 1 1 0;
  min-width: 0;
  overflow: hidden;
}
.sidebar-icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  border-radius: 6px;
  border: 1px solid var(--ao-border);
  background: var(--ao-surface-2);
  color: var(--ao-text-muted);
  font-size: 14px;
  cursor: pointer;
  flex-shrink: 0;
  transition:
    color 0.15s ease,
    background-color 0.15s ease,
    border-color 0.15s ease;
}
.sidebar-icon-btn:hover {
  color: var(--ao-text);
  border-color: var(--ao-text-muted);
}
.sidebar-icon-btn.active {
  color: var(--el-color-primary);
  background: color-mix(in srgb, var(--el-color-primary) 12%, transparent);
  border-color: color-mix(in srgb, var(--el-color-primary) 40%, transparent);
}
.sidebar-env-pill {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex: 0 1 100%;
  min-width: 0;
  max-width: 125px;
  height: 26px;
  padding: 0 7px;
  overflow: hidden;
  border-radius: 6px;
  border: 1px solid var(--ao-border);
  background: var(--ao-surface-2);
  color: var(--ao-text);
  font-size: 11.5px;
  font-weight: 500;
  cursor: pointer;
  transition: border-color 0.15s ease;
}
.sidebar-env-pill:hover {
  border-color: var(--el-color-primary);
}
.sidebar-env-name {
  flex: 1 1 0;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.sidebar-env-caret {
  font-size: 11px;
  opacity: 0.7;
  flex-shrink: 0;
  transition:
    transform 220ms cubic-bezier(0.22, 1, 0.36, 1),
    opacity 150ms ease,
    color 150ms ease;
}
.sidebar-env-pill.is-open {
  border-color: var(--el-color-primary);
}
.sidebar-env-pill.is-open .sidebar-env-caret {
  transform: rotate(180deg);
  opacity: 1;
  color: var(--el-color-primary);
}
.sidebar-pane-body {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.sidebar-skeleton-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 10px 6px;
}
.sidebar-skeleton-row {
  display: flex;
  align-items: center;
  gap: 8px;
}
.sk-dot {
  width: 14px;
  height: 14px;
  border-radius: 4px;
  background: var(--ao-surface-2);
  flex-shrink: 0;
  animation: skPulse 1.4s ease-in-out infinite;
}
.sk-bar {
  height: 12px;
  border-radius: 4px;
  background: var(--ao-surface-2);
  animation: skPulse 1.4s ease-in-out infinite;
}
@keyframes skPulse {
  0%, 100% { opacity: 0.45; }
  50% { opacity: 0.9; }
}
.sidebar-signin-wrap {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 12px 6px;
}
.sidebar-signin-card {
  width: 100%;
  padding: 18px 14px;
  border-radius: 10px;
  border: 1px solid var(--ao-border);
  background: var(--ao-surface-2);
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  gap: 10px;
}
.sidebar-signin-icon {
  width: 38px;
  height: 38px;
  border-radius: 10px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 18px;
  color: var(--el-color-primary);
  background: color-mix(in srgb, var(--el-color-primary) 12%, transparent);
  border: 1px solid color-mix(in srgb, var(--el-color-primary) 28%, transparent);
}
.sidebar-signin-title {
  font-size: 13.5px;
  font-weight: 700;
  color: var(--ao-text);
}
.sidebar-signin-desc {
  font-size: 12px;
  line-height: 1.45;
  color: var(--ao-text-muted);
}
.switcher-pop {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.switcher-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
  max-height: 220px;
  overflow-y: auto;
}
.switcher-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  width: 100%;
  padding: 7px 8px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--ao-text);
  font-size: 12.5px;
  cursor: pointer;
  text-align: left;
  transition: background-color 0.14s ease;
}
.switcher-item:hover {
  background: var(--ao-hover);
}
.switcher-item.active {
  background: color-mix(in srgb, var(--ao-accent) 11%, transparent);
  font-weight: 600;
}
.switcher-item-left {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
  flex: 1;
}
.switcher-item-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.switcher-item-right {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}
.select-opt-count {
  font-size: 11px;
  color: var(--ao-text-muted);
}
.switcher-check {
  color: var(--ao-accent);
  font-size: 13px;
}
.switcher-footer-stack {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding-top: 6px;
  border-top: 1px solid var(--ao-border);
}
.switcher-footer {
  display: flex;
  align-items: center;
  gap: 6px;
}
.env-status-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--ao-text-muted);
  opacity: 0.45;
  flex-shrink: 0;
}
.env-status-dot.active {
  background: #10b981;
  opacity: 1;
  box-shadow: 0 0 8px rgba(16, 185, 129, 0.55);
}
.sidebar-tree-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}
.sidebar-pos-right .sidebar {
  border-right: none;
  border-left: 1px solid var(--ao-border);
}
.sidebar-pos-top .sidebar {
  border-right: none;
  border-bottom: 1px solid var(--ao-border);
}
.sidebar-pos-bottom .sidebar {
  border-right: none;
  border-top: 1px solid var(--ao-border);
}
.sidebar-resizer {
  position: relative;
  z-index: 20;
  width: 6px;
  margin-left: -3px;
  margin-right: -3px;
  cursor: col-resize;
  background: transparent;
  transition: background 0.15s;
  flex-shrink: 0;
}
.sidebar-resizer.is-horizontal {
  width: 100%;
  height: 6px;
  margin: -3px 0;
  cursor: row-resize;
}
.sidebar-resizer:hover {
  background: var(--ao-accent);
}
.sidebar-toolbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 8px;
}
.tree-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 4px;
  width: 100%;
  min-width: 0;
  padding-right: 4px;
}
.tree-row.is-active-node .tree-text {
  color: var(--el-color-primary);
  font-weight: 600;
}
:deep(.el-tree-node__content) {
  height: 32px;
  border-radius: 8px;
  margin: 2px 0;
  transition:
    background-color 0.14s ease,
    box-shadow 0.14s ease;
}
:deep(.el-tree-node.is-current > .el-tree-node__content) {
  background-color: color-mix(
    in srgb,
    var(--el-color-primary) 13%,
    transparent
  );
  box-shadow: inset 2.5px 0 0 var(--ao-accent);
  border-radius: 8px;
}
.tree-label {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: 1;
  min-width: 0;
  overflow: hidden;
}
.tree-label :deep(.method-badge) {
  flex-shrink: 0;
  min-width: 42px;
  text-align: center;
}
.tree-actions {
  display: none;
  align-items: center;
  flex-shrink: 0;
  gap: 2px;
}
:deep(.el-tree-node__content:hover) .tree-actions,
:deep(.el-tree-node__content:focus-within) .tree-actions,
.tree-row:hover .tree-actions,
.tree-actions.is-menu-open {
  display: flex;
}
.tree-actions :deep(.el-button + .el-button) {
  margin-left: 0;
}
.tree-text {
  flex: 1;
  min-width: 0;
  font-size: 13px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.history-list {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding-right: 2px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.history-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 9px;
  border-radius: 6px;
  cursor: pointer;
  border: 1px solid var(--ao-border);
  background: var(--ao-surface-elevated);
  transition: background 0.15s;
}
.history-item:hover {
  background: var(--ao-hover);
}
.history-url {
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.sidebar-sections {
  margin-top: auto;
  padding-top: 6px;
  flex-shrink: 0;
  border-top: 1px solid var(--ao-border);
  --el-collapse-header-height: 28px;
  --el-collapse-border-color: transparent;
}
.sidebar-sections :deep(.el-collapse) {
  border-top: none;
  border-bottom: none;
}
.sidebar-sections :deep(.el-collapse-item__header) {
  height: 28px;
  min-height: 28px;
  line-height: 28px;
  padding: 0 6px;
  border-radius: 7px;
  font-size: 10.5px;
  font-weight: 700;
  letter-spacing: 0.05em;
  background: transparent;
  color: var(--ao-text-muted);
  transition:
    background-color 0.14s ease,
    color 0.14s ease;
}
.sidebar-sections :deep(.el-collapse-item__header:hover) {
  background: var(--ao-hover);
  color: var(--ao-text);
}
.sidebar-sections :deep(.el-collapse-item__arrow) {
  font-size: 10px;
}
.sidebar-sections :deep(.el-collapse-item__wrap) {
  background: transparent;
}
.sidebar-sections :deep(.el-collapse-item__content) {
  padding-bottom: 6px;
  font-size: 11px;
}
.sidebar-section-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.sidebar-section-item {
  display: flex;
  justify-content: space-between;
  align-items: center;
  width: 100%;
  padding: 5px 8px;
  border: 1px solid transparent;
  border-radius: 6px;
  background: transparent;
  color: var(--ao-text);
  font-size: 12px;
  cursor: pointer;
  text-align: left;
}
.sidebar-section-item:hover {
  background: var(--ao-surface-2);
}
.sidebar-section-item.active {
  border-color: var(--el-color-primary);
  background: var(--ao-surface-2);
}
.sidebar-item-meta {
  font-size: 11px;
  opacity: 0.65;
}
@media (max-width: 900px) {
  .desktop-sidebar {
    display: none;
  }
}
</style>

<style>
.tree-node-dropdown-menu {
  padding: 6px !important;
  min-width: 224px;
  max-height: min(82vh, 620px);
  overflow-y: auto !important;
}
.tree-node-dropdown-menu .el-dropdown-menu__item {
  border-radius: 7px;
  padding: 6px 10px !important;
  font-size: 12.5px;
  line-height: 1.4;
  transition:
    background-color 0.12s ease,
    color 0.12s ease;
}
.tree-node-dropdown-menu .el-dropdown-menu__item:hover,
.tree-node-dropdown-menu .el-dropdown-menu__item:focus {
  background-color: var(--ao-hover) !important;
  color: var(--ao-text) !important;
}
.tree-node-dropdown-menu .el-dropdown-menu__item--divided {
  margin-top: 4px;
  padding-top: 8px !important;
}
.add-req-submenu-wrap {
  position: relative;
}
.add-req-trigger {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 6px 10px;
  border-radius: 7px;
  font-size: 12.5px;
  color: var(--el-text-color-regular);
  cursor: pointer;
  transition:
    background-color 0.12s ease,
    color 0.12s ease;
}
.add-req-trigger:hover {
  background: var(--ao-hover);
  color: var(--ao-text);
}
.add-req-chevron {
  font-size: 12px;
  opacity: 0.7;
  transition:
    transform 200ms cubic-bezier(0.22, 1, 0.36, 1),
    opacity 150ms ease,
    color 150ms ease;
}
.add-req-chevron.is-open {
  transform: rotate(90deg);
  opacity: 1;
  color: var(--el-color-primary);
}
.add-req-inline-list {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 3px;
  padding: 4px 6px 6px 10px;
  border-left: 2px solid var(--ao-border);
  margin: 4px 4px 6px 10px;
}
.add-req-inline-list .el-dropdown-menu__item {
  padding: 5px 7px !important;
}
.add-req-opt {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
}
.proto-pill {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 34px;
  padding: 1px 5px;
  border-radius: 4px;
  font-size: 10px;
  font-weight: 700;
}
.proto-pill.proto-http {
  color: #38bdf8;
  background: rgba(56, 189, 248, 0.14);
}
.proto-pill.proto-gql {
  color: #ec4899;
  background: rgba(236, 72, 153, 0.14);
}
.proto-pill.proto-grpc {
  color: #60a5fa;
  background: rgba(96, 165, 250, 0.14);
}
.proto-pill.proto-ws {
  color: #fb923c;
  background: rgba(251, 146, 60, 0.14);
}
.proto-pill.proto-sio {
  color: #facc15;
  background: rgba(250, 204, 21, 0.14);
}
.proto-pill.proto-mqtt {
  color: #c084fc;
  background: rgba(192, 132, 252, 0.14);
}
.proto-pill.proto-sse {
  color: #34d399;
  background: rgba(52, 211, 153, 0.14);
}
</style>
