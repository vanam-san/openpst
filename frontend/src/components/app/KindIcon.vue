<script setup lang="ts">
import {
  CalendarDays,
  Mail,
  SquareCheck,
  StickyNote,
  UserRound,
} from 'lucide-vue-next'
import { computed } from 'vue'
import { kinds } from '@/lib/kinds'

const props = defineProps<{ kind: string }>()
const icon = computed(
  () =>
    ({
      contact: UserRound,
      event: CalendarDays,
      task: SquareCheck,
      note: StickyNote,
    })[props.kind] ?? Mail,
)
</script>

<template>
  <component
    :is="icon"
    class="size-3.5 shrink-0 text-muted-foreground"
    :aria-label="kinds[kind]?.one ?? 'item'"
  />
</template>
