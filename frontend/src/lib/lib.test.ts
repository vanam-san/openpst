import { sampleName } from './kinds'
import { treeRows } from './tree'
import { describe, expect, it } from 'vitest'
import { folderRows } from './folders'
import { count, drive, fromField, percent, size } from './format'
import { highlight, links, markDocument, pattern } from './highlight'
import { rowHeight, scrollScale, visibleRange } from './scroll'

const word = (Text: string, Phrase = false) => ({ Text, Phrase })
const hits = (text: string, ...terms: ReturnType<typeof word>[]) =>
  highlight(text, pattern(terms))
    .filter((p) => p.hit)
    .map((p) => p.text)

describe('highlight', () => {
  it('marks the start of words, like the index', () => {
    expect(hits('Renew the renewal, not prerenewal', word('renew'))).toEqual([
      'Renew',
      'renew',
    ])
  })
  it('ignores accents and capitals', () => {
    expect(hits('ÅKESSON and Akesson', word('åkes'))).toEqual(['ÅKES', 'Akes'])
    expect(hits('Cafe\u0301 bar', word('cafe'))).toEqual(['Cafe\u0301'])
  })
  it('marks whole phrases across punctuation', () => {
    const phrase = word('service agreement', true)
    expect(hits('Service-agreement; service agreements', phrase)).toEqual([
      'Service-agreement',
    ])
  })
  it('treats special characters as text', () => {
    expect(hits('a.b (c)', word('.*'), word('('))).toEqual([])
    expect(hits('cost c++ here', word('c++'))).toEqual(['c'])
  })
  it('keeps the whole text', () => {
    const text = 'İstanbul ﬁle ß straße 😀 renew'
    const pieces = highlight(text, pattern([word('renew'), word('stra')]))
    expect(pieces.map((p) => p.text).join('')).toBe(text)
    expect(pieces.filter((p) => p.hit)).toHaveLength(2)
  })
  it('marks text in a document without touching styles', () => {
    document.body.innerHTML = '<style>.renew{}</style><p>To <b>renew</b> it</p>'
    markDocument(document.body, pattern([word('renew')]))
    expect(document.querySelectorAll('mark')).toHaveLength(1)
    expect(document.querySelector('style')?.textContent).toBe('.renew{}')
    expect(document.body.textContent).toContain('To renew it')
  })
})

it('finds links but not the full stop after them', () => {
  expect(links('See https://a.example/x?y=1. Or (http://b.example)!')).toEqual([
    { text: 'See ', href: '' },
    { text: 'https://a.example/x?y=1', href: 'https://a.example/x?y=1' },
    { text: '. Or (', href: '' },
    { text: 'http://b.example', href: 'http://b.example' },
    { text: ')!', href: '' },
  ])
  expect(links('javascript:alert(1)')).toEqual([
    { text: 'javascript:alert(1)', href: '' },
  ])
})

it('formats sizes, numbers and drives', () => {
  expect([1, 46, 1024, 1536, 20850, 3267871744].map(size)).toEqual([
    '1 byte',
    '46 bytes',
    '1 KB',
    '1.5 KB',
    '20 KB',
    '3 GB',
  ])
  expect(count(1, 'email')).toBe('1 email')
  expect(count(112640, 'email')).toBe('112,640 emails')
  expect(drive({ name: 'E:', kind: 'Hard drive' })).toBe('E: mechanical')
  expect(drive({ name: '', kind: 'Unknown' })).toBe('Unknown')
})

it('only says 100% when everything is done', () => {
  expect(percent(999, 1000)).toBe(99)
  expect(percent(1000, 1000)).toBe(100)
  expect(percent(0, 0)).toBe(0)
})

it('reads dates in local time and includes the last day', () => {
  expect(fromField('2022-03-05', 1) - fromField('2022-03-05')).toBe(86400)
  expect(fromField('')).toBe(0)
  expect(fromField('0002-01-01')).toBe(0) // while the year is being typed
})

it('arranges folders as a tree with totals', () => {
  const rows = folderRows([
    { path: 'Inbox/Contracts/2022', emails: 3 },
    { path: 'Inbox', emails: 1 },
    { path: 'Archive/2019', emails: 2 },
  ])
  expect(rows.map((r) => [r.path, r.depth, r.emails])).toEqual([
    ['Archive', 0, 2],
    ['Archive/2019', 1, 2],
    ['Inbox', 0, 4],
    ['Inbox/Contracts', 1, 3],
    ['Inbox/Contracts/2022', 2, 3],
  ])
})

describe('long lists', () => {
  it('reaches the last row of a million', () => {
    const total = 1_000_000
    const { height, ratio } = scrollScale(total, 700)
    expect(height).toBeLessThan(16_000_000)
    const { end } = visibleRange((height - 700) * ratio, 700, total)
    expect(end).toBe(total)
  })
  it('draws only what is in view', () => {
    const { start, end } = visibleRange(rowHeight * 500, 700, 100_000)
    expect(start).toBe(497)
    expect(end - start).toBeLessThan(15)
  })
})

const f = (id: number, parent: number, hidden = false) => ({
  id,
  parent,
  hidden,
  name: `f${id}`,
  path: '',
  class: '',
  count: 0,
  unread: 0,
})

it('draws a folder tree with and without hidden folders', () => {
  const folders = [f(1, 1, true), f(2, 1), f(3, 2), f(4, 1, true), f(5, 4)]
  const ids = (closed: number[], hidden: boolean) =>
    treeRows(folders, new Set(closed), hidden).map(
      (r) => `${r.folder.id}:${r.depth}`,
    )
  expect(ids([], true)).toEqual(['1:0', '2:1', '3:2', '4:1', '5:2'])
  expect(ids([], false)).toEqual(['2:0', '3:1', '5:0'])
  expect(ids([2], false)).toEqual(['2:0', '5:0'])
  // Damaged files can hold folders inside themselves, or without a parent.
  const damaged = [f(1, 2, true), f(2, 1, true), f(3, 1), f(4, 99)]
  expect(treeRows(damaged, new Set(), false).map((r) => r.folder.id)).toEqual([
    3, 4,
  ])
})

it('shows an example of a file name', () => {
  expect(sampleName(' {date} {subject} ', '.eml')).toBe(
    '2026-03-14 Harbour contract.eml',
  )
  expect(sampleName('{nothing}', '')).toBe('{nothing}')
})
