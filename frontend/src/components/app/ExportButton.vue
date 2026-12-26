<script setup lang="ts">
import { ChevronDown, Download, Printer } from 'lucide-vue-next'
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuPortal,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from 'reka-ui'
import { Button } from '@/components/ui/button'
import { useSaving } from '@/composables/useSaving'
import type { Email } from '@/services/api'

defineProps<{ email: Email; size?: 'default' | 'sm' }>()
const { exportAs, exportProperties, print } = useSaving()
const formats = [
  { id: 'pdf', text: 'PDF document' },
  { id: 'html', text: 'Web page (HTML), in one file' },
  { id: 'eml', text: 'EML file, for other mail apps' },
  { id: 'msg', text: 'MSG file, for Outlook' },
  { id: 'original', text: 'Only the message text, as it was stored' },
]
const item =
  'cursor-pointer rounded px-3 py-2 text-sm outline-none data-[highlighted]:bg-accent'
</script>

<template>
  <div class="flex shrink-0 gap-2">
    <Button
      variant="outline"
      :size="size ?? 'default'"
      title="Print this email"
      aria-label="Print"
      @click="print(email)"
      ><Printer
    /></Button>
    <DropdownMenuRoot>
      <DropdownMenuTrigger as-child>
        <Button variant="outline" :size="size ?? 'default'"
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
            v-for="f in formats"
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
