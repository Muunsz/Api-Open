<script setup lang="ts">
import { defineAsyncComponent } from 'vue';
import type { CollectionDto } from '../stores/workspace';
import type { GqlFieldSummary } from '../utils/graphqlIntrospection';
import {
  ImportCurlDialog,
  MobileSidebarDrawer,
  NewCollectionDialog,
  QuickSearchDialog,
  SaveRequestDialog,
} from './modals';

const ApiDocsDialog = defineAsyncComponent(() => import('./modals/ApiDocsDialog.vue'));
const CodeSnippetDialog = defineAsyncComponent(() => import('./modals/CodeSnippetDialog.vue'));
const CollectionSettingsDialog = defineAsyncComponent(() => import('./modals/CollectionSettingsDialog.vue'));
const CollectionSnapshotsDialog = defineAsyncComponent(() => import('./modals/CollectionSnapshotsDialog.vue'));
const DbClientDialog = defineAsyncComponent(() => import('./modals/DbClientDialog.vue'));
const DownloadAppDialog = defineAsyncComponent(() => import('./modals/DownloadAppDialog.vue'));
const FlowsDialog = defineAsyncComponent(() => import('./modals/FlowsDialog.vue'));
const GitSyncDialog = defineAsyncComponent(() => import('./modals/GitSyncDialog.vue'));
const GraphqlSchemaDialog = defineAsyncComponent(() => import('./modals/GraphqlSchemaDialog.vue'));
const KeyboardShortcutsDrawer = defineAsyncComponent(() => import('./modals/KeyboardShortcutsDrawer.vue'));
const MonitorsDialog = defineAsyncComponent(() => import('./modals/MonitorsDialog.vue'));
const OpenApiViewerDialog = defineAsyncComponent(() => import('./modals/OpenApiViewerDialog.vue'));
const ProxyRecorderDialog = defineAsyncComponent(() => import('./modals/ProxyRecorderDialog.vue'));
const SchemasDialog = defineAsyncComponent(() => import('./modals/SchemasDialog.vue'));

const isDesktop = Boolean(
  (window as unknown as { apiOpenDesktop?: { isDesktop?: boolean } })
    .apiOpenDesktop?.isDesktop,
);

defineProps<{
  saveVisible: boolean;
  initialSaveRequestName?: string;
  initialSaveCollectionId?: string;
  newCollectionVisible: boolean;
  curlVisible: boolean;
  snippetVisible: boolean;
  docsVisible: boolean;
  docsCollectionId?: string;
  docsTitle: string;
  docsMarkdown: string;
  gqlSchemaVisible: boolean;
  gqlQueries: GqlFieldSummary[];
  gqlMutations: GqlFieldSummary[];
  mobileSidebarVisible: boolean;
  searchVisible: boolean;
  shortcutsVisible: boolean;
  downloadAppVisible: boolean;
  collectionSettingsVisible: boolean;
  collectionSettingsTarget: CollectionDto | null;
  specViewerVisible: boolean;
  monitorsVisible: boolean;
  flowsVisible: boolean;
  dbClientVisible: boolean;
  schemasVisible: boolean;
  proxyRecorderVisible: boolean;
  snapshotsVisible: boolean;
  snapshotsTarget: CollectionDto | null;
  gitSyncVisible: boolean;
}>();

