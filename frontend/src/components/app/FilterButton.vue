<script setup lang="ts">
import {
  PopoverContent,
  PopoverPortal,
  PopoverRoot,
  PopoverTrigger,
} from 'reka-ui'
import { Button } from '@/components/ui/button'

defineProps<{ label: string; active: boolean; title: string }>()
const emit = defineEmits<{ clear: [] }>()
</script>

<template>
  <PopoverRoot v-slot="{ close }">
    <PopoverTrigger as-child>
      <Button variant="outline" :class="active && 'border-primary bg-accent'"
        ><span class="max-w-52 truncate">{{ label }}</span></Button
      >
    </PopoverTrigger>
    <PopoverPortal>
      <PopoverContent
        align="end"
        :side-offset="6"
        class="z-50 w-80 rounded-md border border-edge bg-popover p-4 shadow-lg"
        :aria-label="title"
      >
        <form @submit.prevent="close()">
          <slot />
          <div class="mt-4 flex justify-between">
            <Button
              type="button"
              variant="ghost"
              size="md"
              :disabled="!active"
              @click="emit('clear')"
              >Clear</Button
            >
            <Button type="submit" size="md">Done</Button>
          </div>
        </form>
      </PopoverContent>
    </PopoverPortal>
  </PopoverRoot>
</template>
