<script setup lang="ts">
import { useEventListener } from '@vueuse/core'
import { ChevronDown, Download, Printer } from 'lucide-vue-next'
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuPortal,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from 'reka-ui'
import { ref } from 'vue'
import { Button } from '@/components/ui/button'
import { useSaving } from '@/composables/useSaving'
import { emailFormats } from '@/lib/formats'
import type { Email } from '@/services/api'

const props = defineProps<{ email: Email; size?: 'default' | 'sm' }>()
const { exportAs, exportProperties, print } = useSaving()
const menu = ref(false)
const item =
  'cursor-pointer rounded px-3 py-2 text-sm outline-none data-[highlighted]:bg-accent'

useEventListener(window, 'keydown', (event: KeyboardEvent) => {
  if (!event.ctrlKey || event.altKey || event.shiftKey || event.metaKey) return
  const key = event.key.toLowerCase()
  if (key !== 's' && key !== 'p') return
  event.preventDefault() // Windows would print the whole window
  if (event.repeat || document.querySelector('[role="dialog"]')) return
  if (key === 's') menu.value = true
  else void print(props.email)
})
</script>

<template>
  <div class="flex shrink-0 gap-2">
    <Button
      variant="outline"
      :size="size ?? 'default'"
      title="Print this email, or save it as a PDF from the print window (Ctrl+P)"
      @click="print(email)"
      ><Printer /> Print</Button
    >
    <DropdownMenuRoot v-model:open="menu">
      <DropdownMenuTrigger as-child>
        <Button
          variant="outline"
          :size="size ?? 'default'"
          title="Save a copy of this email (Ctrl+S)"
          ><Download /> Save as <ChevronDown
        /></Button>
      </DropdownMenuTrigger>
      <DropdownMenuPortal>
        <DropdownMenuContent
          align="end"
          :side-offset="4"
          class="z-50 min-w-64 rounded-md border border-edge bg-popover p-1 shadow-lg"
        >
          <DropdownMenuItem
            v-for="f in emailFormats"
            :key="f.id"
            :class="item"
            @select="exportAs(email, f.id)"
            >{{ f.text }}</DropdownMenuItem
          >
          <DropdownMenuSeparator class="my-1 h-px bg-border" />
          <DropdownMenuItem :class="item" @select="exportProperties(email)"
            >Table of all properties (CSV)</DropdownMenuItem
          >
        </DropdownMenuContent>
      </DropdownMenuPortal>
    </DropdownMenuRoot>
  </div>
</template>
