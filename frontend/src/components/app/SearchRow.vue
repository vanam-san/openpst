<script setup lang="ts">
import { Paperclip, TriangleAlert } from 'lucide-vue-next'
import { date } from '@/lib/format'
import type { Row } from '@/services/api'
import KindIcon from './KindIcon.vue'
import MarkedText from './MarkedText.vue'

defineProps<{ row: Row | undefined; file: string; find: RegExp | null }>()
</script>

<template>
  <div v-if="row" class="pt-2">
    <div class="flex items-center gap-2">
      <KindIcon v-if="row.kind !== 'email'" :kind="row.kind" />
      <span class="min-w-0 flex-1 truncate font-medium">{{
        row.sender || 'Unknown sender'
      }}</span>
      <TriangleAlert
        v-if="row.damaged"
        class="size-3.5 text-warn"
        aria-label="Partly damaged"
      />
      <Paperclip
        v-if="row.files"
        class="size-3.5 text-muted-foreground"
        aria-label="Has attachments"
      />
      <span class="text-muted-foreground">{{ date(row.sent) }}</span>
    </div>
    <div class="truncate text-[15px] font-medium">
      <MarkedText :text="row.subject || 'No subject'" :find="find" />
    </div>
    <div class="truncate text-muted-foreground">
      <MarkedText :text="row.snippet" :find="find" />
    </div>
    <div class="truncate text-[13px] text-primary">{{ file }}</div>
  </div>
  <div v-else class="space-y-2.5 pt-4" aria-label="Loading">
    <div class="h-3 w-2/5 rounded bg-track" />
    <div class="h-3 w-4/5 rounded bg-track" />
    <div class="h-3 w-3/5 rounded bg-track" />
  </div>
</template>
