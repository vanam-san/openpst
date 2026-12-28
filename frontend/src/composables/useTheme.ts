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

  /** Call once, from the root component, when the saved theme is known. */
  function apply() {
    const root = document.documentElement
    watchEffect(() => {
      // Buttons fade between colours, and would lag behind the rest of the screen.
      root.classList.add('changing-theme')
      root.classList.toggle('dark', dark.value)
      root.style.colorScheme = dark.value ? 'dark' : 'light'
      void getComputedStyle(root).color // draws the new colours before fading is back
      requestAnimationFrame(() => root.classList.remove('changing-theme'))
    })
  }

  function choose(value: Theme) {
    theme.value = value
    void api.SetTheme(value)
  }

  return { theme, dark, apply, choose }
}
