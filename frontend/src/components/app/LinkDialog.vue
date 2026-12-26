<script setup lang="ts">
import { computed } from 'vue'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from '@/components/ui/dialog'
import { useApp } from '@/composables/useApp'
import { api } from '@/services/api'

const { link, attempt } = useApp()
const host = computed(() => {
  try {
    const url = new URL(link.value)
    return url.protocol === 'mailto:' ? '' : url.host
  } catch {
    return ''
  }
})

async function open() {
  const url = link.value
  link.value = ''
  await attempt(() => api.OpenLink(url))
}
</script>

<template>
  <Dialog :open="!!link" @update:open="(o) => !o && (link = '')">
    <DialogContent
      class="gap-0 rounded-lg p-7 text-[15px] sm:max-w-125"
      :show-close-button="false"
    >
      <DialogTitle class="text-xl font-semibold">
        {{ host ? `Open ${host}?` : 'Write a new email?' }}
      </DialogTitle>
      <DialogDescription class="mt-1.5 text-muted-foreground">
        This link comes from the email. Check the address before you open it in
        your {{ host ? 'browser' : 'email app' }}.
      </DialogDescription>
      <p
        class="mt-4 max-h-40 overflow-auto rounded-md bg-muted p-3 font-mono text-[13px] break-all select-text"
      >
        {{ link }}
      </p>
      <div class="mt-5 flex justify-end gap-3">
        <Button variant="outline" @click="link = ''">Cancel</Button>
        <Button @click="open">Open link</Button>
      </div>
    </DialogContent>
  </Dialog>
</template>
