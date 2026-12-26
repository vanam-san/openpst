import { ref } from 'vue'

export interface Toast {
  id: number
  text: string
  problem: boolean
  action?: { label: string; run: () => void }
}

const toasts = ref<Toast[]>([])
let next = 0

/** Short messages in the corner. Problems stay longer. */
export function useToasts() {
  function close(id: number) {
    toasts.value = toasts.value.filter((t) => t.id !== id)
  }
  function show(
    text: string,
    options: { problem?: boolean; action?: Toast['action'] } = {},
  ) {
    const id = ++next
    toasts.value = [
      ...toasts.value.slice(-3),
      { id, text, problem: options.problem ?? false, action: options.action },
    ]
    setTimeout(() => close(id), options.problem ? 20_000 : 7000)
  }
  return { toasts, show, close }
}
