<script setup lang="ts">
import {
  Ellipsis,
  Info,
  LockOpen,
  Paperclip,
  ShieldAlert,
  ShieldCheck,
  TriangleAlert,
} from 'lucide-vue-next'
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuPortal,
  DropdownMenuRoot,
  DropdownMenuTrigger,
  TabsContent,
  TabsList,
  TabsRoot,
  TabsTrigger,
} from 'reka-ui'
import { computed, ref, shallowRef, useTemplateRef, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { useSaving } from '@/composables/useSaving'
import { count, dateTime, size } from '@/lib/format'
import type { Email, Property } from '@/services/api'
import EmailBody from './EmailBody.vue'
import MarkedText from './MarkedText.vue'
import PropertyDialog from './PropertyDialog.vue'
import PropertyPanel from './PropertyPanel.vue'

const props = defineProps<{ email: Email; find: RegExp | null }>()
const emit = defineEmits<{ preview: [index: number] }>()
const { saveOne, saveAll, open, exportProperties } = useSaving()
const tab = ref('message')
const everyone = ref(false)
const scroller = useTemplateRef<HTMLElement>('scroller')

const people = computed(() =>
  [
    { label: 'To', list: props.email.to ?? [] },
    { label: 'Cc', list: props.email.cc ?? [] },
    { label: 'Bcc', list: props.email.bcc ?? [] },
  ].filter((p) => p.list.length),
)
const hidden = ref(false) // show attachments that Outlook hides
const all = computed(() => props.email.attachments ?? [])
const files = computed(() => all.value.filter((a) => hidden.value || !a.hidden))
const secret = computed(() => all.value.filter((a) => a.hidden).length)
const about = shallowRef<{ title: string; rows: Property[] } | null>(null)
const security = computed(() => {
  const s = props.email.security
  if (!s) return []
  const who = [s.signer, s.email && `<${s.email}>`].filter(Boolean).join(' ')
  const lines = []
  if (s.problem) lines.push({ good: false, text: s.problem })
  else if (s.signed)
    lines.push({
      good: true,
      text: `Signed by ${who || 'the sender'}. The email has not been changed since.`,
    })
  if (s.encrypted && !s.problem)
    lines.push({
      good: true,
      text: 'This email is encrypted. It was opened with a certificate on this PC.',
      open: true,
    })
  return lines
})
const empty = computed(
  () =>
    !props.email.html &&
    !props.email.text.trim() &&
    !!props.email.details?.length,
)

watch(
  () => props.email.key,
  () => {
    everyone.value = hidden.value = false
    about.value = null
    scroller.value?.scrollTo(0, 0)
  },
)
const item =
  'cursor-pointer rounded px-3 py-2 text-sm outline-none data-[highlighted]:bg-accent'
const triggerClass =
  'h-10 shrink-0 border-b-[3px] border-transparent text-sm font-medium @md:text-[15px] text-muted-foreground hover:text-foreground data-[state=active]:border-primary data-[state=active]:text-foreground'
</script>

<template>
  <article
    class="flex h-full min-w-0 flex-col"
    :aria-label="email.subject || 'Email'"
  >
    <TabsRoot v-model="tab" class="flex min-h-0 flex-1 flex-col gap-0">
      <header class="@container shrink-0 border-b border-border px-6 pt-2.5">
        <h1
          class="max-h-32 overflow-y-auto text-[22px] leading-snug font-semibold break-words select-text"
        >
          <MarkedText :text="email.subject || 'No subject'" :find="find" />
        </h1>
        <div
          v-if="email.kind !== 'contact' && email.kind !== 'note'"
          class="mt-1.5 flex flex-wrap items-baseline justify-between gap-x-4"
        >
          <p class="min-w-0 break-words select-text">
            <span class="font-medium">{{
              email.from.name || email.from.email || 'Unknown sender'
            }}</span>
            <span
              v-if="email.from.name && email.from.email"
              class="ml-1.5 text-muted-foreground"
            >
              {{ email.from.email }}</span
            >
          </p>
          <time class="shrink-0 text-sm text-muted-foreground">{{
            dateTime(email.date)
          }}</time>
        </div>
        <button
          v-if="people.length"
          type="button"
          class="mt-1.5 block max-w-full text-left text-sm text-muted-foreground"
          :class="everyone ? '' : 'truncate'"
          :aria-expanded="everyone"
          title="Show full addresses"
          @click="everyone = !everyone"
        >
          <span
            v-for="p in people"
            :key="p.label"
            :class="everyone ? 'block break-words' : 'mr-3'"
            >{{ p.label }}
            {{
              p.list
                .map((a) =>
                  everyone && a.name && a.email && a.name !== a.email
                    ? `${a.name} <${a.email}>`
                    : a.name || a.email,
                )
                .join(', ')
            }}</span
          >
        </button>
        <TabsList
          class="mt-2 flex h-10 gap-3.5 overflow-x-auto [scrollbar-width:none] @md:gap-6"
        >
          <TabsTrigger value="message" :class="triggerClass"
            >Message</TabsTrigger
          >
          <TabsTrigger value="people" :class="triggerClass"
            >Recipients</TabsTrigger
          >
          <TabsTrigger value="headers" :class="triggerClass"
            >Headers</TabsTrigger
          >
          <TabsTrigger value="properties" :class="triggerClass"
            >Properties</TabsTrigger
          >
        </TabsList>
      </header>
      <div ref="scroller" class="min-h-0 flex-1 overflow-auto px-6 py-4">
        <TabsContent value="message" class="space-y-3.5 text-[15px]">
          <p
            v-if="email.problems?.length"
            class="flex gap-2 rounded-md border border-warn/40 px-3 py-2 text-sm text-warn"
          >
            <TriangleAlert class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
            <span
              >Part of this email is damaged in the file, so some of it may be
              missing or wrong.</span
            >
          </p>
          <p
            v-for="(line, i) in security"
            :key="i"
            class="flex gap-2 rounded-md border px-3 py-2 text-sm break-words select-text"
            :class="line.good ? 'border-border' : 'border-warn/40 text-warn'"
          >
            <component
              :is="line.open ? LockOpen : line.good ? ShieldCheck : ShieldAlert"
              class="mt-0.5 size-4 shrink-0"
              :class="line.good && 'text-primary'"
              aria-hidden="true"
            />
            <span class="min-w-0">{{ line.text }}</span>
          </p>
          <p
            v-for="n in email.notices"
            :key="n"
            class="flex gap-2 px-3 text-sm break-words text-muted-foreground select-text"
          >
            <Info class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
            <span class="min-w-0">{{ n }}</span>
          </p>
          <p
            v-if="email.blocked"
            class="rounded-md bg-background px-3 py-2 text-sm"
          >
            Remote images and scripts are blocked in this email.
          </p>
          <dl
            v-if="email.details?.length"
            class="grid grid-cols-[minmax(110px,170px)_minmax(0,1fr)] gap-x-4 gap-y-1.5 rounded-md border border-border px-4 py-3 text-sm select-text"
          >
            <template v-for="(d, i) in email.details" :key="i">
              <dt class="text-muted-foreground">{{ d.name }}</dt>
              <dd class="break-words whitespace-pre-wrap">
                <MarkedText :text="d.value" :find="find" />
              </dd>
            </template>
          </dl>
          <EmailBody
            v-if="!empty"
            :key="email.key"
            :email="email"
            :find="find"
          />
        </TabsContent>
        <TabsContent value="people">
          <table
            v-if="email.people?.length"
            class="w-full table-fixed text-left text-sm select-text"
          >
            <thead class="text-muted-foreground">
              <tr>
                <th class="w-36 py-1.5 font-medium">Type</th>
                <th class="py-1.5 font-medium">Name</th>
                <th class="py-1.5 font-medium">Address</th>
                <th class="w-26"><span class="sr-only">More</span></th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="(p, i) in email.people"
                :key="i"
                class="h-9 border-t border-border"
              >
                <td>{{ p.role }}</td>
                <td class="py-1 pr-3 break-words">{{ p.name }}</td>
                <td class="py-1 pr-3 break-all">{{ p.email }}</td>
                <td class="text-right">
                  <Button
                    v-if="p.properties?.length"
                    variant="ghost"
                    size="sm"
                    class="h-7 px-1.5"
                    :aria-label="`Properties of ${p.name || p.email}`"
                    @click="
                      about = {
                        title: p.name || p.email || 'Recipient',
                        rows: p.properties,
                      }
                    "
                    >Properties</Button
                  >
                </td>
              </tr>
            </tbody>
          </table>
          <p v-else class="text-muted-foreground">
            No sender or recipient is stored with this item.
          </p>
        </TabsContent>
        <TabsContent value="headers">
          <pre
            v-if="email.headers"
            class="font-mono text-[13px] break-all whitespace-pre-wrap select-text"
            >{{ email.headers }}</pre>
          <p v-else class="text-muted-foreground">
            No internet headers were saved with this email. That is normal for
            sent emails and emails inside one company.
          </p>
        </TabsContent>
        <TabsContent value="properties" class="h-full min-h-60">
          <PropertyPanel
            class="h-full"
            :rows="email.properties ?? []"
            @save="exportProperties(email)"
          />
        </TabsContent>
      </div>
    </TabsRoot>
    <section
      v-if="all.length"
      class="shrink-0 border-t border-border bg-muted px-6 py-3.5"
      aria-label="Attachments"
    >
      <div class="flex h-8 items-center justify-between">
        <h2 class="flex items-center gap-2 text-sm font-semibold">
          <Paperclip class="size-4" aria-hidden="true" />
          {{ count(files.length, 'attachment') }}
        </h2>
        <div>
          <Button
            v-if="secret"
            variant="ghost"
            size="sm"
            :aria-pressed="hidden"
            title="Outlook does not list these, for example pictures in the text"
            @click="hidden = !hidden"
            >{{ hidden ? 'Hide' : 'Show' }} {{ count(secret) }} hidden</Button
          >
          <Button
            v-if="files.length > 1"
            variant="ghost"
            size="sm"
            @click="saveAll(email, hidden)"
            >Save all</Button
          >
        </div>
      </div>
      <ul class="mt-1.5 max-h-44 space-y-1.5 overflow-auto">
        <li
          v-for="a in files"
          :key="a.index"
          class="flex h-11 items-center gap-3 rounded-md border border-border bg-card pr-2 pl-3"
        >
          <span class="w-11 shrink-0 font-mono text-xs text-primary">{{
            a.type
          }}</span>
          <span
            class="min-w-0 flex-1 truncate text-sm font-medium"
            :title="a.name"
            ><MarkedText :text="a.name" :find="find"
          /></span>
          <span class="text-[13px] whitespace-nowrap text-muted-foreground"
            ><template v-if="a.hidden">Hidden, </template
            >{{ a.link ? 'Link only' : size(a.size) }}</span
          >
          <Button
            v-if="a.preview"
            variant="ghost"
            size="sm"
            :aria-label="`${a.preview === 'email' ? 'Open' : 'Preview'} ${a.name}`"
            @click="emit('preview', a.index)"
            >{{ a.preview === 'email' ? 'Open' : 'Preview' }}</Button
          >
          <Button
            v-if="!a.link"
            variant="ghost"
            size="sm"
            :aria-label="`Save ${a.name}`"
            @click="saveOne(email, a)"
            >Save</Button
          >
          <DropdownMenuRoot>
            <DropdownMenuTrigger as-child>
              <Button
                variant="ghost"
                size="icon"
                :aria-label="`More for ${a.name}`"
                ><Ellipsis
              /></Button>
            </DropdownMenuTrigger>
            <DropdownMenuPortal>
              <DropdownMenuContent
                align="end"
                :side-offset="4"
                class="z-50 min-w-48 rounded-md border border-edge bg-popover p-1 shadow-lg"
              >
                <template v-if="!a.link">
                  <DropdownMenuItem
                    :class="item"
                    @select="open(email, a, false)"
                    >Open in its app</DropdownMenuItem
                  >
                  <DropdownMenuItem :class="item" @select="open(email, a, true)"
                    >Open with</DropdownMenuItem
                  >
                </template>
                <DropdownMenuItem
                  :class="item"
                  @select="about = { title: a.name, rows: a.properties ?? [] }"
                  >Properties</DropdownMenuItem
                >
              </DropdownMenuContent>
            </DropdownMenuPortal>
          </DropdownMenuRoot>
        </li>
      </ul>
    </section>
    <PropertyDialog :of="about" @close="about = null" />
  </article>
</template>
