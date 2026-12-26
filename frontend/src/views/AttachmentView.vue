<script setup lang="ts">
import { useEventListener } from '@vueuse/core'
import { ArrowLeft, Save } from 'lucide-vue-next'
import { computed, defineAsyncComponent, ref, shallowRef, watch } from 'vue'
import DocumentView from '@/components/app/DocumentView.vue'
import EmailReader from '@/components/app/EmailReader.vue'
import ImageView from '@/components/app/ImageView.vue'
import SheetView from '@/components/app/SheetView.vue'
import { Button } from '@/components/ui/button'
import { useApp } from '@/composables/useApp'
import { useSaving } from '@/composables/useSaving'
import { date, size } from '@/lib/format'
import { api, message, type Email, type Preview } from '@/services/api'

const PdfPages = defineAsyncComponent(
  () => import('@/components/app/PdfPages.vue'),
)

const { shown, shownIndex, back, view } = useApp()
const { saveOne } = useSaving()
const preview = shallowRef<Preview | null>(null)
const problem = ref('')
const parents = shallowRef<{ email: Email; index: number }[]>([])
let turn = 0

const files = computed(() => shown.value?.attachments ?? [])
const current = computed(() =>
  files.value.find((a) => a.index === shownIndex.value),
)

watch(
  [shown, shownIndex],
  async () => {
    const mine = ++turn
    preview.value = null
    problem.value = ''
    if (!shown.value) return
    try {
      const got = await api.Preview(shown.value.key, shownIndex.value)
      if (mine === turn) preview.value = got
    } catch (cause) {
      if (mine === turn) problem.value = message(cause)
    }
  },
  { immediate: true },
)

/** Shows an attachment of an email that is itself attached. */
function inside(email: Email, index: number) {
  if (!shown.value) return
  parents.value = [
    ...parents.value,
    { email: shown.value, index: shownIndex.value },
  ]
  shown.value = email
  shownIndex.value = index
}

function leave() {
  const parent = parents.value.at(-1)
  if (parent) {
    parents.value = parents.value.slice(0, -1)
    shown.value = parent.email
    shownIndex.value = parent.index
  } else {
    view.value = back.value
  }
}
useEventListener('keydown', (event) => {
  if (event.key === 'Escape' && !event.defaultPrevented) leave()
})
</script>

<template>
  <div v-if="shown && current" class="flex h-full flex-col">
    <header
      class="flex shrink-0 items-center gap-4 border-b border-border bg-card px-4 py-3"
    >
      <Button variant="outline" @click="leave"
        ><ArrowLeft /> Back to email</Button
      >
      <div class="min-w-0 flex-1">
        <h1 class="truncate text-lg font-semibold" :title="current.name">
          {{ current.name }}
        </h1>
        <p class="text-[13px] text-muted-foreground">
          {{ current.type }}, {{ size(current.size) }}
        </p>
      </div>
      <Button @click="saveOne(shown, current)"><Save /> Save attachment</Button>
    </header>
    <div class="flex min-h-0 flex-1">
      <aside
        class="w-70 shrink-0 overflow-y-auto border-r border-border bg-card p-4"
        aria-label="Attachments in this email"
      >
        <h2 class="text-sm font-semibold">In this email</h2>
        <ul class="mt-2.5 space-y-1">
          <li v-for="a in files" :key="a.index">
            <button
              type="button"
              class="w-full rounded-md px-3 py-2 text-left hover:bg-muted aria-current:bg-accent"
              :aria-current="a.index === shownIndex || undefined"
              @click="shownIndex = a.index"
            >
              <span
                class="block truncate text-sm font-medium"
                :title="a.name"
                >{{ a.name }}</span
              >
              <span class="text-[13px] text-muted-foreground"
                >{{ a.type }}, {{ size(a.size) }}</span
              >
            </button>
          </li>
        </ul>
        <p
          class="mt-4 border-t border-border pt-4 text-sm text-muted-foreground"
        >
          From “{{ shown.subject || 'No subject' }}”, sent by
          {{ shown.from.name || shown.from.email || 'an unknown sender'
          }}<template v-if="shown.date"> on {{ date(shown.date) }}</template
          >.
        </p>
      </aside>
      <main class="min-w-0 flex-1 bg-preview">
        <p v-if="problem" class="p-10 text-center select-text" role="alert">
          {{ problem }}
        </p>
        <template v-else-if="preview">
          <PdfPages
            v-if="preview.kind === 'pdf'"
            :key="preview.url"
            :url="preview.url"
            :name="current.name"
          />
          <ImageView
            v-else-if="preview.kind === 'image'"
            :key="preview.url"
            :url="preview.url"
            :name="current.name"
          />
          <SheetView
            v-else-if="preview.kind === 'sheet'"
            :key="shownIndex"
            :sheets="preview.sheets ?? []"
          />
          <DocumentView
            v-else-if="preview.kind === 'document'"
            :blocks="preview.blocks ?? []"
            :more="preview.more"
          />
          <div
            v-else-if="preview.kind === 'text'"
            class="h-full overflow-auto p-6"
            tabindex="0"
          >
            <pre
              class="mx-auto max-w-240 bg-card p-6 font-mono text-[13px] break-words whitespace-pre-wrap shadow-md select-text"
              >{{ preview.text }}</pre>
            <p v-if="preview.more" class="mt-3 text-center text-sm">
              This is only the first part of the file. Save it to see all of it.
            </p>
          </div>
          <EmailReader
            v-else-if="preview.email"
            class="mx-auto max-w-240 bg-card"
            :email="preview.email"
            :find="null"
            @preview="(i) => inside(preview!.email!, i)"
          />
          <p v-else class="px-10 py-16 text-center">{{ preview.reason }}</p>
        </template>
        <p v-else class="p-10 text-center text-muted-foreground">
          Opening the attachment
        </p>
      </main>
    </div>
  </div>
</template>
