import type { Term } from '@/services/api'

export interface Piece {
  text: string
  hit: boolean
}

const wordChar = /[\p{L}\p{N}\p{M}]/u

/** Lower case without accents, with the place each letter came from. */
function fold(text: string): { folded: string; at: number[] } {
  let folded = ''
  const at: number[] = []
  let i = 0
  for (const char of text) {
    const plain = char.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()
    for (let k = 0; k < plain.length; k++) at.push(i)
    folded += plain
    i += char.length
  }
  at.push(text.length)
  return { folded, at }
}

const escape = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

/** Builds one pattern that finds what the search index matched: starts of words, or whole phrases. */
export function pattern(terms: Pick<Term, 'Text' | 'Phrase'>[]): RegExp | null {
  const parts = terms
    .map(({ Text, Phrase }) => {
      const words = fold(Text).folded.match(/[\p{L}\p{N}]+/gu) ?? []
      if (!words.length) return ''
      const body = words.map(escape).join('[^\\p{L}\\p{N}]+')
      const last = [...Text].at(-1) ?? ''
      const whole = Phrase || [...Text].length < 2 || !wordChar.test(last)
      return whole ? `${body}(?![\\p{L}\\p{N}])` : body
    })
    .filter(Boolean)
  if (!parts.length) return null
  return new RegExp(
    `(?<![\\p{L}\\p{N}])(?:${parts.sort((a, b) => b.length - a.length).join('|')})`,
    'gu',
  )
}

export function highlight(text: string, find: RegExp | null): Piece[] {
  if (!find || !text) return [{ text, hit: false }]
  const { folded, at } = fold(text)
  const out: Piece[] = []
  let last = 0
  for (const match of folded.matchAll(find)) {
    const start = at[match.index] ?? 0
    let end = at[match.index + match[0].length] ?? text.length
    // Keep an accent stored as its own character with its letter.
    while (end < text.length && /\p{M}/u.test(text[end] ?? '')) end++
    if (start < last || end <= start) continue
    if (start > last) out.push({ text: text.slice(last, start), hit: false })
    out.push({ text: text.slice(start, end), hit: true })
    last = end
  }
  if (last < text.length) out.push({ text: text.slice(last), hit: false })
  return out
}

/** Marks matches in a document, such as the body of an email. */
export function markDocument(root: Node, find: RegExp | null): void {
  const doc = root.ownerDocument
  if (!find || !doc) return
  const walker = doc.createTreeWalker(root, 4 /* text nodes */)
  const nodes: Text[] = []
  while (walker.nextNode() && nodes.length < 20_000)
    nodes.push(walker.currentNode as Text)
  for (const node of nodes) {
    if (node.parentElement?.tagName === 'STYLE' || !wordChar.test(node.data))
      continue
    const pieces = highlight(node.data, find)
    if (!pieces.some((p) => p.hit)) continue
    node.replaceWith(
      ...pieces.map((p) => {
        if (!p.hit) return doc.createTextNode(p.text)
        const mark = doc.createElement('mark')
        mark.textContent = p.text
        return mark
      }),
    )
  }
}

/** Splits text into plain parts and web addresses. */
export function links(text: string): { text: string; href: string }[] {
  const out: { text: string; href: string }[] = []
  let last = 0
  for (const m of text.matchAll(
    /\bhttps?:\/\/[^\s<>"']+[^\s<>"'.,;:!?)\]]/gi,
  )) {
    if (m.index > last) out.push({ text: text.slice(last, m.index), href: '' })
    out.push({ text: m[0], href: m[0] })
    last = m.index + m[0].length
  }
  if (last < text.length) out.push({ text: text.slice(last), href: '' })
  return out
}
