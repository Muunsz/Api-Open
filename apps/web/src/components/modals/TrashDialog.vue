<script setup lang="ts">
import InlinePageContainer from '../InlinePageContainer.vue';
import { Delete, RefreshLeft } from '@element-plus/icons-vue';
import { ElMessage } from 'element-plus';
import { useWorkspaceStore } from '../../stores/workspace';

defineProps<{ visible: boolean }>();
const emit = defineEmits<{ (e: 'update:visible', val: boolean): void }>();

const ws = useWorkspaceStore();

async function restore(id: string) {
  try {
    await ws.restoreTrashItem(id);
    ElMessage.success('Restored from Trash');
  } catch (err) {
    ElMessage.error(err instanceof Error ? err.message : 'Restore failed');
  }
}
</script>

<template>
  <InlinePageContainer
    :visible="visible"
    title="Trash / Recycle Bin"
    subtitle="Restore deleted collections, requests, and environments"
    @update:visible="emit('update:visible', $event)"
  >
    <div
      style="
        display: flex;
        justify-content: space-between;
        align-items: center;
        gap: 10px;
        padding: 12px 14px;
        border-radius: 10px;
        border: 1px solid var(--ao-border);
        background: var(--ao-surface-2);
      "
    >
      <div style="display: flex; align-items: center; gap: 8px">
        <el-tag size="small" type="info" effect="plain">{{ ws.trashItems.length }} items</el-tag>
        <el-text size="small" type="info">
          Deleted collections, requests, and environments can be restored here.
        </el-text>
      </div>
      <el-button
        v-if="ws.trashItems.length"
        size="default"
        type="danger"
        plain
        :icon="Delete"
        @click="ws.emptyTrash()"
      >
        Empty Trash
      </el-button>
    </div>

    <div
      v-if="!ws.trashItems.length"
      style="
        flex: 1;
        display: flex;
        align-items: center;
        justify-content: center;
        border: 1px dashed var(--ao-border);
        border-radius: 10px;
        padding: 24px;
      "
    >
      <el-empty description="Trash is empty" :image-size="56" />
    </div>

    <div v-else style="flex: 1; min-height: 0; overflow: auto">
      <el-table :data="ws.trashItems" size="default" border style="width: 100%">
        <el-table-column label="Type" width="120">
          <template #default="{ row }">
            <el-tag size="small" effect="plain">{{ row.kind }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="name" label="Name" min-width="160" />
        <el-table-column label="Deleted" width="180">
          <template #default="{ row }">{{ new Date(row.deletedAt).toLocaleString() }}</template>
        </el-table-column>
        <el-table-column label="Action" width="120" align="center">
          <template #default="{ row }">
            <el-button size="small" type="primary" plain :icon="RefreshLeft" @click="restore(row.id)">
              Restore
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>
  </InlinePageContainer>
</template>
