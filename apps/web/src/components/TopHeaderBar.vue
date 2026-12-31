<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from "vue";
import {
  ArrowDown,
  Bell,
  Check,
  Delete,
  Download,
  Edit,
  FolderOpened,
  Menu,
  Moon,
  Search,
  Setting,
  Sunny,
} from "@element-plus/icons-vue";
import { ElMessage, ElMessageBox } from "element-plus";
import { resolveImageProxyUrl } from "../services/proxyService";
import { useConsoleStore } from "../stores/console";
import { useSettingsStore } from "../stores/settings";
import { useWorkspaceStore } from "../stores/workspace";
import { modKeyLabel } from "../utils/platform";
import type { ClientProtocol, NotificationTab } from "../types/app";

defineProps<{
  protocol: ClientProtocol;
}>();

const emit = defineEmits<{
  (e: "update:protocol", val: ClientProtocol): void;
  (e: "open-mobile-sidebar"): void;
  (e: "open-search"): void;
  (e: "open-download-app"): void;
  (e: "open-env-dialog", envId?: string): void;
  (e: "open-settings", tab: "layout" | "profile"): void;
  (e: "open-overview"): void;
  (e: "open-team"): void;
  (e: "open-set-password"): void;
  (e: "open-variables"): void;
  (e: "open-console"): void;
  (e: "open-auth"): void;
}>();

const ws = useWorkspaceStore();
const settings = useSettingsStore();
const consoleStore = useConsoleStore();

const quickNewWorkspaceName = ref("");
const wsPopoverOpen = ref(false);
const wsFilter = ref("");

const activeWorkspaceName = computed(
  () =>
    ws.workspaces.find((w) => w.id === ws.activeWorkspaceId)?.name ??
    "Workspace",
);

const filteredWorkspaces = computed(() => {
  const q = wsFilter.value.trim().toLowerCase();
  if (!q) return ws.workspaces;
  return ws.workspaces.filter((w) => w.name.toLowerCase().includes(q));
});

function selectWorkspace(id: string) {
  ws.activeWorkspaceId = id;
  ws.loadWorkspaceData(id);
  wsPopoverOpen.value = false;
}
const desktopBridge = (
  window as unknown as {
    apiOpenDesktop?: {
      isDesktop?: boolean;
      getAppVersion?: () => Promise<string>;
      windowMinimize?: () => Promise<void>;
      windowToggleMaximize?: () => Promise<boolean>;
      windowClose?: () => Promise<void>;
      windowIsMaximized?: () => Promise<boolean>;
      windowStartDragging?: () => Promise<void>;
      windowSnap?: (x: number, y: number, w: number, h: number) => Promise<void>;
      hasNativeWindowControls?: boolean;
      setTitleBarTheme?: (theme: 'light' | 'dark') => Promise<void>;
    };
  }
).apiOpenDesktop;
const isDesktopApp = Boolean(desktopBridge?.isDesktop);
const hasNativeWindowControls = Boolean(desktopBridge?.hasNativeWindowControls);
const isWideScreen = computed(() =>
  typeof window === 'undefined' ? true : window.screen.availWidth >= 1280,
);

watch(
  () => settings.effectiveTheme,
  (theme: 'light' | 'dark') => {
    desktopBridge?.setTitleBarTheme?.(theme)?.catch(() => undefined);
  },
  { immediate: true },
);
const desktopAppVersion = ref("1.2.0");
const isWindowMaximized = ref(false);
const snapMenuVisible = ref(false);
const maxWrapRef = ref<HTMLElement | null>(null);
const snapPopoverPos = ref({ top: 44, right: 44 });
let snapHideTimer: ReturnType<typeof setTimeout> | null = null;
let snapOpenTimer: ReturnType<typeof setTimeout> | null = null;

function cancelSnapTimers() {
  if (snapHideTimer) {
    clearTimeout(snapHideTimer);
    snapHideTimer = null;
  }
  if (snapOpenTimer) {
    clearTimeout(snapOpenTimer);
    snapOpenTimer = null;
  }
}

function scheduleOpenSnapMenu() {
  if (snapHideTimer) {
    clearTimeout(snapHideTimer);
    snapHideTimer = null;
  }
  if (snapMenuVisible.value || snapOpenTimer) return;
  snapOpenTimer = setTimeout(() => {
    snapOpenTimer = null;
    if (maxWrapRef.value) {
      const rect = maxWrapRef.value.getBoundingClientRect();
      snapPopoverPos.value = {
        top: Math.round(rect.bottom + 6),
        right: Math.max(8, Math.round(window.innerWidth - rect.right - 26)),
      };
    }
    snapMenuVisible.value = true;
  }, 450);
}

function keepSnapMenuOpen() {
  if (snapHideTimer) {
    clearTimeout(snapHideTimer);
    snapHideTimer = null;
  }
}

