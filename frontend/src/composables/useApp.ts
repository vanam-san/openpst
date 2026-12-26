import { computed, ref, shallowRef } from 'vue'
import {
  api,
  message,
  on,
  type Email,
  type MailFile,
  type Rejected,
  type State,
} from '@/services/api'
import { useTheme, type Theme } from './useTheme'
import { useToasts } from './useToasts'

export type View =
  'files' | 'indexing' | 'search' | 'browse' | 'attachment' | 'opened'

const state = shallowRef<State | null>(null)
const view = ref<View>('files')
const back = ref<View>('search') // where the attachment screen returns to
const opened = shallowRef<Email | null>(null) // a MSG or EML file opened by itself
const shown = shallowRef<Email | null>(null) // the email whose attachment is shown
const shownIndex = ref(0)
const link = ref('') // a link waiting for the user's yes
const asked = ref<number[]>([]) // protected files the user has already answered for

const files = computed<MailFile[]>(() => state.value?.files ?? [])
const ready = computed(() =>
  files.value.filter((f) => f.status === 'ready' || f.status === 'changed'),
)
const queued = computed(() =>
  files.value.filter((f) => f.status === 'waiting' || f.status === 'indexing'),
)
const asking = ref(0) // the protected file the user wants to unlock now
const locked = computed(
  () =>
    files.value.find(
      (f) =>
        f.id === asking.value &&
        (f.status === 'locked' || f.status === 'skipped'),
    ) ??
    files.value.find(
      (f) => f.status === 'locked' && !asked.value.includes(f.id),
    ),
)
// Folders can be read before a file is indexed.
const readable = computed(() =>
  files.value.filter(
    (f) =>
      (f.type === 'PST' || f.type === 'OST') &&
      !['locked', 'skipped', 'missing', 'failed'].includes(f.status),
  ),
)

export function useApp() {
  const { show } = useToasts()
  const { theme } = useTheme()

  /** Runs a Go call and shows its error, if any, to the user. */
  async function attempt<T>(call: () => Promise<T>): Promise<T | undefined> {
    try {
      return await call()
    } catch (cause) {
      show(message(cause), { problem: true })
      return undefined
    }
  }

  function reject(list: Rejected[] | null | undefined) {
    if (!list?.length) return
    const lines = list.slice(0, 4).map((r) => `${r.name}: ${r.reason}`)
    if (list.length > 4) lines.push(`and ${list.length - 4} more.`)
    show(lines.join('\n'), { problem: true })
  }

  async function refresh() {
    const now = await attempt(() => api.State())
    if (now) state.value = now
  }

  async function openFile(path: string) {
    const email = await attempt(() => api.OpenFile(path))
    if (!email) return
    opened.value = email
    view.value = 'opened'
  }

  /** Opens files that came from Windows, such as a double-clicked MSG file. */
  async function receive() {
    const paths = (await attempt(() => api.Received())) ?? []
    const single: string[] = []
    const rest: string[] = []
    const known = files.value.map((f) => f.path.toLowerCase())
    for (const p of paths) {
      if (/\.(msg|eml)$/i.test(p)) single.push(p)
      else if (!known.includes(p.toLowerCase())) rest.push(p)
    }
    if (rest.length) {
      reject(await attempt(() => api.AddFiles(rest)))
      view.value = 'files'
    }
    const last = single.at(-1)
    if (last) await openFile(last)
  }

  /** Call once, from the root component. */
  async function start() {
    on<State>('state', (now) => {
      state.value = now
    })
    on<Rejected[]>('dropped', (list) => {
      reject(list)
      if (view.value !== 'indexing') view.value = 'files'
      void refresh()
    })
    on('received', () => void receive())
    await refresh()
    theme.value = (state.value?.settings.theme as Theme) ?? 'system'
    if (state.value?.running || queued.value.some((f) => f.done > 0))
      view.value = 'indexing'
    else if (ready.value.length && !queued.value.length) view.value = 'search'
    await receive()
  }

  function preview(email: Email, index: number, from: View) {
    shown.value = email
    shownIndex.value = index
    if (from !== 'attachment') back.value = from
    view.value = 'attachment'
  }

  async function startIndexing() {
    await attempt(() => api.StartIndexing())
    view.value = 'indexing'
  }

  return {
    state,
    files,
    ready,
    queued,
    locked,
    asked,
    asking,
    readable,
    view,
    back,
    opened,
    shown,
    shownIndex,
    link,
    attempt,
    reject,
    refresh,
    openFile,
    preview,
    start,
    startIndexing,
  }
}
