import type { Folder } from '@/services/api'

export interface FolderRow {
  path: string
  label: string
  depth: number
  emails: number // including the folders inside it
}

/** Arranges folders as an indented tree. Folders without emails of their own appear when they
 * hold others, so every row has a parent to sit under. */
export function folderRows(
  folders: Pick<Folder, 'path' | 'emails'>[],
): FolderRow[] {
  const sums = new Map<string, number>()
  for (const f of folders) {
    if (!f.path) continue
    const names = f.path.split('/')
    for (let i = 1; i <= names.length; i++) {
      const path = names.slice(0, i).join('/')
      sums.set(path, (sums.get(path) ?? 0) + f.emails)
    }
  }
  return [...sums]
    .map(([path, emails]) => {
      const names = path.split('/')
      return {
        path,
        label: names.at(-1) ?? path,
        depth: names.length - 1,
        emails,
      }
    })
    .sort((a, b) => {
      const x = a.path.split('/')
      const y = b.path.split('/')
      for (let i = 0; i < Math.min(x.length, y.length); i++) {
        const order = (x[i] ?? '').localeCompare(y[i] ?? '')
        if (order) return order
      }
      return x.length - y.length
    })
}
