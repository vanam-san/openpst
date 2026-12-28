import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { useApp } from '@/composables/useApp'
import { buildQuery, useSearch, type Filters } from '@/composables/useSearch'
import type { Email, MailFile, State } from '@/services/api'
import EmailBody from '@/components/app/EmailBody.vue'
import EmailReader from '@/components/app/EmailReader.vue'
import EmailTabs from '@/components/app/EmailTabs.vue'
import ExportButton from '@/components/app/ExportButton.vue'
import PasswordDialog from '@/components/app/PasswordDialog.vue'
import RowMenu from '@/components/app/RowMenu.vue'
import { useBrowse } from '@/composables/useBrowse'
import FilesView from './FilesView.vue'
import IndexingView from './IndexingView.vue'

const api = vi.hoisted(() => ({
  Search: vi.fn(),
  Page: vi.fn(),
  Open: vi.fn(),
  State: vi.fn(),
  Skip: vi.fn(),
  Unlock: vi.fn(),
  StartIndexing: vi.fn(),
  ChangeIndexFolder: vi.fn(),
  SetTheme: vi.fn(),
  Folders: vi.fn(),
  Tree: vi.fn(),
  Items: vi.fn(),
  FolderInfo: vi.fn(),
  OpenItem: vi.fn(),
  OpenAttached: vi.fn(),
  Export: vi.fn(),
  PrintPage: vi.fn(),
  Update: vi.fn(),
}))
vi.mock('@/services/api', () => ({
  api,
  on: () => () => {},
  message: (e: unknown) => String(e),
}))

const file = (id: number, extra: Partial<MailFile> = {}) =>
  ({
    id,
    path: `D:\\Mail\\f${id}.pst`,
    name: `f${id}.pst`,
    type: 'PST',
    size: 1024,
    status: 'ready',
    error: '',
    total: 10,
    done: 10,
    emails: 10,
    damaged: 0,
    drive: { name: 'D:', kind: 'SSD' },
    ...extra,
  }) as MailFile

function setFiles(files: MailFile[], running = false) {
  useApp().state.value = {
    version: 'test',
    files,
    running,
    settings: { theme: 'system', indexDir: 'C:\\x', unselected: [] },
    indexDrive: { name: 'C:', kind: 'SSD' },
    indexFree: 1 << 30,
    indexError: '',
  } as unknown as State
}

enableAutoUnmount(afterEach)
beforeEach(() => {
  vi.clearAllMocks()
  useApp().asked.value = []
  useApp().asking.value = 0
  useApp().link.value = ''
  setFiles([])
})

const empty: Filters = {
  text: '',
  sender: '',
  recipient: '',
  from: '',
  until: '',
  files: false,
  oldest: false,
  folder: '',
  kind: '',
}

it('builds queries from the selection', () => {
  expect(buildQuery(empty, [], 3, [])).toBeNull()
  expect(buildQuery(empty, [1, 2, 3], 3, [])?.sources).toEqual([])
  expect(buildQuery(empty, [1, 3], 3, [])?.sources).toEqual([1, 3])
  const folders = [
    { id: 7, source: 1, path: 'Inbox', emails: 1 },
    { id: 8, source: 1, path: 'Inbox/A', emails: 1 },
    { id: 9, source: 1, path: 'Inbox 2', emails: 1 },
    { id: 10, source: 2, path: 'Inbox', emails: 1 },
  ]
  expect(
    buildQuery({ ...empty, folder: '1/Inbox' }, [1, 2], 2, folders)?.folders,
  ).toEqual([7, 8])
})

it('shows the newest search when an older one answers late', async () => {
  const s = useSearch()
  let late: (v: unknown) => void = () => {}
  api.Search.mockImplementationOnce(
    () => new Promise((resolve) => (late = resolve)),
  ).mockResolvedValueOnce({ id: 2, total: 5, terms: [] })
  api.Page.mockResolvedValue([])
  const first = s.run([1])
  await s.run([1])
  late({ id: 1, total: 99, terms: [] })
  await first
  expect(s.total.value).toBe(5)
})

it('offers to index waiting files', async () => {
  setFiles([
    file(1),
    file(2, { status: 'waiting', emails: 0, done: 0 } as never),
  ])
  const view = mount(FilesView)
  const button = view.findAll('button').find((b) => b.text() === 'Index 1 file')
  await button?.trigger('click')
  await flushPromises()
  expect(api.StartIndexing).toHaveBeenCalled()
  expect(useApp().view.value).toBe('indexing')
})