function scheduleCloseSnapMenu() {
  if (snapOpenTimer) {
    clearTimeout(snapOpenTimer);
    snapOpenTimer = null;
  }
  if (snapHideTimer) clearTimeout(snapHideTimer);
  snapHideTimer = setTimeout(() => {
    snapMenuVisible.value = false;
  }, 180);
}

async function applyWindowSnap(x: number, y: number, w: number, h: number) {
  cancelSnapTimers();
  snapMenuVisible.value = false;
  await desktopBridge?.windowSnap?.(x, y, w, h).catch(() => undefined);
  isWindowMaximized.value = false;
}

async function syncWindowMaximized() {
  if (!isDesktopApp || !desktopBridge?.windowIsMaximized) return;
  try {
    isWindowMaximized.value = await desktopBridge.windowIsMaximized();
  } catch {
    // ignore
  }
}

function handleWindowMinimize() {
  desktopBridge?.windowMinimize?.();
}

async function handleWindowToggleMaximize() {
  if (!desktopBridge?.windowToggleMaximize) return;
  const max = await desktopBridge.windowToggleMaximize();
  if (typeof max === "boolean") {
    isWindowMaximized.value = max;
  } else {
    void syncWindowMaximized();
  }
}

function handleWindowClose() {
  desktopBridge?.windowClose?.();
}

function isInteractiveTarget(target: HTMLElement | null): boolean {
  if (!target) return true;
  return Boolean(
    target.closest(
      "button, input, select, a, .el-select, .el-dropdown, .protocol-segmented, .top-search-bar, .user-btn, .window-controls, .desktop-version-dot",
    ),
  );
}

function onTopBarMouseDown(e: MouseEvent) {
  if (!isDesktopApp || e.button !== 0) return;
  const target = e.target as HTMLElement | null;
  if (isInteractiveTarget(target)) return;
  // Drag window when pressing empty header space
  if (target === e.currentTarget) {
    desktopBridge?.windowStartDragging?.();
  }
}

function onTopBarDblClick(e: MouseEvent) {
  if (!isDesktopApp) return;
  const target = e.target as HTMLElement | null;
  if (isInteractiveTarget(target)) return;
  void handleWindowToggleMaximize();
}

onMounted(() => {
  if (isDesktopApp && desktopBridge?.getAppVersion) {
    desktopBridge
      .getAppVersion()
      .then((v) => {
        if (v) desktopAppVersion.value = v;
      })
      .catch(() => {});
  }
  void syncWindowMaximized();
  if (isDesktopApp) {
    window.addEventListener("resize", syncWindowMaximized);
  }
});

type TopSectionKey = "brand" | "search" | "actions";
const TOP_SECTION_KEY = "api-open:topbar-section-order";
const DEFAULT_TOP_SECTIONS: TopSectionKey[] = ["brand", "search", "actions"];

function loadTopSectionOrder(): TopSectionKey[] {
  try {
    const raw = localStorage.getItem(TOP_SECTION_KEY);
    if (!raw) return [...DEFAULT_TOP_SECTIONS];
    const parsed = JSON.parse(raw) as string[];
    const valid = DEFAULT_TOP_SECTIONS.every((k) => parsed.includes(k));
    return valid && parsed.length === 3
      ? (parsed as TopSectionKey[])
      : [...DEFAULT_TOP_SECTIONS];
  } catch {
    return [...DEFAULT_TOP_SECTIONS];
  }
}

const topSectionOrder = ref<TopSectionKey[]>(loadTopSectionOrder());
const draggedSection = ref<TopSectionKey | null>(null);
let lastSectionSwapAt = 0;

async function swapSectionsWithFlip(fromKey: TopSectionKey, toKey: TopSectionKey) {
  const beforeLeft = new Map<string, number>();
  document.querySelectorAll<HTMLElement>('[data-top-section]').forEach((node) => {
    const k = node.dataset.topSection;
    if (k) beforeLeft.set(k, node.getBoundingClientRect().left);
  });

  const next = [...topSectionOrder.value];
  const fromIdx = next.indexOf(fromKey);
  const toIdx = next.indexOf(toKey);
  if (fromIdx === -1 || toIdx === -1) return;
  const [moved] = next.splice(fromIdx, 1);
  next.splice(toIdx, 0, moved);
  topSectionOrder.value = next;
  try {
    localStorage.setItem(TOP_SECTION_KEY, JSON.stringify(next));
  } catch {
    // ignore storage errors
  }

  await nextTick();
  document.querySelectorAll<HTMLElement>('[data-top-section]').forEach((node) => {
    const k = node.dataset.topSection;
    if (!k) return;
    const prev = beforeLeft.get(k);
    if (prev === undefined) return;
    const dx = prev - node.getBoundingClientRect().left;
    if (Math.abs(dx) < 1) return;
    node.style.transition = 'none';
    node.style.transform = `translateX(${dx}px)`;
    void node.offsetWidth;
    requestAnimationFrame(() => {
      node.style.transition = 'transform 220ms cubic-bezier(0.22, 1, 0.36, 1)';
      node.style.transform = '';
    });
  });
}

