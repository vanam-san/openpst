<script setup lang="ts">
import { TriangleAlert, X } from 'lucide-vue-next'
import { computed, ref } from 'vue'
import AppMark from '@/components/app/AppMark.vue'
import DropZone from '@/components/app/DropZone.vue'
import IndexFolderDialog from '@/components/app/IndexFolderDialog.vue'
import ThemeButton from '@/components/app/ThemeButton.vue'
import { Button } from '@/components/ui/button'
import { useApp } from '@/composables/useApp'
import { useBrowse } from '@/composables/useBrowse'
import { count, drive, size } from '@/lib/format'
import { api, type MailFile } from '@/services/api'

const {
  state,
  files,
  ready,
  queued,
  asking,
  readable,
  view,
  attempt,
  reject,
  refresh,
  startIndexing,
} = useApp()
const browse = useBrowse()
const busy = ref(false)
const askFolder = ref(false)

async function choose() {
  busy.value = true
  reject(await attempt(() => api.ChooseFiles()))
  await refresh()
  busy.value = false
}

async function remove(file: MailFile) {
  await attempt(() => api.Remove(file.id))
  await refresh()
}

async function moveIndex() {
  busy.value = true
  await attempt(() => api.ChangeIndexFolder())
  await refresh()
  busy.value = false
}

/** Asks where the index goes the first time, while there is nothing in it yet. */
async function index() {
  if (state.value?.running) view.value = 'indexing'
  else if (!ready.value.length && !queued.value.some((f) => f.done > 0))
    askFolder.value = true
  else await startIndexing()
}

async function resetIndex() {
  await attempt(() => api.ResetIndex())
  await refresh()
}

const changed = computed(() =>
  files.value.filter((f) => f.status === 'changed'),
)
async function updateAll() {
  busy.value = true
  for (const f of changed.value) await attempt(() => api.Update(f.id))
  await refresh()
  busy.value = false
}

function indexed(file: MailFile): string {
  const others = file.others ? ` and ${count(file.others, 'other item')}` : ''
  return `${count(file.emails, 'email')}${others} indexed`
}

const place = computed(() => {
  const s = state.value
  if (!s) return ''
  const where = s.indexDrive.name ? `${drive(s.indexDrive)}, ` : ''
  return `(${where}${size(s.indexFree)} free)`
})

const words: Record<string, string> = {
  waiting: 'Not indexed yet',
  indexing: 'Indexing',
  ready: 'Indexed',
  locked: 'Needs a password',
  skipped: 'Skipped, needs a password',
  missing: 'Moved or disconnected',
  changed: 'Changed since it was indexed',
  failed: 'Could not be read',
}
</script>

