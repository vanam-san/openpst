<script setup lang="ts">
import {
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuLabel,
  ContextMenuPortal,
  ContextMenuRoot,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from 'reka-ui'
import { useSaving } from '@/composables/useSaving'
import { emailFormats } from '@/lib/formats'
import type { Email } from '@/services/api'

// The menu of a right click in a list. The list opens the email under the pointer; until that is
// done there is nothing to save.
defineProps<{ email: Email | null }>()
const { exportAs, print } = useSaving()
const item =
  'cursor-pointer rounded px-3 py-2 text-sm outline-none data-[disabled]:cursor-default data-[disabled]:text-muted-foreground data-[highlighted]:bg-accent'
</script>

<template>
  <ContextMenuRoot>
    <ContextMenuTrigger as-child>
      <div class="h-full"><slot /></div>
    </ContextMenuTrigger>
    <ContextMenuPortal>
      <ContextMenuContent
        class="z-50 min-w-64 rounded-md border border-edge bg-popover p-1 shadow-lg"
      >
        <ContextMenuItem
          :class="item"
          :disabled="!email"
          @select="email && print(email)"
          >Print</ContextMenuItem
        >
        <ContextMenuSeparator class="my-1 h-px bg-border" />
        <ContextMenuLabel class="px-3 py-1.5 text-[13px] text-muted-foreground"
          >Save as</ContextMenuLabel
        >
        <ContextMenuItem
          v-for="f in emailFormats"
          :key="f.id"
          :class="item"
          :disabled="!email"
          @select="email && exportAs(email, f.id)"
          >{{ f.text }}</ContextMenuItem
        >
      </ContextMenuContent>
    </ContextMenuPortal>
  </ContextMenuRoot>
</template>