function onSectionPointerDown(e: MouseEvent, key: TopSectionKey) {
  if (e.button !== 0) return;
  const target = e.target as HTMLElement | null;
  if (target?.closest('button, input, select, a, .el-select, .el-dropdown')) return;

  const startX = e.clientX;
  let active = false;

  const onMove = (ev: MouseEvent) => {
    if (!active && Math.abs(ev.clientX - startX) < 8) return;
    if (!active) {
      active = true;
      draggedSection.value = key;
      document.body.style.userSelect = 'none';
      document.body.style.cursor = 'grabbing';
    }
    const el = document.elementFromPoint(ev.clientX, ev.clientY)?.closest<HTMLElement>('[data-top-section]');
    const hoverKey = el?.dataset.topSection as TopSectionKey | undefined;
    if (hoverKey && hoverKey !== key) {
      const now = Date.now();
      if (now - lastSectionSwapAt < 150) return;
      lastSectionSwapAt = now;
      void swapSectionsWithFlip(key, hoverKey);
    }
  };

  const onUp = () => {
    if (active) {
      draggedSection.value = null;
      document.body.style.userSelect = '';
      document.body.style.cursor = '';
    }
    window.removeEventListener('mousemove', onMove);
    window.removeEventListener('mouseup', onUp);
  };

  window.addEventListener('mousemove', onMove);
  window.addEventListener('mouseup', onUp);
}
const notifTab = ref<NotificationTab>("all");
const NOTIF_SEEN_KEY = "api-open:notif-last-seen-id";
const lastSeenNotifId = ref(localStorage.getItem(NOTIF_SEEN_KEY) || "");

const unreadNotifCount = computed(() => {
  const logs = consoleStore.logs;
  if (!logs.length) return 0;
  if (!lastSeenNotifId.value) return logs.length;
  const idx = logs.findIndex((entry) => entry.id === lastSeenNotifId.value);
  return idx === -1 ? logs.length : idx;
});

function markNotificationsRead() {
  const latestId = consoleStore.logs[0]?.id || "";
  if (!latestId) return;
  lastSeenNotifId.value = latestId;
  try {
    localStorage.setItem(NOTIF_SEEN_KEY, latestId);
  } catch {
    // ignore storage errors
  }
}

const userAvatarSrc = computed(() =>
  resolveImageProxyUrl(
    ws.profile?.avatarUrl ||
      (ws.user?.user_metadata?.avatar_url as string | undefined) ||
      (ws.user?.user_metadata?.picture as string | undefined),
  ),
);

const filteredNotifications = computed(() => {
  if (notifTab.value === "all") return consoleStore.logs.slice(0, 20);
  return consoleStore.logs
    .filter((entry) => entry.type === notifTab.value)
    .slice(0, 20);
});

async function handleQuickCreateWorkspace() {
  if (!quickNewWorkspaceName.value.trim()) return;
  try {
    await ws.createTeamWorkspace(quickNewWorkspaceName.value.trim());
    quickNewWorkspaceName.value = "";
    ElMessage.success("Workspace created");
  } catch (err) {
    ElMessage.error(
      err instanceof Error ? err.message : "Failed to create workspace",
    );
  }
}

async function handleDeleteWorkspaceOption(id: string, name: string) {
  try {
    await ElMessageBox.confirm(
      `Delete workspace "${name}" and all its collections, environments, and history?`,
      "Delete Workspace",
      {
        type: "warning",
        confirmButtonText: "Delete",
        cancelButtonText: "Cancel",
      },
    );
    await ws.deleteWorkspace(id);
    ElMessage.success(`Workspace "${name}" deleted`);
  } catch (err) {
    if (err !== "cancel" && err !== "close") {
      ElMessage.error(
        err instanceof Error ? err.message : "Failed to delete workspace",
      );
    }
  }
}
</script>

