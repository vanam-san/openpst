<script setup lang="ts">
import { useElementSize, useEventListener } from '@vueuse/core'
import { computed, ref, useTemplateRef, watch } from 'vue'
import { visibleRange, scrollScale } from '@/lib/scroll'

// A list that can hold a million rows of the same height. Only the rows in view exist.
const props = defineProps<{
  total: number
  selected: number
  rowHeight: number // in pixels
  label: string
  version: number // the list goes back to the top when this changes
}>()
const emit = defineEmits<{
  open: [position: number]
  need: [position: number]
}>()

const box = useTemplateRef<HTMLElement>('box')
const { height } = useElementSize(box)
const top = ref(0) // place in the full list, in pixels
const scale = computed(() =>
  scrollScale(props.total, height.value, props.rowHeight),
)
const range = computed(() =>
  visibleRange(top.value, height.value, props.total, props.rowHeight),
)
const positions = computed(() =>
  Array.from(
    { length: range.value.end - range.value.start },
    (_, i) => range.value.start + i,
  ),
)
let own = false

function scrolled() {
  if (own) {
    own = false
    return
  }
  top.value = (box.value?.scrollTop ?? 0) * scale.value.ratio
}

function moveTo(place: number) {
  const max = Math.max(0, props.total * props.rowHeight - height.value)
  top.value = Math.max(0, Math.min(max, place))
  const at = top.value / scale.value.ratio
  if (box.value && Math.abs(box.value.scrollTop - at) >= 1) {
    own = true
    box.value.scrollTop = at
  }
}

// Browsers can't scroll an element as tall as a million rows, so a long list is squeezed. The
// wheel is then handled here, to keep moving a few rows at a time.
useEventListener(
  box,
  'wheel',
  (event: WheelEvent) => {
    if (scale.value.ratio === 1 || event.ctrlKey) return
    event.preventDefault()
    moveTo(top.value + event.deltaY * (event.deltaMode === 1 ? 32 : 1))
  },
  { passive: false },
)

watch(
  () => props.version,
  () => moveTo(0),
)
watch(
  [positions, () => props.version],
  ([list]) => {
    for (const p of [list[0], list.at(-1)]) if (p !== undefined) emit('need', p)
  },
  { immediate: true },
)

function show(position: number) {
  const at = position * props.rowHeight
  if (at < top.value) moveTo(at)
  else if (at + props.rowHeight > top.value + height.value)
    moveTo(at + props.rowHeight - height.value)
}

function key(event: KeyboardEvent) {
  const page = Math.max(1, Math.floor(height.value / props.rowHeight) - 1)
  const steps: Record<string, number> = {
    ArrowDown: props.selected + 1,
    ArrowUp: props.selected - 1,
    PageDown: props.selected + page,
    PageUp: props.selected - page,
    Home: 0,
    End: props.total - 1,
  }
  const target = steps[event.key]
  if (target === undefined || event.altKey || event.ctrlKey || !props.total)
    return
  event.preventDefault()
  const position = Math.max(0, Math.min(props.total - 1, target))
  show(position)
  emit('open', position)
}
defineExpose({ focus: () => box.value?.focus() })
</script>

<template>
  <div
    ref="box"
    class="group relative h-full overflow-y-auto [scrollbar-gutter:stable] focus-visible:-outline-offset-3"
    :class="selected >= 0 && 'focus-visible:outline-none'"
    role="listbox"
    tabindex="0"
    :aria-label="label"
    :aria-activedescendant="selected >= 0 ? `result-${selected}` : undefined"
    @scroll.passive="scrolled"
    @keydown="key"
  >
    <div :style="{ height: `${scale.height}px` }">
      <div class="sticky top-0 h-0">
        <div
          v-for="p in positions"
          :id="`result-${p}`"
          :key="p"
          class="absolute inset-x-0 border-b border-border px-4 text-sm"
          :class="
            p === selected
              ? 'bg-accent -outline-offset-3 outline-ring group-focus-visible:outline-3'
              : 'cursor-pointer hover:bg-muted'
          "
          :style="{
            height: `${rowHeight}px`,
            transform: `translateY(${p * rowHeight - top}px)`,
          }"
          role="option"
          :aria-selected="p === selected"
          :aria-posinset="p + 1"
          :aria-setsize="total"
          @click="emit('open', p)"
          @contextmenu="p !== selected && emit('open', p)"
        >
          <slot :position="p" />
        </div>
      </div>
    </div>
  </div>
</template>
