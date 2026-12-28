<script setup lang="ts">
import { computed, useId } from 'vue'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from '@/components/ui/dialog'
import { useApp } from '@/composables/useApp'
import { drive, size } from '@/lib/format'

defineProps<{ busy: boolean }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ change: []; start: [] }>()
const { state } = useApp()

// Otherwise Enter would open the folder window.
const start = useId()
const focusStart = () => document.getElementById(start)?.focus()

const space = computed(() => {
  const s = state.value
  if (!s) return ''
  const on = s.indexDrive.name ? ` on ${drive(s.indexDrive)}` : ''
  return `${size(s.indexFree)} free${on}`
})
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent
      class="gap-0 rounded-lg p-8 text-[15px] sm:max-w-140"
      :show-close-button="false"
      @interact-outside.prevent
      @open-auto-focus.prevent="focusStart"
    >
      <DialogTitle class="text-[22px] leading-tight font-semibold"
        >Where should the search index go?</DialogTitle
      >
      <DialogDescription class="mt-2 text-[15px] text-muted-foreground"
        >The index makes searching fast. It holds text from your emails, so
        choose a private folder. A folder on an SSD is
        fastest.</DialogDescription
      >
      <div
        class="mt-5 flex items-center gap-3 rounded-md border border-input px-3 py-2"
      >
        <div class="min-w-0 flex-1">
          <p class="font-mono text-[13px] break-all select-text">
            {{ state?.settings.indexDir }}
          </p>
          <p class="mt-0.5 text-sm text-muted-foreground">{{ space }}</p>
        </div>
        <Button
          variant="ghost"
          size="sm"
          :disabled="busy"
          @click="emit('change')"
          >Change</Button
        >
      </div>
      <p class="mt-3 text-sm text-muted-foreground">
        You can move it later from the Files screen.
      </p>
      <div class="mt-6 flex justify-end gap-3">
        <Button variant="outline" @click="open = false">Cancel</Button>
        <Button :id="start" :disabled="busy" @click="emit('start')"
          >Start indexing</Button
        >
      </div>
    </DialogContent>
  </Dialog>
</template>
