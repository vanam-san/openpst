<script setup lang="ts">
import { onMounted, ref } from 'vue'
import ExportDialog from '@/components/app/ExportDialog.vue'
import ExportStatus from '@/components/app/ExportStatus.vue'
import LinkDialog from '@/components/app/LinkDialog.vue'
import PasswordDialog from '@/components/app/PasswordDialog.vue'
import ToastList from '@/components/app/ToastList.vue'
import { useApp } from '@/composables/useApp'
import { useExport } from '@/composables/useExport'
import { rememberSelection, useSearch } from '@/composables/useSearch'
import { useTheme } from '@/composables/useTheme'
import AttachmentView from '@/views/AttachmentView.vue'
import BrowseView from '@/views/BrowseView.vue'
import FilesView from '@/views/FilesView.vue'
import IndexingView from '@/views/IndexingView.vue'
import OpenedView from '@/views/OpenedView.vue'
import SearchView from '@/views/SearchView.vue'

const { state, view, start } = useApp()
const { unselected } = useSearch()
const started = ref(false)

const { apply } = useTheme()

onMounted(async () => {
  useExport().start()
  await start()
  unselected.value = state.value?.settings.unselected ?? []
  rememberSelection()
  apply()
  started.value = true
})
</script>

<template>
  <!-- Wails lets files be dropped only on elements with this attribute. -->
  <!-- Until the saved theme is known, the window shows its own colour from main.go. -->
  <div
    class="h-screen"
    :class="{ 'bg-background': started }"
    data-file-drop-target
  >
    <template v-if="started">
      <FilesView v-if="view === 'files'" />
      <IndexingView v-else-if="view === 'indexing'" />
      <SearchView v-else-if="view === 'search'" />
      <BrowseView v-else-if="view === 'browse'" />
      <AttachmentView v-else-if="view === 'attachment'" />
      <OpenedView v-else />
    </template>
  </div>
  <PasswordDialog />
  <ExportDialog />
  <ExportStatus />
  <LinkDialog />
  <ToastList />
</template>
