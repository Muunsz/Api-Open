<script lang="ts">
import { ref as vueRef } from 'vue';
const MAX_RIGHT_SPLITS = 4;
const activeRightSplitIds = vueRef<symbol[]>([]);
</script>

<script setup lang="ts">
import { Close, FullScreen, Hide, View } from '@element-plus/icons-vue';
import { onMounted, ref, watch } from 'vue';
import { useSettingsStore } from '../stores/settings';

const props = defineProps<{
  visible?: boolean;
  modelValue?: boolean;
  title?: string;
  subtitle?: string;
  initialWidth?: number;
}>();

const emit = defineEmits<{
  (e: 'update:visible', val: boolean): void;
  (e: 'update:modelValue', val: boolean): void;
  (e: 'open'): void;
  (e: 'close'): void;
}>();

const instanceId = Symbol('inline-split');
const settings = useSettingsStore();
const hostReady = ref(false);
const isExpanded = ref(false);
const paneWidth = ref(
  props.initialWidth ?? Math.min(640, Math.max(420, Math.round(window.innerWidth * 0.44))),
);
const isResizing = ref(false);

onMounted(() => {
  hostReady.value = Boolean(document.getElementById('workspace-right-split-host'));
});

function isOpen() {
  return Boolean(props.visible ?? props.modelValue);
}

watch(
  () => props.visible ?? props.modelValue,
  (val) => {
    if (val) {
      const next = activeRightSplitIds.value.filter((id) => id !== instanceId);
      next.push(instanceId);
      while (next.length > MAX_RIGHT_SPLITS) {
        next.shift();
      }
      activeRightSplitIds.value = next;
      hostReady.value = Boolean(document.getElementById('workspace-right-split-host'));
      emit('open');
    } else {
      activeRightSplitIds.value = activeRightSplitIds.value.filter((id) => id !== instanceId);
      isExpanded.value = false;
      if (activeRightSplitIds.value.length === 0) {
        settings.mainWorkspaceHidden = false;
      }
      emit('close');
    }
  },
);

watch(activeRightSplitIds, (list) => {
  if (!list.includes(instanceId) && isOpen()) {
    closePage();
  }
});

function closePage() {
  emit('update:visible', false);
  emit('update:modelValue', false);
}

function startResize(e: MouseEvent) {
  if (isExpanded.value) return;
  e.preventDefault();
  const startX = e.clientX;
  const startW = paneWidth.value;
  const maxW = Math.max(460, Math.round(window.innerWidth * 0.78));
  isResizing.value = true;
  document.body.style.userSelect = 'none';
  document.body.style.cursor = 'col-resize';

  const onMove = (ev: MouseEvent) => {
    const delta = startX - ev.clientX;
    paneWidth.value = Math.round(Math.min(maxW, Math.max(340, startW + delta)));
  };
  const onUp = () => {
    isResizing.value = false;
    document.body.style.userSelect = '';
    document.body.style.cursor = '';
    window.removeEventListener('mousemove', onMove);
    window.removeEventListener('mouseup', onUp);
  };
  window.addEventListener('mousemove', onMove);
  window.addEventListener('mouseup', onUp);
}
</script>

<template>
  <Teleport to="#workspace-right-split-host" :disabled="!hostReady">
    <aside
      v-if="isOpen()"
      class="inline-split-pane"
      :class="{ 'is-expanded': isExpanded }"
      :style="isExpanded ? undefined : { width: `${paneWidth}px` }"
    >
      <div
        v-if="!isExpanded"
        class="inline-split-resizer"
        :class="{ active: isResizing }"
        title="Drag left or right to resize split screen"
        @mousedown="startResize"
      />
      <div class="inline-page-header">
        <div class="inline-page-title-wrap">
          <div class="inline-page-heading">
            <slot name="header">
              <h2 v-if="title" class="inline-page-title">{{ title }}</h2>
              <p v-if="subtitle" class="inline-page-subtitle">{{ subtitle }}</p>
            </slot>
          </div>
        </div>
        <div style="display: inline-flex; align-items: center; gap: 6px; flex-shrink: 0;">
          <el-button
            size="small"
            circle
            :type="settings.mainWorkspaceHidden ? 'warning' : 'default'"
            :icon="settings.mainWorkspaceHidden ? View : Hide"
            :title="
              settings.mainWorkspaceHidden
                ? 'Tampilkan kembali tab HTTP / WS / SSE'
                : 'Sembunyikan tab HTTP / WS / SSE (Fokus sampai sidebar)'
            "
            @click="settings.mainWorkspaceHidden = !settings.mainWorkspaceHidden"
          />
          <el-button
            size="small"
            circle
            :type="isExpanded ? 'primary' : 'default'"
            :icon="FullScreen"
            :title="isExpanded ? 'Exit Fullscreen' : 'Fullscreen (Seluruh Halaman)'"
            @click="isExpanded = !isExpanded"
          />
          <el-button
            size="small"
            circle
            :icon="Close"
            title="Close"
            @click="closePage"
          />
        </div>
      </div>
      <div class="inline-page-body">
        <slot />
      </div>
      <div v-if="$slots.footer" class="inline-page-footer">
        <slot name="footer" />
      </div>
    </aside>
  </Teleport>
</template>
