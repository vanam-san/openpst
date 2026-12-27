<script setup lang="ts">
import { useDebounceFn, useEventListener } from '@vueuse/core'
import { Paperclip, Search, X } from 'lucide-vue-next'
import { computed, onMounted, ref, useTemplateRef, watch } from 'vue'
import EmailPane from '@/components/app/EmailPane.vue'
import FilePanel from '@/components/app/FilePanel.vue'
import FilterButton from '@/components/app/FilterButton.vue'
import LongList from '@/components/app/LongList.vue'
import RowMenu from '@/components/app/RowMenu.vue'
import ScreenNav from '@/components/app/ScreenNav.vue'
import SearchRow from '@/components/app/SearchRow.vue'
import ThemeButton from '@/components/app/ThemeButton.vue'
import { Button } from '@/components/ui/button'
import { useApp } from '@/composables/useApp'
import { useSearch } from '@/composables/useSearch'
import { count, date, fromField, percent } from '@/lib/format'
import { kinds } from '@/lib/kinds'
import { rowHeight } from '@/lib/scroll'

const { files, ready, queued, view, attempt, preview } = useApp()
const s = useSearch()
const { filters, unselected, total, selected, email, busy, find } = s
const input = useTemplateRef<HTMLInputElement>('input')
const list = useTemplateRef<InstanceType<typeof LongList>>('list')
const version = ref(0)

const ids = computed(() => ready.value.map((f) => f.id))
const chosen = computed(() =>
  ids.value.filter((id) => !unselected.value.includes(id)),
)
const names = computed(() => new Map(files.value.map((f) => [f.id, f.name])))

async function search() {
  s.searched.value = library.value
  await s.run(ids.value)
  version.value++
}
/** Searches again after files were added, indexed or removed. What the user reads stays open. */
async function follow() {
  await attempt(s.loadFolders)
  s.searched.value = library.value
  await s.run(ids.value, true)
}
const library = computed(() =>
  ready.value.map((f) => `${f.id}:${f.emails}:${f.others}`).join(),
)
const others = computed(() => ready.value.some((f) => f.others))
const words = computed(
  () =>
    kinds[filters.kind || (others.value ? '' : 'email')] ?? {
      one: 'item',
      many: 'items',
    },
)
const typed = useDebounceFn(search, 180)

watch(() => [filters.text, filters.sender, filters.recipient], typed)
watch(
  () => [
    filters.from,
    filters.until,
    filters.files,
    filters.oldest,
    filters.folder,
    filters.kind,
  ],
  search,
)
watch(unselected, search)
watch(library, follow)
onMounted(async () => {
  input.value?.focus()
  // Coming back from another screen keeps the results, unless the files have changed.
  if (s.searched.value !== library.value || !total.value) await follow()
})

useEventListener('keydown', (event) => {
  if (event.ctrlKey && event.key.toLowerCase() === 'f') {
    event.preventDefault()
    input.value?.focus()
    input.value?.select()
  }
})

const people = computed(() => {
  const parts = []
  if (filters.sender) parts.push(`From: ${filters.sender}`)
  if (filters.recipient) parts.push(`To: ${filters.recipient}`)
  return parts.join(', ') || 'Sender: anyone'
})
const dates = computed(() => {
  const from = filters.from && date(fromField(filters.from))
  const until = filters.until && date(fromField(filters.until))
  if (from && until) return `${from} – ${until}`
  if (from) return `Since ${from}`
  return until ? `Until ${until}` : 'Date'
})
const field =
  'mt-1 h-10 w-full rounded-md border border-input bg-card px-2.5 text-[15px]'
</script>

