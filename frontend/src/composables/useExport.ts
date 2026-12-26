import { shallowRef } from 'vue'
import { count } from '@/lib/format'
import { api, on, type ExportState, type Options } from '@/services/api'
import { useApp } from './useApp'
import { useToasts } from './useToasts'

/** What the export window is open for. Folder 0 is the whole file. */
export interface ExportTarget {
  source: number
  folder: number
  name: string
}

const target = shallowRef<ExportTarget | null>(null)
const status = shallowRef<ExportState | null>(null)
const problems = shallowRef<ExportState | null>(null) // an export that didn't go perfectly

export function useExport() {
  const { attempt, state } = useApp()
  const { show } = useToasts()

  /** Call once, from the root component. */
  function start() {
    on<ExportState>('export', (now) => {
      status.value = now
      if (now.running) return
      if (now.error || now.failed) problems.value = now
      else
        show(
          now.saved ? `Saved ${count(now.saved, 'file')}` : 'Nothing to export',
          now.saved
            ? {
                action: {
                  label: 'Show in folder',
                  run: () => void attempt(() => api.ShowFile(now.path)),
                },
              }
            : {},
        )
    })
  }

  async function run(options: Options) {
    const t = target.value
    if (!t) return
    const ok = await attempt(() => api.Export(t.source, t.folder, options))
    if (!ok) return
    target.value = null
    if (state.value)
      state.value = {
        ...state.value,
        settings: { ...state.value.settings, export: options },
      }
  }

  return { target, status, problems, start, run }
}
