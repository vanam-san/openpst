<script setup lang="ts">
import { Table2 } from 'lucide-vue-next'
import { computed, ref, useTemplateRef, watch } from 'vue'
import { Button } from '@/components/ui/button'
import type { Property } from '@/services/api'

const props = defineProps<{ rows: Property[]; narrow?: boolean }>()
const emit = defineEmits<{ save: [] }>()
const looking = ref('')
const chosen = ref(-1) // place in shown
const list = useTemplateRef<HTMLElement>('list')

const shown = computed(() => {
  const text = looking.value.trim().toLowerCase()
  if (!text) return props.rows
  return props.rows.filter((p) =>
    `${p.name}\n${p.tag}\n${p.value}`.toLowerCase().includes(text),
  )
})
const groups = computed(() => {
  const out = new Map<string, { p: Property; i: number }[]>()
  shown.value.forEach((p, i) => {
    const name = p.group || 'Other'
    const group = out.get(name)
    if (group) group.push({ p, i })
    else out.set(name, [{ p, i }])
  })
  return [...out].map(([name, items]) => ({ name, items }))
})
const order = computed(() =>
  groups.value.flatMap((g) => g.items.map((x) => x.i)),
)
const about = computed(() => shown.value[chosen.value])

watch([() => props.rows, looking], () => (chosen.value = -1))

function key(event: KeyboardEvent) {
  const step = { ArrowDown: 1, ArrowUp: -1 }[event.key]
  if (!step || !order.value.length) return
  event.preventDefault()
  const at = order.value.indexOf(chosen.value) + step
  chosen.value =
    order.value[Math.max(0, Math.min(order.value.length - 1, at))] ?? -1
  list.value
    ?.querySelector(`[data-place="${chosen.value}"]`)
    ?.scrollIntoView({ block: 'nearest' })
}
</script>

<template>
  <div class="flex min-h-0 flex-col">
    <div class="flex shrink-0 items-center gap-2 pb-2">
      <input
        v-model="looking"
        type="search"
        class="h-8 min-w-0 flex-1 rounded-md border border-input bg-card px-2.5 text-sm placeholder:text-muted-foreground"
        placeholder="Find a property"
        aria-label="Find a property"
      />
      <Button
        variant="ghost"
        size="sm"
        title="Save these properties as a table (CSV)"
        :disabled="!rows.length"
        @click="emit('save')"
        ><Table2 /> {{ narrow ? 'CSV' : 'Save as CSV' }}</Button
      >
    </div>
    <div
      ref="list"
      class="min-h-0 flex-1 overflow-y-auto rounded-md border border-border text-sm select-text"
      role="listbox"
      tabindex="0"
      aria-label="Properties"
      @keydown="key"
    >
      <section
        v-for="g in groups"
        :key="g.name"
        role="group"
        :aria-label="g.name"
      >
        <h3
          class="sticky top-0 bg-muted px-2.5 py-1 text-[13px] font-semibold"
          aria-hidden="true"
        >
          {{ g.name }}
        </h3>
        <div
          v-for="{ p, i } in g.items"
          :key="i"
          :data-place="i"
          role="option"
          :aria-selected="i === chosen"
          class="grid cursor-default gap-x-3 border-t border-border px-2.5 py-1"
          :class="[
            narrow
              ? 'grid-cols-1'
              : 'grid-cols-[minmax(120px,210px)_minmax(0,1fr)]',
            i === chosen ? 'bg-accent' : 'hover:bg-muted',
          ]"
          @click="chosen = i"
        >
          <span
            class="break-words"
            :class="
              narrow ? 'text-[13px] text-muted-foreground' : 'font-medium'
            "
            >{{ p.name || p.tag || 'Other' }}</span
          >
          <span
            class="[overflow-wrap:anywhere] whitespace-pre-wrap"
            :class="i !== chosen && 'line-clamp-3'"
            >{{ p.value }}</span
          >
        </div>
      </section>
      <p v-if="!shown.length" class="p-3 text-muted-foreground">
        {{ rows.length ? 'No property matches.' : 'Nothing is stored here.' }}
      </p>
    </div>
    <div
      class="mt-2 h-15 shrink-0 overflow-y-auto text-[13px] text-muted-foreground select-text"
      aria-live="polite"
    >
      <template v-if="about">
        <span class="font-medium text-foreground">{{
          about.name || 'Unknown property'
        }}</span>
        <span v-if="about.tag" class="ml-2 font-mono text-xs">{{
          about.tag
        }}</span>
        <p>
          {{ about.about || 'OpenPST has no description of this property.' }}
        </p>
      </template>
      <p v-else>Select a property to see what it means.</p>
    </div>
  </div>
</template>
