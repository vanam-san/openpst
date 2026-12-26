<script setup lang="ts">
import { ChevronRight, Folder, FolderOpen } from 'lucide-vue-next'
import { computed, useTemplateRef } from 'vue'
import { useBrowse } from '@/composables/useBrowse'
import { count } from '@/lib/format'
import type { TreeRow } from '@/lib/tree'

const { rows, folder, hidden, tree, openFolder, toggle } = useBrowse()
const box = useTemplateRef<HTMLElement>('box')
const secret = computed(() => tree.value.filter((f) => f.hidden).length)
const at = computed(() =>
  rows.value.findIndex((r) => r.folder.id === folder.value?.id),
)

function go(row: TreeRow | undefined) {
  if (!row) return
  void openFolder(row.folder)
  box.value
    ?.querySelector(`#folder-${row.folder.id}`)
    ?.scrollIntoView({ block: 'nearest' })
}

function key(event: KeyboardEvent) {
  const list = rows.value
  const now = list[at.value]
  if (event.key === 'ArrowDown') go(list[at.value + 1])
  else if (event.key === 'ArrowUp') go(list[at.value - 1])
  else if (event.key === 'Home') go(list[0])
  else if (event.key === 'End') go(list.at(-1))
  else if (event.key === 'ArrowRight' && now?.kids) {
    if (now.open) go(list[at.value + 1])
    else toggle(now.folder.id)
  } else if (event.key === 'ArrowLeft' && now) {
    if (now.open) toggle(now.folder.id)
    else go(list.find((r) => r.folder.id === now.parent))
  } else return
  event.preventDefault()
}

function title(r: TreeRow): string {
  const unread = r.folder.unread ? `, ${count(r.folder.unread)} unread` : ''
  return `${r.folder.name}, ${count(r.folder.count, 'item')}${unread}`
}
</script>

<template>
  <div class="flex min-h-0 flex-col">
    <div
      ref="box"
      class="min-h-0 flex-1 overflow-y-auto px-2 py-2 focus-visible:-outline-offset-3"
      role="tree"
      tabindex="0"
      aria-label="Folders"
      :aria-activedescendant="at >= 0 ? `folder-${folder?.id}` : undefined"
      @keydown="key"
    >
      <div
        v-for="r in rows"
        :id="`folder-${r.folder.id}`"
        :key="r.folder.id"
        role="treeitem"
        class="flex h-8 cursor-pointer items-center gap-1.5 rounded-md pr-2 text-sm"
        :class="[
          r.folder.id === folder?.id
            ? 'bg-accent font-medium'
            : 'hover:bg-muted',
          r.folder.hidden && 'text-muted-foreground italic',
        ]"
        :style="{ paddingLeft: `${4 + Math.min(r.depth, 20) * 14}px` }"
        :aria-level="r.depth + 1"
        :aria-expanded="r.kids ? r.open : undefined"
        :aria-selected="r.folder.id === folder?.id"
        :aria-label="title(r)"
        :title="title(r)"
        @click="openFolder(r.folder)"
        @dblclick="r.kids && toggle(r.folder.id)"
      >
        <span
          class="flex size-5 shrink-0 items-center justify-center rounded"
          :class="r.kids && 'hover:bg-track'"
          @click.stop="r.kids && toggle(r.folder.id)"
          @dblclick.stop
          ><ChevronRight
            v-if="r.kids"
            class="size-4 transition-transform"
            :class="r.open && 'rotate-90'"
        /></span>
        <component
          :is="r.open ? FolderOpen : Folder"
          class="size-4 shrink-0 text-primary"
        />
        <span class="min-w-0 flex-1 truncate">{{ r.folder.name }}</span>
        <span
          v-if="r.folder.unread"
          class="rounded-full bg-primary px-1.5 text-xs font-medium text-primary-foreground not-italic"
          >{{ count(r.folder.unread) }}</span
        >
        <span
          v-if="r.folder.count"
          class="text-[13px] font-normal text-muted-foreground"
          >{{ count(r.folder.count) }}</span
        >
      </div>
    </div>
    <label
      v-if="secret"
      class="flex shrink-0 items-center gap-2 border-t border-border px-4 py-2 text-[13px]"
      ><input v-model="hidden" type="checkbox" class="size-4 accent-primary" />
      Show hidden folders</label
    >
  </div>
</template>
