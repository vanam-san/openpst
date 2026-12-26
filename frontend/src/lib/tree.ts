import type { TreeFolder } from '@/services/api'

export interface TreeRow {
  folder: TreeFolder
  depth: number
  parent: number // id of the row above it in the tree, or -1
  kids: boolean
  open: boolean
}

/** Lists the folders to draw, from top to bottom. Without hidden folders, their visible children
 * move up to the nearest folder that is shown. */
export function treeRows(
  folders: TreeFolder[],
  closed: ReadonlySet<number>,
  hidden: boolean,
): TreeRow[] {
  const byId = new Map(folders.map((f) => [f.id, f]))
  const kids = new Map<number, TreeFolder[]>()
  for (const f of folders) {
    if (f.hidden && !hidden) continue
    let parent = f.id === f.parent ? undefined : byId.get(f.parent)
    const seen = new Set([f.id])
    while (parent && parent.hidden && !hidden) {
      if (seen.has(parent.id)) break
      seen.add(parent.id)
      parent = parent.id === parent.parent ? undefined : byId.get(parent.parent)
    }
    const key = parent && (hidden || !parent.hidden) ? parent.id : -1
    kids.set(key, [...(kids.get(key) ?? []), f])
  }
  const rows: TreeRow[] = []
  const seen = new Set<number>()
  const stack = (kids.get(-1) ?? [])
    .map((folder) => ({ folder, depth: 0, parent: -1 }))
    .reverse()
  for (let next = stack.pop(); next; next = stack.pop()) {
    const { folder, depth } = next
    if (seen.has(folder.id)) continue
    seen.add(folder.id)
    const inside = kids.get(folder.id) ?? []
    const open = inside.length > 0 && !closed.has(folder.id)
    rows.push({ ...next, kids: inside.length > 0, open })
    if (open)
      stack.push(
        ...inside
          .map((f) => ({ folder: f, depth: depth + 1, parent: folder.id }))
          .reverse(),
      )
  }
  return rows
}