<template>
  <el-header
    height="auto"
    class="top-bar"
    :class="{
      'is-desktop-frameless': isDesktopApp,
      'has-native-controls': hasNativeWindowControls,
    }"
    @mousedown="onTopBarMouseDown"
    @dblclick="onTopBarDblClick"
  >
    <div
      class="top-left top-bar-draggable"
      data-top-section="brand"
      :class="{ 'is-dragging': draggedSection === 'brand' }"
      :style="{ order: topSectionOrder.indexOf('brand') }"
      @mousedown="onSectionPointerDown($event, 'brand')"
    >
      <el-button
        class="mobile-menu-btn"
        :icon="Menu"
        circle
        size="small"
        @click="emit('open-mobile-sidebar')"
      />
      <div class="brand">
        <img
          :src="
            settings.effectiveTheme === 'dark'
              ? './API-OPEN-FULL.png'
              : './API-OPEN-FULL-HITAM.png'
          "
          alt="Api-Open"
          class="brand-full-logo"
        />
      </div>
      <div class="protocol-segmented" role="tablist" aria-label="Protocol">
        <el-tooltip content="HTTP / REST & GraphQL" placement="bottom">
          <button
            type="button"
            class="proto-seg-btn proto-text-http"
            :class="{ active: protocol === 'http' || protocol === 'graphql' }"
            @click="emit('update:protocol', 'http')"
          >
            <span>HTTP</span>
          </button>
        </el-tooltip>
        <el-tooltip content="WebSocket / gRPC / MQTT" placement="bottom">
          <button
            type="button"
            class="proto-seg-btn proto-text-ws"
            :class="{ active: protocol === 'ws' }"
            @click="emit('update:protocol', 'ws')"
          >
            <span>WS</span>
          </button>
        </el-tooltip>
        <el-tooltip content="Server-Sent Events (SSE)" placement="bottom">
          <button
            type="button"
            class="proto-seg-btn proto-text-sse"
            :class="{ active: protocol === 'sse' }"
            @click="emit('update:protocol', 'sse')"
          >
            <span>SSE</span>
          </button>
        </el-tooltip>
      </div>
    </div>

    <div
      class="top-search-group top-bar-draggable"
      data-top-section="search"
      :class="{ 'is-dragging': draggedSection === 'search' }"
      :style="{ order: topSectionOrder.indexOf('search') }"
      @mousedown="onSectionPointerDown($event, 'search')"
    >
      <button
        type="button"
        class="top-search-bar"
        :title="`Search API (${modKeyLabel}+K)`"
        @click="emit('open-search')"
      >
        <el-icon><Search /></el-icon>
        <span class="top-search-placeholder">Search API...</span>
        <kbd class="kbd-key">{{ modKeyLabel }}+K</kbd>
      </button>
      <el-button
        v-if="!isDesktopApp"
        size="small"
        circle
        :icon="Download"
        title="Download / Install Desktop App"
        @click="emit('open-download-app')"
      />
      <el-tooltip
        v-else
        :content="`Api-Open Desktop v${desktopAppVersion}`"
        placement="bottom"
      >
        <span
          class="desktop-version-dot"
          :aria-label="`Api-Open Desktop v${desktopAppVersion}`"
        >
          v{{ desktopAppVersion }}
        </span>
      </el-tooltip>
    </div>

    <div
      class="top-actions top-bar-draggable"
      data-top-section="actions"
      :class="{ 'is-dragging': draggedSection === 'actions' }"
      :style="{ order: topSectionOrder.indexOf('actions') }"
      @mousedown="onSectionPointerDown($event, 'actions')"
    >
      <template v-if="ws.isAuthenticated">
        <el-popover
          v-model:visible="wsPopoverOpen"
          placement="bottom-end"
          :width="270"
          trigger="click"
          popper-class="top-switcher-popover"
        >
          <template #reference>
            <button
              type="button"
              class="top-pill-switcher"
              :class="{ 'is-open': wsPopoverOpen }"
              title="Switch Workspace"
            >
              <el-icon class="top-select-icon"><FolderOpened /></el-icon>
              <span class="top-pill-text">{{ activeWorkspaceName }}</span>
              <el-icon class="top-pill-caret"><ArrowDown /></el-icon>
            </button>
          </template>
          <div class="switcher-pop">
            <el-input
              v-model="wsFilter"
              size="small"
              clearable
              :prefix-icon="Search"
              placeholder="Find workspace..."
              class="switcher-search"
            />
            <div class="switcher-list">
              <button
                v-for="w in filteredWorkspaces"
                :key="w.id"
                type="button"
                class="switcher-item"
                :class="{ active: ws.activeWorkspaceId === w.id }"
                @click="selectWorkspace(w.id)"
              >
                <span class="switcher-item-left">
                  <el-icon
                    v-if="ws.activeWorkspaceId === w.id"
                    class="switcher-check"
                    ><Check
                  /></el-icon>
                  <el-icon v-else style="opacity: 0.55"
                    ><FolderOpened
                  /></el-icon>
                  <span class="switcher-item-name">{{ w.name }}</span>
                </span>
                <span class="switcher-item-right">
                  <el-tag
                    size="small"
                    :type="w.type === 'TEAM' ? 'warning' : 'info'"
                    effect="plain"
                  >
                    {{ w.type }}
                  </el-tag>
                  <el-button
                    v-if="w.role === 'OWNER'"
                    :icon="Delete"
                    link
                    type="danger"
                    size="small"
                    title="Delete Workspace"
                    @click.stop="handleDeleteWorkspaceOption(w.id, w.name)"
                  />
                </span>
              </button>
            </div>
            <div class="switcher-footer">
              <el-input
                v-model="quickNewWorkspaceName"
                size="small"
                placeholder="New workspace..."
                @keyup.enter="handleQuickCreateWorkspace"
              />
              <el-button
                size="small"
                type="primary"
                @click="handleQuickCreateWorkspace"
              >
                Add
              </el-button>
            </div>
          </div>
        </el-popover>
      </template>

      <el-button
        size="small"
        circle
        :icon="settings.effectiveTheme === 'dark' ? Sunny : Moon"
        title="Toggle Dark / Light Mode"
        @click="settings.toggleTheme"
      />
      <el-popover
        placement="bottom-end"
        :width="340"
        trigger="click"
        @show="markNotificationsRead"
      >
        <template #reference>
          <el-badge
            :value="unreadNotifCount"
            :hidden="unreadNotifCount <= 0"
            :max="99"
          >
            <el-button
              size="small"
              circle
              :icon="Bell"
              title="Notifications & Activity"
            />
          </el-badge>
        </template>
        <div class="notif-header">
          <span style="font-weight: 600">Notifications</span>
          <el-button
            v-if="consoleStore.logs.length"
            size="small"
            link
            type="danger"
            @click="consoleStore.clearLogs"
          >
            Clear
          </el-button>
        </div>
        <el-radio-group
          v-model="notifTab"
          size="small"
          style="margin-bottom: 10px"
        >
          <el-radio-button value="all">All</el-radio-button>
          <el-radio-button value="activity">Activity</el-radio-button>
          <el-radio-button value="error">Errors</el-radio-button>
        </el-radio-group>
        <div v-if="filteredNotifications.length" class="notif-list">
          <div
            v-for="item in filteredNotifications"
            :key="item.id"
            class="notif-item"
          >
            <div
              style="display: flex; justify-content: space-between; gap: 6px"
            >
              <el-tag
                size="small"
                :type="
                  item.type === 'error'
                    ? 'danger'
                    : item.type === 'http'
                      ? 'success'
                      : 'info'
                "
              >
                {{ item.type.toUpperCase() }}
              </el-tag>
              <span style="font-size: 11px; opacity: 0.6">
                {{ item.timestamp.slice(11, 19) }}
              </span>
            </div>
            <div class="notif-msg">{{ item.message }}</div>
          </div>
        </div>
        <el-empty v-else description="No notifications" :image-size="42" />
      </el-popover>

      <el-dropdown trigger="click">
        <el-button size="small" circle :icon="Setting" title="Settings" />
        <template #dropdown>
          <el-dropdown-menu>
            <el-dropdown-item @click="emit('open-settings', 'layout')">
              App settings
            </el-dropdown-item>
            <el-dropdown-item
              v-if="ws.isAuthenticated"
              @click="emit('open-team')"
            >
              Team settings
            </el-dropdown-item>
          </el-dropdown-menu>
        </template>
      </el-dropdown>

      <template v-if="ws.isAuthenticated">
        <el-dropdown trigger="click">
          <button type="button" class="user-btn">
            <el-avatar :size="22" :src="userAvatarSrc" class="user-avatar">
              {{
                (ws.profile?.name || ws.user?.email || "U")
                  .slice(0, 1)
                  .toUpperCase()
              }}
            </el-avatar>
            <span class="user-name-text">
              {{ ws.profile?.name || ws.user?.email }}
            </span>
            <el-icon class="user-caret"><ArrowDown /></el-icon>
          </button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item disabled>
                <div style="line-height: 1.3">
                  <div style="font-weight: 600">
                    {{ ws.profile?.name || "User" }}
                  </div>
                  <div style="font-size: 11px; opacity: 0.7">
                    {{ ws.user?.email }}
                  </div>
                </div>
              </el-dropdown-item>
              <el-dropdown-item
                divided
                @click="emit('open-settings', 'profile')"
              >
                Profile &amp; Settings
              </el-dropdown-item>
              <el-dropdown-item @click="emit('open-set-password')">
                Set / Change Password
              </el-dropdown-item>
              <el-dropdown-item divided @click="ws.signOut()">
                Sign Out
              </el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </template>

      <template v-else>
        <el-button type="primary" size="small" @click="emit('open-auth')">
          Sign In
        </el-button>
      </template>

      <div v-if="isDesktopApp" class="window-controls" aria-label="Window controls">
        <button
          type="button"
          class="win-ctrl-btn"
          title="Minimize"
          aria-label="Minimize"
          @click="handleWindowMinimize"
        >
          <svg width="11" height="11" viewBox="0 0 12 12" fill="none">
            <path d="M2 6h8" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" />
          </svg>
        </button>
        <div
          ref="maxWrapRef"
          class="win-max-wrap"
          @mouseenter="scheduleOpenSnapMenu"
          @mouseleave="scheduleCloseSnapMenu"
        >
          <button
            type="button"
            class="win-ctrl-btn"
            :title="isWindowMaximized ? 'Restore' : 'Maximize (Hover for Snap Layouts)'"
            :aria-label="isWindowMaximized ? 'Restore' : 'Maximize'"
            @click="cancelSnapTimers(); snapMenuVisible = false; handleWindowToggleMaximize()"
          >
            <svg v-if="!isWindowMaximized" width="11" height="11" viewBox="0 0 12 12" fill="none">
              <rect x="2.2" y="2.2" width="7.6" height="7.6" rx="1" stroke="currentColor" stroke-width="1.2" />
            </svg>
            <svg v-else width="11" height="11" viewBox="0 0 12 12" fill="none">
              <path d="M3.5 4V2.5h6v6H8M2.5 4h6v6h-6V4z" stroke="currentColor" stroke-width="1.15" stroke-linejoin="round" />
            </svg>
          </button>
          <Teleport to="body">
            <div
              v-if="snapMenuVisible"
              class="win-snap-popover"
              :style="{ top: `${snapPopoverPos.top}px`, right: `${snapPopoverPos.right}px` }"
              @mouseenter="keepSnapMenuOpen"
              @mouseleave="scheduleCloseSnapMenu"
              @mousedown.stop
            >
              <div class="snap-group" title="50% / 50%">
                <button type="button" class="snap-zone" style="grid-column:1;grid-row:1/span 2" title="Left Half" @click="applyWindowSnap(0, 0, 0.5, 1)" />
                <button type="button" class="snap-zone" style="grid-column:2;grid-row:1/span 2" title="Right Half" @click="applyWindowSnap(0.5, 0, 0.5, 1)" />
              </div>
              <div v-if="isWideScreen" class="snap-group" title="66% / 34%">
                <button type="button" class="snap-zone" style="grid-column:1/span 2;grid-row:1/span 2" title="Left 2/3" @click="applyWindowSnap(0, 0, 0.667, 1)" />
                <button type="button" class="snap-zone" style="grid-column:3;grid-row:1/span 2" title="Right 1/3" @click="applyWindowSnap(0.667, 0, 0.333, 1)" />
              </div>
              <div class="snap-group" title="Left Half + 2 Right Quarters">
                <button type="button" class="snap-zone" style="grid-column:1;grid-row:1/span 2" title="Left Half" @click="applyWindowSnap(0, 0, 0.5, 1)" />
                <button type="button" class="snap-zone" style="grid-column:2;grid-row:1" title="Top Right" @click="applyWindowSnap(0.5, 0, 0.5, 0.5)" />
                <button type="button" class="snap-zone" style="grid-column:2;grid-row:2" title="Bottom Right" @click="applyWindowSnap(0.5, 0.5, 0.5, 0.5)" />
              </div>
              <div class="snap-group" title="4 Quarters">
                <button type="button" class="snap-zone" style="grid-column:1;grid-row:1" title="Top Left" @click="applyWindowSnap(0, 0, 0.5, 0.5)" />
                <button type="button" class="snap-zone" style="grid-column:2;grid-row:1" title="Top Right" @click="applyWindowSnap(0.5, 0, 0.5, 0.5)" />
                <button type="button" class="snap-zone" style="grid-column:1;grid-row:2" title="Bottom Left" @click="applyWindowSnap(0, 0.5, 0.5, 0.5)" />
                <button type="button" class="snap-zone" style="grid-column:2;grid-row:2" title="Bottom Right" @click="applyWindowSnap(0.5, 0.5, 0.5, 0.5)" />
              </div>
            </div>
          </Teleport>
        </div>
        <button
          type="button"
          class="win-ctrl-btn win-ctrl-close"
          title="Close"
          aria-label="Close"
          @click="handleWindowClose"
        >
          <svg width="11" height="11" viewBox="0 0 12 12" fill="none">
            <path d="M2.5 2.5l7 7M9.5 2.5l-7 7" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" />
          </svg>
        </button>
      </div>
    </div>
  </el-header>
