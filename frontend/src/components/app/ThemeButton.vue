<script setup lang="ts">
import { Monitor, Moon, Sun } from 'lucide-vue-next'
import { computed } from 'vue'
import { Button } from '@/components/ui/button'
import { useTheme, type Theme } from '@/composables/useTheme'

withDefaults(defineProps<{ size?: 'icon-lg' | 'icon' }>(), { size: 'icon-lg' })
const { theme, choose } = useTheme()
const names = { system: 'same as Windows', light: 'light', dark: 'dark' }
const following: Record<Theme, Theme> = {
  system: 'light',
  light: 'dark',
  dark: 'system',
}
const label = computed(
  () =>
    `Theme: ${names[theme.value]}. Change to ${names[following[theme.value]]}`,
)
</script>

<template>
  <Button
    variant="outline"
    :size="size"
    :aria-label="label"
    :title="label"
    @click="choose(following[theme])"
  >
    <Monitor v-if="theme === 'system'" />
    <Sun v-else-if="theme === 'light'" />
    <Moon v-else />
  </Button>
</template>
