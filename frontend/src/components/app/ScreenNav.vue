<script setup lang="ts">
import { FilePlus2, FolderTree, Search } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { useApp } from '@/composables/useApp'

const { view, readable } = useApp()
const item = 'h-11 rounded-none border-0 px-3.5 max-[1180px]:px-3'
</script>

<template>
  <nav
    class="flex shrink-0 divide-x divide-edge overflow-hidden rounded-md border border-edge"
    aria-label="Screens"
  >
    <Button
      variant="outline"
      :class="item"
      title="Add files"
      @click="view = 'files'"
      ><FilePlus2 /> <span class="max-[1180px]:sr-only">Files</span></Button
    >
    <Button
      variant="outline"
      :class="item"
      title="Search all files"
      :aria-pressed="view === 'search'"
      @click="view = 'search'"
      ><Search /> <span class="max-[1180px]:sr-only">Search</span></Button
    >
    <Button
      variant="outline"
      :class="item"
      title="Browse the folders of a file"
      :aria-pressed="view === 'browse'"
      :disabled="!readable.length"
      @click="view = 'browse'"
      ><FolderTree /> <span class="max-[1180px]:sr-only">Folders</span></Button
    >
  </nav>
</template>
