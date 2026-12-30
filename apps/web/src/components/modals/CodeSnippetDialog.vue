<script setup lang="ts">
import InlinePageContainer from '../InlinePageContainer.vue';
import { computed, ref } from 'vue';
import { ElMessage } from 'element-plus';
import { useTabsStore } from '../../stores/tabs';
import type { SnippetLang } from '../../utils/snippetGenerator';

const props = defineProps<{
  visible: boolean;
}>();

const emit = defineEmits<{
  (e: 'update:visible', val: boolean): void;
}>();

const store = useTabsStore();
const snippetLang = ref<SnippetLang>('curl');

const generatedCode = computed(() => {
  if (!props.visible) return '';
  return store.getSnippet(snippetLang.value);
});

async function copyGeneratedCode() {
  await navigator.clipboard.writeText(generatedCode.value);
  ElMessage.success('Copied to clipboard');
}
</script>

<template>
  <InlinePageContainer
    :visible="visible"
    title="Generate Code Snippet"
    subtitle="Copy ready-to-use HTTP client snippets for your active request"
    @update:visible="emit('update:visible', $event)"
  >
    <div style="height: 100%; display: flex; flex-direction: column; gap: 12px; min-height: 0">
      <div
        class="modal-toolbar"
        style="
          padding: 10px 14px;
          border-radius: 10px;
          border: 1px solid var(--ao-border);
          background: var(--ao-surface-2);
          margin-bottom: 0;
          flex-shrink: 0;
        "
      >
        <el-select v-model="snippetLang" size="default" style="width: 220px">
          <el-option label="cURL" value="curl" />
          <el-option label="JavaScript (fetch)" value="fetch" />
          <el-option label="Axios" value="axios" />
          <el-option label="Go (net/http)" value="go" />
          <el-option label="Python (requests)" value="python" />
          <el-option label="PHP (cURL)" value="php" />
          <el-option label="Java (OkHttp)" value="java" />
          <el-option label="C# (HttpClient)" value="csharp" />
          <el-option label="Ruby (Net::HTTP)" value="ruby" />
          <el-option label="Rust (reqwest)" value="rust" />
          <el-option label="HTTPie" value="httpie" />
          <el-option label="PowerShell" value="powershell" />
        </el-select>
        <el-button size="default" type="primary" @click="copyGeneratedCode">
          Copy Code
        </el-button>
      </div>
      <pre class="modal-code-pre" style="flex: 1; min-height: 0; margin: 0; max-height: none; overflow: auto">{{ generatedCode }}</pre>
    </div>
  </InlinePageContainer>
</template>