<template>
  <main class="mx-auto flex h-full max-w-270 flex-col px-8 py-7">
    <header class="flex items-start gap-4">
      <AppMark class="mt-1 size-9 shrink-0" />
      <div class="flex-1">
        <h1 class="text-[28px] leading-tight font-semibold">Add email files</h1>
        <p class="mt-1 text-muted-foreground">
          OpenPST only reads your files. It never changes them.
        </p>
      </div>
      <ThemeButton />
    </header>
    <div
      v-if="state?.indexError"
      class="mt-5 flex items-center gap-3 rounded-md border border-warn/50 bg-card px-4 py-3"
      role="alert"
    >
      <TriangleAlert class="size-5 shrink-0 text-warn" aria-hidden="true" />
      <p class="flex-1 text-sm break-words select-text">
        {{ state.indexError }}. You can start a new index and add your files
        again. The old index is kept under another name.
      </p>
      <Button size="md" @click="resetIndex">Start a new index</Button>
    </div>
    <DropZone class="mt-6 shrink-0" :busy="busy" @choose="choose" />
    <div
      v-if="changed.length > 1"
      class="mt-5 flex shrink-0 items-center justify-between gap-3 text-sm"
    >
      <p>{{ count(changed.length, 'file') }} can be updated.</p>
      <Button variant="outline" size="sm" :disabled="busy" @click="updateAll"
        >Update all</Button
      >
    </div>
    <div
      v-if="files.length"
      class="mt-5 min-h-0 overflow-auto rounded-lg border border-border bg-card"
    >
      <table class="w-full table-fixed text-left">
        <thead class="sticky top-0 z-1 bg-muted text-sm text-muted-foreground">
          <tr>
            <th class="px-4 py-2.5 font-medium">File</th>
            <th class="w-17 py-2.5 font-medium">Type</th>
            <th class="w-24 py-2.5 font-medium">Size</th>
            <th class="w-36 py-2.5 font-medium">Drive</th>
            <th class="w-62 py-2.5 font-medium">Status</th>
            <th class="w-13"><span class="sr-only">Remove</span></th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="f in files" :key="f.id" class="border-t border-border">
            <td class="px-4 py-2">
              <span class="flex items-center gap-2">
                <span class="min-w-0 truncate font-medium" :title="f.path">{{
                  f.name
                }}</span>
                <Button
                  v-if="readable.includes(f)"
                  variant="ghost"
                  size="sm"
                  class="h-7 px-1.5"
                  :aria-label="`Browse the folders of ${f.name}`"
                  @click="((view = 'browse'), browse.openFile(f.id))"
                  >Browse</Button
                >
              </span>
            </td>
            <td class="font-mono text-[13px]">{{ f.type }}</td>
            <td>{{ size(f.size) }}</td>
            <td class="truncate pr-2">{{ drive(f.drive) }}</td>
            <td class="py-1.5 pr-2 text-sm">
              <span
                :class="
                  [
                    'locked',
                    'skipped',
                    'missing',
                    'changed',
                    'failed',
                  ].includes(f.status)
                    ? 'text-warn'
                    : 'text-muted-foreground'
                "
                >{{
                  f.status === 'ready'
                    ? indexed(f)
                    : f.status === 'changed' && f.error
                      ? 'Needs an update'
                      : (words[f.status] ?? f.status)
                }}</span
              >
              <span
                v-if="
                  (f.status === 'failed' || f.status === 'changed') && f.error
                "
                class="block text-[13px] text-muted-foreground"
                >{{ f.error }}</span
              >
              <Button
                v-if="f.status === 'locked' || f.status === 'skipped'"
                variant="ghost"
                size="sm"
                class="h-7 px-1.5"
                @click="asking = f.id"
                >Unlock</Button
              >
              <Button
                v-else-if="f.status === 'changed'"
                variant="ghost"
                size="sm"
                class="h-7 px-1.5"
                @click="attempt(() => api.Update(f.id))"
                >Update</Button
              >
              <Button
                v-else-if="f.status === 'missing'"
                variant="ghost"
                size="sm"
                class="h-7 px-1.5"
                @click="attempt(() => api.Locate(f.id))"
                >Find file</Button
              >
              <Button
                v-else-if="f.status === 'failed'"
                variant="ghost"
                size="sm"
                class="h-7 px-1.5"
                @click="attempt(() => api.Retry(f.id))"
                >Try again</Button
              >
            </td>
            <td>
              <Button
                variant="ghost"
                size="icon"
                class="text-muted-foreground"
                :aria-label="`Remove ${f.name} from OpenPST`"
                title="Remove from OpenPST. The file itself is kept."
                @click="remove(f)"
                ><X
              /></Button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div class="flex-1" />
    <footer class="mt-5 flex shrink-0 items-center gap-4">
      <div class="min-w-0 flex-1 text-sm text-muted-foreground">
        <p class="flex items-center">
          <span class="truncate" :title="state?.settings.indexDir"
            >Search index: {{ state?.settings.indexDir }}</span
          >
          <span class="ml-1.5 shrink-0">{{ place }}</span>
          <Button variant="ghost" size="sm" :disabled="busy" @click="moveIndex"
            >Change</Button
          >
        </p>
        <p class="text-[13px]">
          The index holds text from your emails, so keep it as private as the
          files.
        </p>
      </div>
      <Button
        v-if="ready.length"
        :variant="queued.length ? 'outline' : 'default'"
        @click="view = 'search'"
        >Go to search</Button
      >
      <Button
        v-if="queued.length || !ready.length"
        :disabled="!queued.length || busy"
        @click="index"
        >{{
          state?.running
            ? 'Show progress'
            : queued.length
              ? `Index ${count(queued.length, 'file')}`
              : 'Index files'
        }}</Button
      >
    </footer>
    <IndexFolderDialog
      v-model:open="askFolder"
      :busy="busy"
      @change="moveIndex"
      @start="startIndexing"
    />
  </main>
</template>
