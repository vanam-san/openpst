<script setup lang="ts">
import { useDebounceFn } from '@vueuse/core'
import {
  ArrowDown,
  ArrowUp,
  ChevronDown,
  Columns3,
  Download,
  Info,
  Paperclip,
  PanelTop,
} from 'lucide-vue-next'
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuPortal,
  DropdownMenuRoot,
  DropdownMenuTrigger,
  SplitterGroup,
  SplitterPanel,
  SplitterResizeHandle,
} from 'reka-ui'
import { computed, onMounted, ref, watch } from 'vue'
import EmailPane from '@/components/app/EmailPane.vue'
import FolderTree from '@/components/app/FolderTree.vue'
import KindIcon from '@/components/app/KindIcon.vue'
import LongList from '@/components/app/LongList.vue'
import PropertyPanel from '@/components/app/PropertyPanel.vue'
import RowMenu from '@/components/app/RowMenu.vue'
import ScreenNav from '@/components/app/ScreenNav.vue'
import ThemeButton from '@/components/app/ThemeButton.vue'
import { Button } from '@/components/ui/button'
import { useApp } from '@/composables/useApp'
import { useBrowse } from '@/composables/useBrowse'
import { useExport } from '@/composables/useExport'
import { useSaving } from '@/composables/useSaving'
import { count, date, dateTime, size } from '@/lib/format'
import { api } from '@/services/api'

const { state, readable, attempt, preview } = useApp()
const { target } = useExport()
const { saveTable } = useSaving()
const b = useBrowse()
const { source, folder, how, all, total, selected, email, info, busy } = b
const filter = ref(how.value.filter)
const panel = ref(localStorage.getItem('openpst-info') !== 'closed')

const classic = computed(() => state.value?.settings.layout === 'classic')
const file = computed(() => readable.value.find((f) => f.id === source.value))

function setLayout(layout: string) {
  if (state.value)
    state.value = {
      ...state.value,
      settings: { ...state.value.settings, layout },
    }
  void attempt(() => api.SetLayout(layout))
}
function togglePanel() {
  panel.value = !panel.value
  localStorage.setItem('openpst-info', panel.value ? 'open' : 'closed')
}

const apply = useDebounceFn(() => {
  if (how.value.filter === filter.value) return
  how.value = { ...how.value, filter: filter.value }
  void b.list()
}, 180)
watch(filter, apply)
watch(folder, () => (filter.value = ''))
watch(() => readable.value.map((f) => f.id).join(), b.start)
onMounted(b.start)

const columns = [
  { id: 'subject', text: 'Subject' },
  { id: 'from', text: 'From' },
  { id: 'to', text: 'To' },
  { id: 'cc', text: 'Cc' },
  { id: 'date', text: 'Date' },
  { id: 'size', text: 'Size' },
]
const grid =
  'grid grid-cols-[34px_minmax(0,3fr)_minmax(0,2fr)_minmax(0,2fr)_142px_62px] items-center gap-x-3 @4xl:grid-cols-[34px_minmax(0,3fr)_minmax(0,2fr)_minmax(0,2fr)_minmax(0,1fr)_142px_62px]'
const item =
  'cursor-pointer rounded px-3 py-2 text-sm outline-none data-[highlighted]:bg-accent'
const handle =
  'relative bg-border transition-colors hover:bg-primary data-[state=drag]:bg-primary data-[orientation=horizontal]:w-1 data-[orientation=vertical]:h-1'
</script>