it('asks where the index goes before the first file is indexed', async () => {
  setFiles([file(1, { status: 'waiting', emails: 0, done: 0 } as never)])
  api.State.mockResolvedValue(useApp().state.value)
  useApp().view.value = 'files'
  const view = mount(FilesView, { attachTo: document.body })
  const press = async (name: string) => {
    const all = [...document.querySelectorAll('button')]
    all
      .filter((b) => b.textContent?.trim() === name)
      .at(-1)
      ?.click()
    await flushPromises()
  }
  await press('Index 1 file')
  const dialog = document.querySelector('[role="dialog"]')
  expect(dialog?.textContent).toContain('C:\\x')
  expect(dialog?.textContent).toContain('1 GB free on C: SSD')
  expect(api.StartIndexing).not.toHaveBeenCalled()
  expect(document.activeElement?.textContent?.trim()).toBe('Start indexing')
  await press('Change')
  expect(api.ChangeIndexFolder).toHaveBeenCalled()
  expect(api.StartIndexing).not.toHaveBeenCalled()
  await press('Start indexing')
  expect(api.StartIndexing).toHaveBeenCalled()
  expect(useApp().view.value).toBe('indexing')
  view.unmount()
})

it('shows progress instead of asking while indexing runs', async () => {
  setFiles([file(1, { status: 'waiting', done: 0 } as never)], true)
  useApp().view.value = 'files'
  const view = mount(FilesView, { attachTo: document.body })
  await view
    .findAll('button')
    .find((b) => b.text() === 'Show progress')
    ?.trigger('click')
  await flushPromises()
  expect(document.querySelector('[role="dialog"]')).toBeNull()
  expect(useApp().view.value).toBe('indexing')
})

it('carries on without asking for the folder again', async () => {
  setFiles([file(1, { status: 'indexing', done: 5 } as never)])
  const view = mount(FilesView)
  await view
    .findAll('button')
    .find((b) => b.text() === 'Index 1 file')
    ?.trigger('click')
  await flushPromises()
  expect(api.StartIndexing).toHaveBeenCalled()
})

it('counts progress by items', () => {
  setFiles(
    [
      file(1),
      file(2, { status: 'indexing', total: 30, done: 10, emails: 9 } as never),
      file(3, { status: 'ready', damaged: 2 } as never),
    ],
    true,
  )
  const text = mount(IndexingView).text()
  expect(text).toContain('30 of 50 emails')
  expect(text).toContain('Indexing, 33%')
  expect(text).toContain('Indexed, 2 emails partly damaged')
})

it('says when a file is being prepared', () => {
  const none = { total: 0, done: 0, emails: 0 }
  setFiles([file(1, { status: 'indexing', ...none } as never)], true)
  const text = mount(IndexingView).text()
  expect(text).toContain('Preparing')
  expect(text).toContain('1 file not opened yet')
  expect(text).not.toContain('Waiting for drive')
})

it('asks for passwords one file at a time and can skip', async () => {
  setFiles([
    file(1, { status: 'locked' } as never),
    file(2, { status: 'locked' } as never),
  ])
  mount(PasswordDialog, { attachTo: document.body })
  await flushPromises()
  expect(document.body.textContent).toContain('f1.pst needs a password')
  const input = document.querySelector<HTMLInputElement>('#pst-password')!
  input.value = 'nope'
  input.dispatchEvent(new Event('input'))
  api.Unlock.mockResolvedValueOnce(false)
  document
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { cancelable: true, bubbles: true }))
  await flushPromises()
  expect(document.body.textContent).toContain('That password is wrong')
  const skip = [...document.querySelectorAll('button')].find((b) =>
    b.textContent?.includes('Skip'),
  )
  skip?.click()
  await flushPromises()
  expect(api.Skip).toHaveBeenCalledWith(1)
  expect(document.body.textContent).toContain('f2.pst needs a password')
})

it('shows HTML only in a frame without scripts', () => {
  const email = { key: '1', html: '<p>Hi</p>', text: '' } as Email
  const frame = mount(EmailBody, { props: { email, find: null } }).get('iframe')
  expect(frame.attributes('sandbox')).toBe('allow-same-origin')
  expect(frame.attributes('srcdoc')).toContain("default-src 'none'")
})

