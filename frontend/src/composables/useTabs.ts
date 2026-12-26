import { computed, ref, shallowRef } from 'vue'
import { api, type Email } from '@/services/api'
import { useApp } from './useApp'

// Emails inside the email on screen, each in a tab of its own.
const outer = shallowRef<Email | null>(null)
const inner = shallowRef<Email[]>([])
const place = ref(0) // 0 is the outermost email

export function useTabs() {
  const { attempt } = useApp()
  const current = computed(() => inner.value[place.value - 1] ?? outer.value)

  /** Shows an email. Its tabs stay when it is the same one as before. */
  function show(email: Email) {
    if (email.key !== outer.value?.key) {
      inner.value = []
      place.value = 0
    }
    outer.value = email
  }

  async function open(email: Email, index: number) {
    const root = outer.value?.key
    const got = await attempt(() => api.OpenAttached(email.key, index))
    if (!got || outer.value?.key !== root) return
    const at = inner.value.findIndex((e) => e.key === got.key)
    if (at < 0) inner.value = [...inner.value, got]
    place.value = at < 0 ? inner.value.length : at + 1
  }

  function close(index: number) {
    inner.value = inner.value.filter((_, i) => i !== index - 1)
    if (place.value >= index) place.value--
  }

  return { outer, inner, place, current, show, open, close }
}
