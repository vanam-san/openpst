<script setup lang="ts">
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from '@/components/ui/dialog'
import { useApp } from '@/composables/useApp'
import { useExport } from '@/composables/useExport'
import { count, percent } from '@/lib/format'
import { api } from '@/services/api'

const { status, problems } = useExport()
const { attempt } = useApp()
</script>

<template>
  <div
    v-if="status?.running"
    class="fixed right-5 bottom-5 z-40 w-85 rounded-lg border border-edge bg-popover p-4 shadow-lg"
    role="status"
  >
    <div class="flex items-center gap-3">
      <p class="min-w-0 flex-1 truncate font-medium" :title="status.name">
        Exporting {{ status.name }}
      </p>
      <Button
        variant="outline"
        size="sm"
        @click="attempt(() => api.CancelExport())"
        >Stop</Button
      >
    </div>
    <p class="mt-1 text-sm text-muted-foreground">
      <template v-if="status.total"
        >{{ count(status.done) }} of {{ count(status.total, 'item') }}</template
      >
      <template v-else>Getting ready</template>
    </p>
    <div class="mt-2 h-1.5 overflow-hidden rounded-full bg-track">
      <div
        class="h-full bg-primary"
        :style="{ width: `${percent(status.done, status.total)}%` }"
      />
    </div>
  </div>
  <Dialog
    :open="!!problems"
    @update:open="(open) => !open && (problems = null)"
  >
    <DialogContent v-if="problems" class="gap-3 rounded-lg p-6 sm:max-w-140">
      <DialogTitle class="pr-8 text-lg font-semibold">{{
        problems.error || 'Exported, with some problems'
      }}</DialogTitle>
      <DialogDescription>
        {{
          problems.saved
            ? `${count(problems.saved, 'file was', 'files were')} saved.`
            : 'Nothing was saved.'
        }}
        <template v-if="problems.failed"
          >{{ count(problems.failed, 'item') }} had a problem.</template
        >
      </DialogDescription>
      <ul
        v-if="problems.problems?.length"
        class="max-h-72 space-y-1 overflow-auto rounded-md border border-border p-3 text-sm select-text"
        tabindex="0"
        aria-label="Problems"
      >
        <li v-for="(p, i) in problems.problems" :key="i" class="break-words">
          {{ p }}
        </li>
        <li
          v-if="problems.failed > problems.problems.length"
          class="text-muted-foreground"
        >
          and {{ count(problems.failed - problems.problems.length) }} more
        </li>
      </ul>
      <div class="flex justify-end gap-3">
        <Button
          v-if="problems.saved"
          variant="outline"
          size="md"
          @click="attempt(() => api.ShowFile(problems!.path))"
          >Show in folder</Button
        >
        <Button size="md" @click="problems = null">Close</Button>
      </div>
    </DialogContent>
  </Dialog>
</template>
