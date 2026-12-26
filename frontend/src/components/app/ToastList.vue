<script setup lang="ts">
import { TriangleAlert, X } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { useToasts } from '@/composables/useToasts'

const { toasts, close } = useToasts()
</script>

<template>
  <div
    class="pointer-events-none fixed right-5 bottom-5 z-60 flex w-100 flex-col gap-2"
    aria-live="polite"
  >
    <div
      v-for="t in toasts"
      :key="t.id"
      class="pointer-events-auto flex items-start gap-2 rounded-md border border-edge bg-popover py-2 pr-2 pl-3.5 text-sm shadow-lg"
      :role="t.problem ? 'alert' : 'status'"
    >
      <TriangleAlert
        v-if="t.problem"
        class="mt-1.5 size-4 shrink-0 text-warn"
        aria-hidden="true"
      />
      <p
        class="min-w-0 flex-1 py-1 break-words whitespace-pre-line select-text"
      >
        {{ t.text }}
      </p>
      <Button
        v-if="t.action"
        variant="ghost"
        size="sm"
        @click="t.action.run()"
        >{{ t.action.label }}</Button
      >
      <Button
        variant="ghost"
        size="icon"
        aria-label="Close message"
        @click="close(t.id)"
        ><X
      /></Button>
    </div>
  </div>
</template>
