export const rowHeight = 103

// Chromium stops at about 33 million pixels; stay well below that.
const maxHeight = 15_000_000

/** Height for the scrolling element, and how many list pixels one scrolled pixel stands for. */
export function scrollScale(total: number, view: number, row = rowHeight) {
  const full = total * row
  if (full <= maxHeight) return { height: full, ratio: 1 }
  return { height: maxHeight, ratio: (full - view) / (maxHeight - view) }
}

/** The rows to draw for a place in the list, with a few extra above and below. */
export function visibleRange(
  top: number,
  view: number,
  total: number,
  row = rowHeight,
) {
  const start = Math.max(0, Math.floor(top / row) - 3)
  const end = Math.min(total, Math.ceil((top + view) / row) + 3)
  return { start: Math.min(start, end), end }
}