<template>
  <div class="flex h-full flex-col bg-card">
    <header
      class="flex shrink-0 items-center gap-2.5 border-b border-border px-4 py-3"
    >
      <ScreenNav />
      <select
        class="h-11 min-w-0 flex-1 truncate rounded-md border border-input bg-card px-3"
        aria-label="File to browse"
        :value="source"
        @change="b.openFile(Number(($event.target as HTMLSelectElement).value))"
      >
        <option v-for="f in readable" :key="f.id" :value="f.id">
          {{ f.name }}
        </option>
      </select>
      <Button
        variant="outline"
        :aria-pressed="panel"
        title="Show everything stored with the selected folder or email"
        @click="togglePanel"
        ><Info /> Information</Button
      >
      <Button
        variant="outline"
        :title="
          classic
            ? 'Change to the default layout: the email below the list'
            : 'Change to the classic layout: three columns'
        "
        @click="setLayout(classic ? 'default' : 'classic')"
        ><Columns3 v-if="classic" /><PanelTop v-else /> Layout</Button
      >
      <DropdownMenuRoot>
        <DropdownMenuTrigger as-child>
          <Button variant="outline" :disabled="!folder"
            ><Download /> Export <ChevronDown
          /></Button>
        </DropdownMenuTrigger>
        <DropdownMenuPortal>
          <DropdownMenuContent
            align="end"
            :side-offset="4"
            class="z-50 min-w-64 rounded-md border border-edge bg-popover p-1 shadow-lg"
          >
            <DropdownMenuItem
              :class="item"
              @select="
                target = { source, folder: folder!.id, name: folder!.name }
              "
              >This folder</DropdownMenuItem
            >
            <DropdownMenuItem
              :class="item"
              @select="target = { source, folder: 0, name: file?.name ?? '' }"
              >The whole file</DropdownMenuItem
            >
          </DropdownMenuContent>
        </DropdownMenuPortal>
      </DropdownMenuRoot>
      <ThemeButton />
    </header>
    <div
      v-if="!readable.length"
      class="flex flex-1 items-center justify-center px-10 text-center text-muted-foreground"
    >
      Add an Outlook data file (PST or OST) to browse its folders.
    </div>
    <SplitterGroup
      v-else
      direction="horizontal"
      auto-save-id="openpst-browse"
      class="min-h-0 flex-1"
    >
      <SplitterPanel :default-size="23" :min-size="15" :max-size="45">
        <SplitterGroup direction="vertical" auto-save-id="openpst-left">
          <SplitterPanel id="tree" :order="1" :default-size="55" :min-size="20">
            <FolderTree class="h-full" />
          </SplitterPanel>
          <template v-if="panel">
            <SplitterResizeHandle :class="handle" aria-label="Resize" />
            <SplitterPanel
              id="info"
              :order="2"
              :default-size="45"
              :min-size="25"
            >
              <section
                class="flex h-full flex-col px-3 pt-2 pb-1"
                aria-label="Information"
              >
                <h2
                  class="shrink-0 truncate pb-1.5 text-sm font-semibold"
                  :title="info?.title"
                >
                  {{ info?.title ?? 'Information' }}
                </h2>
                <PropertyPanel
                  v-if="info"
                  class="flex-1"
                  narrow
                  :rows="info.rows"
                  @save="saveTable(info.title, info.rows)"
                />
              </section>
            </SplitterPanel>
          </template>
        </SplitterGroup>
      </SplitterPanel>
      <SplitterResizeHandle :class="handle" aria-label="Resize" />
      <SplitterPanel :default-size="77">
        <SplitterGroup
          :key="String(classic)"
          :direction="classic ? 'horizontal' : 'vertical'"
          :auto-save-id="classic ? 'openpst-classic' : 'openpst-default'"
        >
          <SplitterPanel :default-size="classic ? 38 : 40" :min-size="20">
            <section class="@container flex h-full flex-col" aria-label="Items">
              <div
                class="flex shrink-0 items-center gap-x-3 border-b border-border px-4"
                :class="classic ? 'flex-wrap gap-y-1 py-2' : 'h-12'"
              >
                <p
                  class="min-w-0 flex-1 truncate text-[15px] font-semibold"
                  aria-live="polite"
                  :title="folder?.path"
                >
                  {{ folder?.name }}
                  <span class="text-sm font-normal text-muted-foreground"
                    ><template v-if="how.filter"
                      >{{ count(total) }} of </template
                    >{{ count(all, 'item') }}</span
                  >
                </p>
                <select
                  v-if="classic"
                  class="h-8 rounded-md border border-border bg-card px-1.5 text-sm"
                  aria-label="Sort by"
                  :value="how.sort"
                  @change="b.sort(($event.target as HTMLSelectElement).value)"
                >
                  <option v-for="c in columns" :key="c.id" :value="c.id">
                    {{ c.text }}
                  </option>
                </select>
                <Button
                  v-if="classic"
                  variant="ghost"
                  size="icon"
                  aria-label="Turn the order around"
                  title="Turn the order around"
                  @click="b.sort(how.sort)"
                  ><ArrowUp v-if="how.up" /><ArrowDown v-else
                /></Button>
                <input
                  v-model="filter"
                  type="search"
                  :class="classic ? 'w-full' : 'w-52'"
                  class="h-8 min-w-20 shrink rounded-md border border-input bg-card px-2.5 text-sm placeholder:text-muted-foreground"
                  placeholder="Filter this folder"
                  aria-label="Filter this folder by subject, sender or recipient"
                />
              </div>
              <div
                v-if="!classic"
                class="shrink-0 overflow-hidden border-b border-border bg-muted px-4 text-sm text-muted-foreground [scrollbar-gutter:stable]"
                :class="grid"
              >
                <span />
                <button
                  v-for="c in columns"
                  :key="c.id"
                  type="button"
                  class="h-8 min-w-0 items-center gap-1 text-left font-medium hover:text-foreground"
                  :class="c.id === 'cc' ? 'hidden @4xl:flex' : 'flex'"
                  :aria-label="`Sort by ${c.text.toLowerCase()}`"
                  :aria-pressed="how.sort === c.id"
                  @click="b.sort(c.id)"
                >
                  {{ c.text }}
                  <template v-if="how.sort === c.id"
                    ><ArrowUp v-if="how.up" class="size-3.5" /><ArrowDown
                      v-else
                      class="size-3.5"
                  /></template>
                </button>
              </div>
              <div class="min-h-0 flex-1">
                <RowMenu
                  v-if="total"
                  :email="b.emailLoading.value ? null : email"
                  ><LongList
                    v-slot="{ position }"
                    :total="total"
                    :selected="selected"
                    :row-height="classic ? 60 : 32"
                    :label="count(total, 'item')"
                    :version="b.version.value"
                    @open="b.open"
                    @need="b.load"
                  >
                    <template
                      v-for="r in [b.row(position)]"
                      :key="r?.id ?? 'empty'"
                    >
                      <div
                        v-if="!r"
                        class="mt-2.5 h-3 w-3/5 rounded bg-track"
                        aria-label="Loading"
                      />
                      <div
                        v-else-if="classic"
                        class="pt-2"
                        :class="r.unread && 'font-semibold'"
                      >
                        <div class="flex items-center gap-2">
                          <KindIcon :kind="r.kind" />
                          <span class="min-w-0 flex-1 truncate">{{
                            r.from || r.to || 'Unknown sender'
                          }}</span>
                          <span
                            v-if="r.importance === 2"
                            class="font-bold text-destructive"
                            aria-label="High importance"
                            >!</span
                          >
                          <Paperclip
                            v-if="r.files"
                            class="size-3.5 text-muted-foreground"
                            aria-label="Has attachments"
                          />
                          <span class="font-normal text-muted-foreground">{{
                            date(r.date)
                          }}</span>
                        </div>
                        <div class="truncate">
                          <span v-if="r.unread" class="sr-only">Unread: </span
                          >{{ r.subject || 'No subject' }}
                        </div>
                      </div>
                      <div
                        v-else
                        class="h-full"
                        :class="[grid, r.unread && 'font-semibold']"
                      >
                        <span class="flex items-center gap-1">
                          <KindIcon :kind="r.kind" />
                          <Paperclip
                            v-if="r.files"
                            class="size-3.5 text-muted-foreground"
                            aria-label="Has attachments"
                          />
                        </span>
                        <span class="truncate"
                          ><span v-if="r.unread" class="sr-only">Unread: </span
                          ><span
                            v-if="r.importance === 2"
                            class="mr-1 font-bold text-destructive"
                            aria-label="High importance"
                            >!</span
                          >{{ r.subject || 'No subject' }}</span
                        >
                        <span class="truncate">{{ r.from }}</span>
                        <span class="truncate">{{ r.to }}</span>
                        <span class="hidden truncate @4xl:block">{{
                          r.cc
                        }}</span>
                        <span class="truncate font-normal">{{
                          dateTime(r.date)
                        }}</span>
                        <span
                          class="truncate font-normal text-muted-foreground"
                          >{{ r.size ? size(r.size) : '' }}</span
                        >
                      </div>
                    </template>
                  </LongList></RowMenu
                >
                <p
                  v-else-if="b.problem.value"
                  class="px-6 py-8 text-center text-sm select-text"
                  role="alert"
                >
                  {{ b.problem.value }}
                </p>
                <p
                  v-else-if="!busy"
                  class="px-6 py-8 text-center text-sm text-muted-foreground"
                >
                  {{
                    how.filter ? 'Nothing matches.' : 'This folder is empty.'
                  }}
                </p>
              </div>
            </section>
          </SplitterPanel>
          <SplitterResizeHandle :class="handle" aria-label="Resize" />
          <SplitterPanel :default-size="classic ? 62 : 60" :min-size="25">
            <EmailPane
              class="h-full"
              :email="email"
              :problem="b.emailProblem.value"
              :loading="b.emailLoading.value"
              :hint="total ? 'Select an item to read it.' : ''"
              :find="null"
              @preview="(e, i) => preview(e, i, 'browse')"
            />
          </SplitterPanel>
        </SplitterGroup>
      </SplitterPanel>
    </SplitterGroup>
  </div>
</template>