it('asks before opening a link in a text email', async () => {
  const email = { key: '1', html: '', text: 'Go to https://a.example' } as Email
  const body = mount(EmailBody, { props: { email, find: null } })
  await body.get('a').trigger('click')
  expect(useApp().link.value).toBe('https://a.example')
})

it('asks for the password again after a file was skipped', async () => {
  setFiles([file(1, { status: 'skipped' } as never)])
  useApp().asked.value = [1]
  mount(PasswordDialog, { attachTo: document.body })
  const view = mount(FilesView)
  await view
    .findAll('button')
    .find((b) => b.text() === 'Unlock')
    ?.trigger('click')
  await flushPromises()
  expect(document.body.textContent).toContain('f1.pst needs a password')
})

const rows = (...ids: number[]) =>
  ids.map((id) => ({ id, source: id > 100 ? 2 : 1 }))

it('keeps the open email when another file is ready', async () => {
  const s = useSearch()
  api.Search.mockResolvedValueOnce({ id: 1, total: 2, terms: [] })
  api.Page.mockResolvedValueOnce(rows(1, 2))
  await s.run([1])
  api.Open.mockResolvedValueOnce({ key: '2' })
  await s.open(1)
  expect(s.email.value?.key).toBe('2')

  api.Search.mockResolvedValueOnce({ id: 2, total: 4, terms: [] })
  api.Page.mockResolvedValueOnce(rows(101, 1, 102, 2))
  await s.run([1, 2], true)
  expect(s.email.value?.key).toBe('2')
  expect(s.selected.value).toBe(3)
  expect(s.total.value).toBe(4)

  // Its own file was removed.
  api.Search.mockResolvedValueOnce({ id: 3, total: 2, terms: [] })
  api.Page.mockResolvedValueOnce(rows(101, 102))
  await s.run([2], true)
  expect(s.email.value).toBeNull()
  expect(s.selected.value).toBe(-1)
})

it('drops an email that opens after the results have changed', async () => {
  const s = useSearch()
  api.Search.mockResolvedValue({ id: 1, total: 1, terms: [] })
  api.Page.mockResolvedValue(rows(1))
  await s.run([1])
  let late: (v: unknown) => void = () => {}
  api.Open.mockImplementationOnce(() => new Promise((r) => (late = r)))
  const opening = s.open(0)
  await flushPromises()
  await s.run([1])
  late({ key: '1' })
  await opening
  expect(s.email.value).toBeNull()
  expect(s.emailLoading.value).toBe(false)
})

it('forgets the folder of a file that was removed', async () => {
  const s = useSearch()
  s.filters.folder = '7/Inbox'
  api.Folders.mockResolvedValueOnce([{ id: 1, source: 7, path: 'Inbox' }])
  await s.loadFolders()
  expect(s.filters.folder).toBe('7/Inbox')
  api.Folders.mockResolvedValueOnce([{ id: 2, source: 8, path: 'Inbox' }])
  await s.loadFolders()
  expect(s.filters.folder).toBe('')
})

const mail = (extra: Partial<Email>) =>
  ({
    key: '1',
    kind: 'email',
    subject: 'Outside',
    from: { name: 'Ada', email: 'ada@x.example' },
    html: '',
    text: 'Hi',
    date: 0,
    attachments: [],
    ...extra,
  }) as unknown as Email

it('opens an attached email in a tab of its own', async () => {
  const attachments = [
    { index: 0, name: 'Inside', type: 'MSG', size: 1, preview: 'email' },
    { index: 1, name: 'logo.png', type: 'PNG', size: 1, hidden: true },
  ]
  const view = mount(EmailTabs, {
    props: { email: mail({ attachments } as never), find: null },
  })
  expect(view.text()).not.toContain('Outermost message')
  expect(view.text()).not.toContain('logo.png')
  api.OpenAttached.mockResolvedValue(mail({ key: '1|0', subject: 'Inside' }))
  const open = () => view.get('[aria-label="Open Inside"]').trigger('click')
  await open()
  await flushPromises()
  expect(view.get('h1').text()).toBe('Inside')
  await view
    .findAll('button')
    .find((b) => b.text() === 'Outermost message')
    ?.trigger('click')
  expect(view.get('h1').text()).toBe('Outside')
  await open()
  await flushPromises()
  expect(view.findAll('[aria-label="Close Inside"]')).toHaveLength(1)
  await view.get('[aria-label="Close Inside"]').trigger('click')
  expect(view.get('h1').text()).toBe('Outside')
  expect(view.text()).not.toContain('Outermost message')
})