<template>
  <div class="flex h-full flex-col bg-card">
    <header
      class="flex shrink-0 items-center gap-2.5 border-b border-border px-4 py-3"
      role="search"
    >
      <ScreenNav />
      <div class="relative min-w-0 flex-1">
        <Search
          class="pointer-events-none absolute top-3 left-3 size-5 text-muted-foreground"
          aria-hidden="true"
        />
        <input
          ref="input"
          v-model="filters.text"
          type="text"
          class="h-11 w-full rounded-md border border-input bg-card pr-10 pl-10 placeholder:text-muted-foreground"
          placeholder="Search subjects, messages and attachment names"
          aria-label="Search emails"
          title='Use quotes for an exact phrase and a minus sign to leave a word out: "service agreement" -draft'
          autocomplete="off"
          spellcheck="false"
          @keydown.down.prevent="(list?.focus(), s.open(Math.max(0, selected)))"
          @keydown.enter="search"
          @keydown.esc="filters.text = ''"
        />
        <Button
          v-if="filters.text"
          variant="ghost"
          size="icon"
          class="absolute top-1.5 right-1.5"
          aria-label="Clear search"
          @click="((filters.text = ''), input?.focus())"
          ><X
        /></Button>
      </div>
      <FilterButton
        :label="people"
        title="People"
        :active="!!(filters.sender || filters.recipient)"
        @clear="filters.sender = filters.recipient = ''"
      >
        <label class="block text-sm font-medium"
          >Sender’s name or address<input
            v-model="filters.sender"
            type="text"
            :class="field"
        /></label>
        <label class="mt-3 block text-sm font-medium"
          >Recipient’s name or address<input
            v-model="filters.recipient"
            type="text"
            :class="field"
        /></label>
      </FilterButton>
      <FilterButton
        :label="dates"
        title="Date"
        :active="!!(filters.from || filters.until)"
        @clear="filters.from = filters.until = ''"
      >
        <label class="block text-sm font-medium"
          >From<input
            v-model="filters.from"
            type="date"
            :max="filters.until || undefined"
            :class="field"
        /></label>
        <label class="mt-3 block text-sm font-medium"
          >Until<input
            v-model="filters.until"
            type="date"
            :min="filters.from || undefined"
            :class="field"
        /></label>
      </FilterButton>
      <Button
        variant="outline"
        :aria-pressed="filters.files"
        @click="filters.files = !filters.files"
        ><Paperclip /> Has attachment</Button
      >
      <ThemeButton />
    </header>
    <button
      v-if="queued.length"
      type="button"
      class="shrink-0 border-b border-border bg-accent px-4 py-1.5 text-left text-sm"
      @click="view = 'indexing'"
    >
      {{ count(queued.length, 'file is', 'files are') }} still being indexed ({{
        percent(
          queued.reduce((n, f) => n + f.done, 0),
          queued.reduce((n, f) => n + f.total, 0),
        )
      }}%).
      <span class="font-medium text-primary underline">Show progress</span>
    </button>
    <div
      class="grid min-h-0 flex-1 grid-cols-[clamp(200px,22%,285px)_clamp(260px,31%,398px)_minmax(0,1fr)]"
    >
      <FilePanel class="border-r border-border" />
      <section
        class="flex min-h-0 min-w-0 flex-col border-r border-border"
        aria-label="Results"
      >
        <div
          class="flex h-12 shrink-0 items-center justify-between border-b border-border pr-2 pl-4"
        >
          <p
            class="min-w-0 truncate text-[15px] font-semibold"
            aria-live="polite"
          >
            {{ count(total, words.one, words.many) }}
            <span v-if="busy" class="text-sm font-normal text-muted-foreground"
              >Searching</span
            >
          </p>
          <select
            v-if="others || filters.kind"
            v-model="filters.kind"
            class="ml-auto h-8 rounded-md border border-border bg-card px-1.5 text-sm"
            aria-label="Kind of item"
          >
            <option value="">Everything</option>
            <option v-for="(k, id) in kinds" :key="id" :value="id">
              {{ k.many.charAt(0).toUpperCase() + k.many.slice(1) }}
            </option>
          </select>
          <Button
            variant="ghost"
            size="sm"
            :title="filters.oldest ? 'Show newest first' : 'Show oldest first'"
            @click="filters.oldest = !filters.oldest"
            >{{ filters.oldest ? 'Oldest first' : 'Newest first' }}</Button
          >
        </div>
        <div class="min-h-0 flex-1">
          <RowMenu v-if="total" :email="s.emailLoading.value ? null : email"
            ><LongList
              ref="list"
              :total="total"
              :selected="selected"
              :row-height="rowHeight"
              :label="count(total, words.one, words.many)"
              :version="version"
              @open="s.open"
              @need="s.load"
              v-slot="{ position }"
            >
              <SearchRow
                :row="s.row(position)"
                :file="names.get(s.row(position)?.source ?? 0) ?? ''"
                :find="find"
              /> </LongList
          ></RowMenu>
          <div
            v-else-if="!busy"
            class="px-6 py-10 text-center text-muted-foreground"
          >
            <template v-if="s.problem.value"
              ><p class="text-foreground">The search didn’t work</p>
              <p class="mt-1 text-sm select-text">
                {{ s.problem.value }}
              </p></template
            >
            <p v-else-if="!ready.length">
              No files are indexed yet. Add a file to search it.
            </p>
            <p v-else-if="!chosen.length">
              Select at least one file on the left to search it.
            </p>
            <template v-else-if="s.filtered.value">
              <p class="text-foreground">Nothing matches</p>
              <p class="mt-1 text-sm">Try fewer words, or search more files.</p>
              <Button variant="outline" size="md" class="mt-4" @click="s.clear"
                >Clear search and filters</Button
              >
            </template>
            <p v-else>These files hold no emails.</p>
          </div>
        </div>
      </section>
      <EmailPane
        :email="email"
        :problem="s.emailProblem.value"
        :loading="s.emailLoading.value"
        :hint="total ? 'Select an email to read it.' : ''"
        :find="find"
        @preview="(e, i) => preview(e, i, 'search')"
      />
    </div>
  </div>
</template>
