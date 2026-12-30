<script setup lang="ts">
import InlinePageContainer from './InlinePageContainer.vue';
import { ArrowRight } from '@element-plus/icons-vue';

defineProps<{
  visible: boolean;
}>();

const emit = defineEmits<{
  'update:visible': [value: boolean];
  'open-shortcuts': [];
  'open-team': [];
}>();

function openGithub() {
  const url = 'https://github.com/Muunsz/Api-Open';
  const bridge = (
    window as unknown as {
      apiOpenDesktop?: { openExternal?: (u: string) => Promise<boolean> };
    }
  ).apiOpenDesktop;
  if (bridge?.openExternal) {
    void bridge.openExternal(url);
    return;
  }
  window.open(url, '_blank', 'noopener');
}
</script>

<template>
  <InlinePageContainer
    :visible="visible"
    title="Support & Resources"
    subtitle="Documentation, shortcuts, and community links"
    @update:visible="emit('update:visible', $event)"
  >
    <div class="support-list">
      <button
        type="button"
        class="support-item"
        @click="emit('update:visible', false); emit('open-shortcuts')"
      >
        <div>
          <div class="support-title">Keyboard shortcuts</div>
          <div class="support-sub">Browse app faster with Postman & Hoppscotch shortcuts</div>
        </div>
        <el-icon><ArrowRight /></el-icon>
      </button>

      <button type="button" class="support-item" @click="openGithub">
        <div>
          <div class="support-title">GitHub Repository</div>
          <div class="support-sub">github.com/Muunsz/Api-Open</div>
        </div>
        <el-icon><ArrowRight /></el-icon>
      </button>

      <button
        type="button"
        class="support-item"
        @click="emit('update:visible', false); emit('open-team')"
      >
        <div>
          <div class="support-title">Invite Team Members</div>
          <div class="support-sub">Collaborate on workspaces, collections & environments</div>
        </div>
        <el-icon><ArrowRight /></el-icon>
      </button>
    </div>
  </InlinePageContainer>
</template>

<style scoped>
.support-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.support-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  width: 100%;
  text-align: left;
  padding: 14px 16px;
  border-radius: 10px;
  border: 1px solid var(--ao-border);
  background: var(--ao-surface-2);
  color: var(--ao-text);
  cursor: pointer;
  transition: background-color 0.15s ease, border-color 0.15s ease, transform 0.15s ease;
}
.support-item:hover {
  background: var(--ao-hover);
  border-color: var(--el-color-primary);
  transform: translateY(-1px);
}
.support-title {
  font-weight: 600;
  font-size: 13.5px;
}
.support-sub {
  font-size: 12px;
  color: var(--ao-text-muted);
  margin-top: 2px;
}
</style>