</template>

<style scoped>
.top-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: nowrap;
  gap: 8px;
  background: color-mix(in srgb, var(--ao-surface) 92%, transparent);
  backdrop-filter: blur(12px);
  -webkit-backdrop-filter: blur(12px);
  border-bottom: 1px solid var(--ao-border);
  padding: 6px 14px;
  min-height: 54px;
}
.top-bar-draggable {
  border-radius: 10px;
  padding: 3px 6px;
  cursor: grab;
  transition: opacity 0.15s ease;
}
.top-bar-draggable:active {
  cursor: grabbing;
}
.top-bar-draggable.is-dragging {
  opacity: 0.5;
}
.top-bar-draggable.is-drag-over {
  box-shadow: inset 0 0 0 1.5px var(--ao-accent);
}
.top-left {
  display: flex;
  align-items: center;
  flex-shrink: 0;
  gap: 10px;
}
.mobile-menu-btn {
  display: none;
}
.brand {
  display: flex;
  align-items: center;
  background: transparent;
  padding: 0;
}
.brand-full-logo {
  width: 140px;
  height: 42px;
  object-fit: contain;
  display: block;
}
.top-actions {
  display: flex;
  align-items: center;
  flex-wrap: nowrap;
  flex-shrink: 0;
  gap: 8px;
}
.top-actions :deep(.el-button.is-circle) {
  width: 30px;
  height: 30px;
  padding: 0;
}
.top-actions :deep(.el-badge) {
  display: inline-flex;
  align-items: center;
}
.top-pill-switcher {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 10px;
  border-radius: 999px;
  border: 1px solid var(--ao-border);
  background: var(--ao-surface-elevated);
  color: var(--ao-text);
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  transition:
    border-color 0.16s ease,
    background-color 0.16s ease;
}
.top-pill-switcher:hover {
  border-color: var(--ao-accent);
  background: var(--ao-hover);
}
.top-pill-text {
  max-width: 170px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.top-pill-caret {
  font-size: 11px;
  opacity: 0.65;
  transition:
    transform 220ms cubic-bezier(0.22, 1, 0.36, 1),
    opacity 150ms ease,
    color 150ms ease;
}
.top-pill-switcher.is-open {
  border-color: var(--el-color-primary);
}
.top-pill-switcher.is-open .top-pill-caret {
  transform: rotate(180deg);
  opacity: 1;
  color: var(--el-color-primary);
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
.top-select-icon {
  font-size: 13px;
  color: var(--ao-text-muted);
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
.top-select-label-text {
  display: inline-block;
  white-space: nowrap;
  font-weight: 500;
}
.select-opt-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  width: 100%;
}
.select-opt-name {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  white-space: nowrap;
}
.proto-dropdown-menu {
  min-width: 260px;
  padding: 6px !important;
}
.proto-opt {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 3px 2px;
}
.proto-opt-text {
  flex: 1;
  min-width: 0;
}
.proto-opt-title {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ao-text);
  line-height: 1.25;
}
.proto-opt-sub {
  font-size: 11px;
  color: var(--ao-text-muted);
  line-height: 1.25;
}
.proto-check {
  color: var(--ao-accent);
  font-size: 14px;
}
.is-selected-proto {
  background: color-mix(in srgb, var(--ao-accent) 10%, transparent) !important;
  border-radius: 8px;
}
.select-opt-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.select-opt-count {
  font-size: 11px;
  opacity: 0.65;
}
.select-footer-stack {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 4px 6px;
}
.select-footer-box {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 2px 4px;
}
.top-search-group {
  display: flex;
  flex-wrap: nowrap;
  align-items: center;
  gap: 8px;
  flex: 1 1 160px;
  min-width: 0;
  max-width: 400px;
  overflow: hidden;
}
.desktop-version-dot {
  flex-shrink: 0;
  width: auto;
  height: 24px;
  padding: 0 9px;
  border-radius: 999px;
  border: 1px solid var(--ao-border);
  background: var(--ao-surface-elevated);
  color: var(--el-color-primary);
  font-size: 11.5px;
  font-weight: 700;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: default;
  user-select: none;
}
.top-search-group > :deep(.el-button.is-circle) {
  flex-shrink: 0;
  width: 30px;
  height: 30px;
  padding: 0;
}
.top-search-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  width: 100%;
  flex: 1;
  height: 30px;
  padding: 0 12px;
  border-radius: 999px;
  border: 1px solid var(--ao-border);
  background: var(--ao-surface-elevated);
  color: var(--ao-text-muted);
  cursor: pointer;
  font-size: 12.5px;
  overflow: hidden;
  transition:
    border-color 0.15s,
    background 0.15s;
}
.top-search-bar:hover {
  border-color: var(--ao-accent);
  background: var(--ao-hover);
}
.top-search-placeholder {
  flex: 1;
  text-align: left;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.kbd-key {
  font-family: Consolas, Monaco, monospace;
  font-size: 11.5px;
  padding: 2px 6px;
  border-radius: 4px;
  border: 1px solid var(--ao-border);
  background: var(--ao-surface-elevated);
}
.user-btn {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 30px;
  padding: 2px 11px 2px 4px;
  border-radius: 9999px;
  border: 1px solid var(--ao-border);
  background: var(--ao-surface-elevated);
  color: var(--ao-text);
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  line-height: 1;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.06);
  transition:
    border-color 0.15s,
    background-color 0.15s;
}
.user-btn:hover {
  border-color: var(--el-color-primary);
  background: var(--ao-hover);
}
.user-avatar {
  flex-shrink: 0;
  background: var(--el-color-primary);
  color: #fff;
  font-weight: 700;
  font-size: 11px;
}
.user-caret {
  font-size: 11px;
  opacity: 0.7;
  margin-left: 1px;
}
.user-name-text {
  max-width: 110px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  display: inline-block;
}
.notif-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 8px;
}
.notif-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 280px;
  overflow-y: auto;
}
.notif-item {
  padding: 6px 8px;
  border-radius: 6px;
  background: var(--ao-surface-2);
  font-size: 12px;
}
.notif-msg {
  margin-top: 4px;
  word-break: break-word;
}
@media (max-width: 1180px) {
  .user-name-text,
  .user-caret {
    display: none;
  }
  .user-btn {
    width: 30px;
    height: 30px;
    padding: 0;
    gap: 0;
    justify-content: center;
  }
  .top-search-group {
    flex: 0 0 auto;
    gap: 6px;
  }
  .top-search-bar {
    width: 30px;
    flex: 0 0 30px;
    padding: 0;
    justify-content: center;
  }
  .top-search-placeholder,
  .kbd-key {
    display: none;
  }
  .top-pill-text {
    max-width: 120px;
  }
}
@media (max-width: 960px) {
  .mobile-menu-btn {
    display: inline-flex;
  }
  .brand-full-logo {
    width: 108px;
    height: 34px;
  }
  .top-left {
    gap: 6px;
  }
  .top-actions {
    gap: 5px;
  }
  .proto-seg-btn {
    padding: 0 7px;
    font-size: 11.5px;
  }
  .desktop-version-dot {
    padding: 0 7px;
    font-size: 10.5px;
  }
  .top-select {
    width: 100px;
  }
  .top-pill-text {
    max-width: 85px;
  }
}
@media (max-width: 760px) {
  .desktop-version-dot {
    display: none;
  }
  .top-pill-text {
    max-width: 64px;
  }
}
@media (max-width: 560px) {
  .top-bar {
    flex-wrap: wrap;
    padding: 8px 12px;
  }
  .top-actions {
    flex-wrap: wrap;
  }
  .top-search-group {
    order: 3;
    max-width: 100%;
    width: 100%;
    flex: 1 1 100%;
  }
  .top-search-bar {
    width: 100%;
    flex: 1;
    padding: 0 12px;
    justify-content: flex-start;
  }
  .top-search-placeholder {
    display: block;
  }
}
.protocol-segmented {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  height: 30px;
  padding: 2px;
  border-radius: 999px;
  border: 1px solid var(--ao-border);
  background: var(--ao-surface-2);
}
.proto-seg-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 24px;
  padding: 0 10px;
  border: none;
  border-radius: 999px;
  background: transparent;
  color: var(--ao-text-muted);
  font-size: 11.5px;
  font-weight: 600;
  cursor: pointer;
  transition: color 0.14s ease, background-color 0.14s ease;
}
.proto-seg-btn:hover {
  color: var(--ao-text);
}
.proto-seg-btn.active {
  background: var(--ao-surface);
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.22);
}
.proto-text-http.active {
  color: #3b82f6;
}
.proto-text-ws.active {
  color: #10b981;
}
.proto-text-sse.active {
  color: #f59e0b;
}
.protocol-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
}
.protocol-dot.proto-http {
  background: #3b82f6;
}
.protocol-dot.proto-graphql {
  background: #ec4899;
}
.protocol-dot.proto-ws {
  background: #10b981;
}
.protocol-dot.proto-sse {
  background: #f59e0b;
}
.top-bar.is-desktop-frameless {
  -webkit-app-region: drag;
  padding-right: 8px;
}
.top-bar.is-desktop-frameless button,
.top-bar.is-desktop-frameless input,
.top-bar.is-desktop-frameless select,
.top-bar.is-desktop-frameless a,
.top-bar.is-desktop-frameless .el-select,
.top-bar.is-desktop-frameless .el-dropdown,
.top-bar.is-desktop-frameless .protocol-segmented,
.top-bar.is-desktop-frameless .top-search-bar,
.top-bar.is-desktop-frameless .user-btn,
.top-bar.is-desktop-frameless .window-controls {
  -webkit-app-region: no-drag;
}
.win-max-wrap {
  position: relative;
  display: inline-flex;
  align-items: center;
}
.win-snap-popover {
  position: fixed;
  z-index: 9999;
  display: grid;
  grid-template-columns: repeat(2, 68px);
  gap: 8px;
  padding: 10px;
  border-radius: 10px;
  border: 1px solid var(--ao-border);
  background: var(--ao-surface-elevated);
  box-shadow: 0 12px 32px rgba(0, 0, 0, 0.45);
}
.snap-group {
  display: grid;
  grid-auto-columns: 1fr;
  grid-auto-rows: 1fr;
  gap: 3px;
  height: 42px;
  padding: 3px;
  border-radius: 6px;
  background: var(--ao-surface-2);
}
.snap-zone {
  border: 1px solid var(--ao-border);
  border-radius: 3px;
  background: color-mix(in srgb, var(--ao-text) 12%, transparent);
  cursor: pointer;
  padding: 0;
  transition: background-color 0.12s, border-color 0.12s;
}
.snap-zone:hover {
  background: var(--el-color-primary);
  border-color: var(--el-color-primary);
}
.window-controls {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  margin-left: 6px;
  padding-left: 8px;
  border-left: 1px solid var(--ao-border);
}
.win-ctrl-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 28px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--ao-text-muted);
  cursor: pointer;
  transition: background-color 0.14s ease, color 0.14s ease;
}
.win-ctrl-btn:hover {
  background: var(--ao-surface-2);
  color: var(--ao-text);
}
.win-ctrl-close:hover {
  background: #e81123;
  color: #ffffff;
}
</style>
