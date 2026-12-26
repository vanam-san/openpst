<script setup lang="ts">
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from '@/components/ui/dialog'
import { useSaving } from '@/composables/useSaving'
import type { Property } from '@/services/api'
import PropertyPanel from './PropertyPanel.vue'

defineProps<{ of: { title: string; rows: Property[] } | null }>()
const emit = defineEmits<{ close: [] }>()
const { saveTable } = useSaving()
</script>

<template>
  <Dialog :open="!!of" @update:open="(open) => !open && emit('close')">
    <DialogContent
      v-if="of"
      class="flex h-[min(620px,85vh)] flex-col gap-3 rounded-lg p-6 sm:max-w-175"
    >
      <DialogTitle class="truncate pr-8 text-lg font-semibold">{{
        of.title
      }}</DialogTitle>
      <DialogDescription class="sr-only"
        >Everything stored with this item</DialogDescription
      >
      <PropertyPanel
        class="flex-1"
        :rows="of.rows"
        @save="saveTable(of.title, of.rows)"
      />
    </DialogContent>
  </Dialog>
</template>