const emit = defineEmits<{
  (e: 'update:saveVisible', val: boolean): void;
  (e: 'update:newCollectionVisible', val: boolean): void;
  (e: 'update:curlVisible', val: boolean): void;
  (e: 'update:snippetVisible', val: boolean): void;
  (e: 'update:docsVisible', val: boolean): void;
  (e: 'update:gqlSchemaVisible', val: boolean): void;
  (e: 'update:mobileSidebarVisible', val: boolean): void;
  (e: 'update:searchVisible', val: boolean): void;
  (e: 'update:shortcutsVisible', val: boolean): void;
  (e: 'update:downloadAppVisible', val: boolean): void;
  (e: 'update:collectionSettingsVisible', val: boolean): void;
  (e: 'update:specViewerVisible', val: boolean): void;
  (e: 'update:monitorsVisible', val: boolean): void;
  (e: 'update:flowsVisible', val: boolean): void;
  (e: 'update:dbClientVisible', val: boolean): void;
  (e: 'update:schemasVisible', val: boolean): void;
  (e: 'update:proxyRecorderVisible', val: boolean): void;
  (e: 'update:snapshotsVisible', val: boolean): void;
  (e: 'update:gitSyncVisible', val: boolean): void;
  (e: 'trigger-postman-import'): void;
  (e: 'open-auth'): void;
}>();
</script>

<template>
  <SaveRequestDialog
    :visible="saveVisible"
    :initial-request-name="initialSaveRequestName"
    :initial-collection-id="initialSaveCollectionId"
    @update:visible="emit('update:saveVisible', $event)"
  />

  <NewCollectionDialog
    :visible="newCollectionVisible"
    @update:visible="emit('update:newCollectionVisible', $event)"
  />

  <ImportCurlDialog
    :visible="curlVisible"
    @update:visible="emit('update:curlVisible', $event)"
  />

  <CodeSnippetDialog
    :visible="snippetVisible"
    @update:visible="emit('update:snippetVisible', $event)"
  />

  <ApiDocsDialog
    :visible="docsVisible"
    :collection-id="docsCollectionId"
    :docs-title="docsTitle"
    :docs-markdown="docsMarkdown"
    @update:visible="emit('update:docsVisible', $event)"
  />

  <GraphqlSchemaDialog
    :visible="gqlSchemaVisible"
    :queries="gqlQueries"
    :mutations="gqlMutations"
    @update:visible="emit('update:gqlSchemaVisible', $event)"
  />

  <MobileSidebarDrawer
    :visible="mobileSidebarVisible"
    @update:visible="emit('update:mobileSidebarVisible', $event)"
    @open-new-collection="emit('update:newCollectionVisible', true)"
    @trigger-postman-import="emit('trigger-postman-import')"
    @open-auth="emit('open-auth')"
  />

  <QuickSearchDialog
    :visible="searchVisible"
    @update:visible="emit('update:searchVisible', $event)"
  />

  <KeyboardShortcutsDrawer
    :visible="shortcutsVisible"
    @update:visible="emit('update:shortcutsVisible', $event)"
  />

  <DownloadAppDialog
    :visible="downloadAppVisible"
    @update:visible="emit('update:downloadAppVisible', $event)"
  />

  <CollectionSettingsDialog
    :visible="collectionSettingsVisible"
    :collection="collectionSettingsTarget"
    @update:visible="emit('update:collectionSettingsVisible', $event)"
  />

  <OpenApiViewerDialog
    :visible="specViewerVisible"
    @update:visible="emit('update:specViewerVisible', $event)"
  />

  <MonitorsDialog
    :visible="monitorsVisible"
    @update:visible="emit('update:monitorsVisible', $event)"
  />

  <FlowsDialog
    :visible="flowsVisible"
    @update:visible="emit('update:flowsVisible', $event)"
  />

  <DbClientDialog
    v-if="isDesktop"
    :visible="dbClientVisible"
    @update:visible="emit('update:dbClientVisible', $event)"
  />

  <SchemasDialog
    :visible="schemasVisible"
    @update:visible="emit('update:schemasVisible', $event)"
  />

  <ProxyRecorderDialog
    :visible="proxyRecorderVisible"
    @update:visible="emit('update:proxyRecorderVisible', $event)"
  />

  <CollectionSnapshotsDialog
    :visible="snapshotsVisible"
    :collection="snapshotsTarget"
    @update:visible="emit('update:snapshotsVisible', $event)"
  />

  <GitSyncDialog
    :visible="gitSyncVisible"
    @update:visible="emit('update:gitSyncVisible', $event)"
  />
</template>
