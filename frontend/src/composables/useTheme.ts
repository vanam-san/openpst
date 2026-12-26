import { usePreferredDark } from '@vueuse/core'
import { computed, ref, watchEffect } from 'vue'
import { api } from '@/services/api'

export type Theme = 'system' | 'light' | 'dark'

const theme = ref<Theme>('system')

export function useTheme() {
  const system = usePreferredDark()
  const dark = computed(() =>
    theme.value === 'system' ? system.value : theme.value === 'dark',
  )

  /** Call once, from the root component. */
  function apply() {
    watchEffect(() => {
      document.documentElement.classList.toggle('dark', dark.value)
      document.documentElement.style.colorScheme = dark.value ? 'dark' : 'light'
    })
  }

  function choose(value: Theme) {
    theme.value = value
    void api.SetTheme(value)
  }

  return { theme, dark, apply, choose }
}