it('says who signed an email, and what is wrong with a signature', () => {
  const security = {
    signed: true,
    encrypted: false,
    signer: 'Priya',
    email: 'priya@x.example',
    problem: '',
  }
  const show = (s: typeof security) =>
    mount(EmailReader, {
      props: { email: mail({ security: s } as never), find: null },
    }).text()
  expect(show(security)).toContain('Signed by Priya <priya@x.example>')
  const bad = show({ ...security, problem: 'The email was changed.' })
  expect(bad).toContain('The email was changed.')
  expect(bad).not.toContain('Signed by')
})

it('browses a folder, sorts it and opens an item', async () => {
  setFiles([file(5)])
  const b = useBrowse()
  const folder = { id: 9, parent: 1, name: 'Inbox', path: 'Inbox', count: 2 }
  api.Tree.mockResolvedValue([folder])
  api.FolderInfo.mockResolvedValue([])
  api.Items.mockResolvedValue({
    total: 2,
    all: 2,
    rows: [{ id: 11 }, { id: 12 }],
  })
  await b.start()
  expect(b.folder.value?.name).toBe('Inbox')
  expect(b.total.value).toBe(2)
  await b.sort('subject')
  expect(api.Items).toHaveBeenLastCalledWith(
    5,
    9,
    { sort: 'subject', up: true, filter: '' },
    0,
    50,
  )
  api.OpenItem.mockResolvedValueOnce(mail({ properties: [] }))
  await b.open(1)
  expect(api.OpenItem).toHaveBeenCalledWith(5, 12)
  expect(b.info.value?.title).toBe('Outside')
  setFiles([])
  await b.start()
  expect(b.email.value).toBeNull()
})

it('mentions what is unusual about the sender without a warning', () => {
  const text = 'This email has 2 From lines.'
  const view = mount(EmailReader, {
    props: { email: mail({ notices: [text] }), find: null },
  })
  const line = view.findAll('p').find((p) => p.text() === text)
  expect(line?.classes()).not.toContain('text-warn')
})

it('saves and prints the email with the keyboard', async () => {
  const view = mount(ExportButton, {
    props: { email: mail({ key: '7' }) },
    attachTo: document.body,
  })
  expect(view.text()).toContain('Print')
  const press = (key: string) => {
    const event = new KeyboardEvent('keydown', {
      key,
      ctrlKey: true,
      cancelable: true,
    })
    window.dispatchEvent(event)
    return event.defaultPrevented
  }
  api.PrintPage.mockResolvedValue('')
  expect(press('p')).toBe(true)
  expect(api.PrintPage).toHaveBeenCalledWith('7')
  expect(press('s')).toBe(true)
  await flushPromises()
  const items = [...document.querySelectorAll('[role="menuitem"]')]
  expect(items.map((i) => i.textContent?.slice(0, 3))).toEqual([
    'EML',
    'MSG',
    'Web',
    'PDF',
    'Pla',
    'Onl',
    'Tab',
  ])
  expect(press('x')).toBe(false)
})

it('has no saving in a list while the email is still opening', async () => {
  const view = mount(RowMenu, {
    props: { email: null },
    slots: { default: '<p>row</p>' },
    attachTo: document.body,
  })
  await view.get('p').trigger('contextmenu')
  await flushPromises()
  const items = () => [...document.querySelectorAll('[role="menuitem"]')]
  expect(items()).toHaveLength(7)
  expect(items().every((i) => i.hasAttribute('data-disabled'))).toBe(true)
  await view.setProps({ email: mail({}) })
  expect(items().some((i) => i.hasAttribute('data-disabled'))).toBe(false)
})

it('updates all changed files at once', async () => {
  const old = { status: 'changed', error: 'Update this file.' } as never
  setFiles([file(1, old), file(2, old), file(3)])
  const view = mount(FilesView)
  expect(view.text()).toContain('Needs an update')
  await view
    .findAll('button')
    .find((b) => b.text() === 'Update all')
    ?.trigger('click')
  await flushPromises()
  expect(api.Update.mock.calls).toEqual([[1], [2]])
})
