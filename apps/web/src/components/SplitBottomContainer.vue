<script lang="ts">
import { ref as vueRef } from 'vue';
const activeBottomSplitId = vueRef<symbol | null>(null);
</script>

<script setup lang="ts">
import { Close } from '@element-plus/icons-vue';
import { onMounted, ref, watch } from 'vue';

const props = defineProps<{
  visible?: boolean;
  modelValue?: boolean;
  title?: string;
  initialHeight?: number;
}>();

const emit = defineEmits<{
  (e: 'update:visible', val: boolean): void;
  (e: 'update:modelValue', val: boolean): void;
  (e: 'open'): void;
  (e: 'close'): void;
}>();

const instanceId = Symbol('bottom-split');
const hostReady = ref(false);
const defaultH = props.initialHeight ?? 280;
const paneHeight = ref(
  typeof window !== 'undefined'
    ? Math.min(defaultH, Math.max(160, Math.round(window.innerHeight * 0.45)))
    : defaultH,
);
const isResizing = ref(false);

onMounted(() => {
  hostReady.value = Boolean(document.getElementById('workspace-bottom-split-host'));
});

function isOpen() {
  return Boolean(props.visible ?? props.modelValue);
}

watch(
  () => props.visible ?? props.modelValue,
  (val) => {
    if (val) {
      activeBottomSplitId.value = instanceId;
      hostReady.value = Boolean(document.getElementById('workspace-bottom-split-host'));
      emit('open');
    } else {
      if (activeBottomSplitId.value === instanceId) {
        activeBottomSplitId.value = null;
      }
      emit('close');
    }
  },
);

watch(activeBottomSplitId, (activeId) => {
  if (activeId && activeId !== instanceId && isOpen()) {
    closePane();
  }
});

function closePane() {
  emit('update:visible', false);
  emit('update:modelValue', false);
}

function startResize(e: MouseEvent) {
  e.preventDefault();
  const startY = e.clientY;
  const startH = paneHeight.value;
  const maxH = Math.max(220, Math.round(window.innerHeight * 0.72));
  isResizing.value = true;
  document.body.style.userSelect = 'none';
  document.body.style.cursor = 'ns-resize';

  const onMove = (ev: MouseEvent) => {
    const delta = startY - ev.clientY;
    paneHeight.value = Math.round(Math.min(maxH, Math.max(150, startH + delta)));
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

function toggleMaximize() {
  const expanded = Math.round(window.innerHeight * 0.62);
  paneHeight.value = paneHeight.value >= expanded - 20 ? 300 : expanded;
}
</script>

<template>
  <Teleport to="#workspace-bottom-split-host" :disabled="!hostReady">
    <section
      v-if="isOpen()"
      class="split-bottom-pane"
      :style="{ height: `${paneHeight}px` }"
    >
      <div
        class="split-bottom-resizer"
        :class="{ active: isResizing }"
        title="Drag to resize (double-click to expand)"
        @mousedown="startResize"
        @dblclick="toggleMaximize"
      />
      <div class="split-bottom-header">
        <div class="split-bottom-header-left">
          <slot name="header">
            <span v-if="title" class="split-bottom-title">{{ title }}</span>
          </slot>
        </div>
        <el-button
          size="small"
          circle
          :icon="Close"
          title="Close"
          @click="closePane"
        />
      </div>
      <div class="split-bottom-body">
        <slot />
      </div>
    </section>
  </Teleport>
</template>
