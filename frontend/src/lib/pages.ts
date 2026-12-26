import { ref, shallowReactive } from 'vue'

export const pageSize = 50

/** Holds the parts of a long list that were on screen lately, and asks for the rest when needed. */
export function usePages<T>(
  fetch: (from: number, count: number) => Promise<T[] | null>,
) {
  const total = ref(0)
  const pages = shallowReactive(new Map<number, T[]>())
  const wanted = new Set<number>()
  let near: number[] = [] // places asked for last
  let turn = 0

  function reset(n: number) {
    turn++
    pages.clear()
    wanted.clear()
    total.value = n
  }

  /** Loads the page that holds a position. */
  async function load(position: number) {
    near = [position, ...near].slice(0, 2)
    const page = Math.floor(position / pageSize)
    if (pages.has(page) || wanted.has(page) || position >= total.value) return
    wanted.add(page)
    const mine = turn
    try {
      const rows = await fetch(page * pageSize, pageSize)
      if (mine !== turn) return
      // Keep memory small when someone scrolls through a million results.
      if (pages.size > 40) {
        for (const key of pages.keys())
          if (Math.abs(key - page) > 10) pages.delete(key)
      }
      pages.set(page, rows ?? [])
    } catch {
      // The row stays empty and is asked for again when it is next in view.
    } finally {
      if (mine === turn) wanted.delete(page)
    }
  }

  /** Loads what was on screen, after the list has changed. */
  async function again() {
    await Promise.all((near.length ? near : [0]).map(load))
  }

  function row(position: number): T | undefined {
    return pages.get(Math.floor(position / pageSize))?.[position % pageSize]
  }

  /** The position of a row that is loaded, or -1. */
  function find(test: (row: T) => boolean): number {
    for (const [page, rows] of pages) {
      const i = rows.findIndex(test)
      if (i >= 0) return page * pageSize + i
    }
    return -1
  }

  return { total, reset, load, again, row, find }
}
