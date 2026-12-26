import { count } from '@/lib/format'
import { printPage } from '@/lib/print'
import {
  api,
  type Attachment,
  type Email,
  type Property,
  type Saved,
} from '@/services/api'
import { useApp } from './useApp'
import { useToasts } from './useToasts'

/** Saving and exporting, with a message about what happened. */
export function useSaving() {
  const { attempt } = useApp()
  const { show } = useToasts()

  function report(saved: Saved | undefined, text: string) {
    if (!saved?.path) return // cancelled, or the error is already on screen
    const action = {
      label: 'Show in folder',
      run: () => void attempt(() => api.ShowFile(saved.path)),
    }
    if (saved.count) show(text, { action })
    if (saved.problem) show(saved.problem, { problem: true })
  }

  return {
    async saveOne(email: Email, a: Attachment) {
      report(
        await attempt(() => api.SaveAttachment(email.key, a.index)),
        `Saved ${a.name}`,
      )
    },
    async saveAll(email: Email, hidden: boolean) {
      const saved = await attempt(() => api.SaveAll(email.key, hidden))
      report(saved, `Saved ${count(saved?.count ?? 0, 'attachment')}`)
    },
    async open(email: Email, a: Attachment, choose: boolean) {
      await attempt(() => api.OpenAttachment(email.key, a.index, choose))
    },
    async exportAs(email: Email, format: string) {
      report(
        await attempt(() => api.ExportEmail(email.key, format)),
        'Exported the email',
      )
    },
    async exportProperties(email: Email) {
      report(
        await attempt(() => api.ExportProperties(email.key)),
        'Saved the properties',
      )
    },
    async saveTable(name: string, rows: Property[]) {
      report(
        await attempt(() => api.SaveTable(name, rows)),
        'Saved the properties',
      )
    },
    async print(email: Email) {
      const page = await attempt(() => api.PrintPage(email.key))
      if (page) printPage(page)
    },
  }
}
