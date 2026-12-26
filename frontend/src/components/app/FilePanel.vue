<script setup lang="ts">
import { ChevronRight, TriangleAlert } from 'lucide-vue-next'
import { computed, ref } from 'vue'
import { Button } from '@/components/ui/button'
import { useApp } from '@/composables/useApp'
import { useSearch } from '@/composables/useSearch'
import { count } from '@/lib/format'
import { folderRows } from '@/lib/folders'
import { api } from '@/services/api'

const { ready, files, attempt } = useApp()
const { unselected, folders, filters } = useSearch()
const looking = ref('')
const open = ref<number[]>([])

const shown = computed(() => {
  const text = looking.value.trim().toLowerCase()
  return ready.value.filter((f) => f.name.toLowerCase().includes(text))
})
const chosen = computed(
  () => ready.value.filter((f) => !unselected.value.includes(f.id)).length,
)
const missing = computed(() =>
  files.value.filter((f) => f.status === 'missing'),
)

function toggle(id: number) {
  unselected.value = unselected.value.includes(id)
    ? unselected.value.filter((u) => u !== id)
    : [...unselected.value, id]
  dropFolder()
}
function all() {
  unselected.value = []
}
function none() {
  unselected.value = ready.value.map((f) => f.id)
  dropFolder()
}
function only(id: number) {
  unselected.value = ready.value.filter((f) => f.id !== id).map((f) => f.id)
  dropFolder()
}
/** A folder filter makes no sense when its file is not selected. */
function dropFolder() {
  if (filters.folder && unselected.value.includes(parseInt(filters.folder)))
    filters.folder = ''
}
function expand(id: number) {
  open.value = open.value.includes(id)
    ? open.value.filter((o) => o !== id)
    : [...open.value, id]
}
function chooseFolder(source: number, path: string) {
  const key = `${source}/${path}`
  filters.folder = filters.folder === key ? '' : key
  if (filters.folder && unselected.value.includes(source)) toggle(source)
}
const byFile = computed(
  () =>
    new Map(
      ready.value.map((f) => [
        f.id,
        folderRows(folders.value.filter((d) => d.source === f.id)),
      ]),
    ),
)
</script>

<template>
  <aside class="flex min-h-0 flex-col" aria-label="Files to search">
    <div class="shrink-0 px-4 pt-3.5">
      <div class="flex h-9 items-center justify-between">
        <h2 class="text-[15px] font-semibold">
          {{ chosen }} of {{ count(ready.length, 'file') }}
        </h2>
        <div>
          <Button variant="ghost" size="sm" @click="all">All</Button>
          <Button variant="ghost" size="sm" @click="none">None</Button>
        </div>
      </div>
      <input
        v-model="looking"
        type="search"
        class="mt-1.5 h-9 w-full rounded-md border border-input bg-card px-2.5 text-sm placeholder:text-muted-foreground"
        placeholder="Find a file"
        aria-label="Find a file"
      />
    </div>
    <ul class="min-h-0 flex-1 overflow-y-auto px-2 py-2.5">
      <li v-for="f in shown" :key="f.id" class="mb-1">
        <div class="flex items-start gap-1 rounded-md px-2 py-1">
          <label class="flex min-w-0 flex-1 items-start gap-2.5">
            <input
              type="checkbox"
              class="mt-0.5 size-4.5 shrink-0 accent-primary"
              :checked="!unselected.includes(f.id)"
              @change="toggle(f.id)"
            />
            <span class="min-w-0">
              <span
                class="block truncate text-sm font-medium"
                :title="f.path"
                >{{ f.name }}</span
              >
              <span class="block text-[13px] text-muted-foreground"
                >{{ count(f.emails, 'email')
                }}<template v-if="f.others"
                  >, {{ count(f.others, 'other item') }}</template
                ></span
              >
            </span>
          </label>
          <Button
            variant="ghost"
            size="icon-sm"
            v-if="(byFile.get(f.id)?.length ?? 0) > 0"
            class="opacity-80"
            :aria-label="`Folders in ${f.name}`"
            :aria-expanded="open.includes(f.id)"
            @click="expand(f.id)"
            ><ChevronRight
              class="transition-transform"
              :class="open.includes(f.id) && 'rotate-90'"
          /></Button>
          <Button
            variant="ghost"
            size="sm"
            class="h-7 px-1.5 text-[13px]"
            :aria-label="`Search only ${f.name}`"
            @click="only(f.id)"
            >Only</Button
          >
        </div>
        <p
          v-if="f.status === 'changed'"
          class="ml-9 flex items-center gap-1 text-[13px] text-warn"
        >
          Changed since it was indexed
          <Button
            variant="ghost"
            size="sm"
            class="h-7 px-1.5 text-[13px]"
            @click="attempt(() => api.Update(f.id))"
            >Update</Button
          >
        </p>
        <ul v-if="open.includes(f.id)" class="mt-0.5 ml-7">
          <li v-for="d in byFile.get(f.id)" :key="d.path">
            <button
              type="button"
              class="flex h-8 w-full items-center gap-2 rounded-md pr-2 text-left text-sm hover:bg-accent aria-pressed:bg-accent aria-pressed:font-medium"
              :style="{ paddingLeft: `${8 + d.depth * 14}px` }"
              :aria-pressed="filters.folder === `${f.id}/${d.path}`"
              @click="chooseFolder(f.id, d.path)"
            >
              <span class="min-w-0 flex-1 truncate" :title="d.path">{{
                d.label
              }}</span>
              <span class="text-[13px] text-muted-foreground">{{
                count(d.emails)
              }}</span>
            </button>
          </li>
        </ul>
      </li>
      <li v-if="!shown.length" class="px-2 py-3 text-sm text-muted-foreground">
        {{
          ready.length ? 'No file has this name.' : 'No files are indexed yet.'
        }}
      </li>
      <li
        v-for="f in missing"
        :key="f.id"
        class="mt-1 rounded-md px-2 py-1 text-sm"
      >
        <span class="flex items-center gap-2 font-medium text-warn"
          ><TriangleAlert class="size-4 shrink-0" aria-hidden="true" />
          <span class="truncate" :title="f.path">{{ f.name }}</span></span
        >
        <span class="block pl-6 text-[13px] text-muted-foreground"
          >Moved or disconnected</span
        >
        <span class="flex pl-4.5">
          <Button
            variant="ghost"
            size="sm"
            class="h-7 px-1.5 text-[13px]"
            @click="attempt(() => api.Locate(f.id))"
            >Find file</Button
          >
          <Button
            variant="ghost"
            size="sm"
            class="h-7 px-1.5 text-[13px]"
            @click="attempt(() => api.Retry(f.id))"
            >Try again</Button
          >
        </span>
      </li>
    </ul>
  </aside>
</template>
