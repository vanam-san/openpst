<script setup lang="ts">
import { Button } from '@/components/ui/button'

defineProps<{ busy: boolean }>()
const emit = defineEmits<{ choose: [] }>()
</script>

<template>
  <div
    class="drop-zone flex flex-col items-center rounded-lg border-2 border-dashed border-edge bg-card px-6 py-9 text-center transition-colors"
  >
    <p class="text-lg font-medium">Drop PST, OST, MSG and EML files here</p>
    <p class="mt-1 text-muted-foreground">
      You can add several at once, from different drives.
    </p>
    <Button
      variant="outline"
      class="mt-4"
      :disabled="busy"
      @click="emit('choose')"
      >Choose files</Button
    >
  </div>
</template>
