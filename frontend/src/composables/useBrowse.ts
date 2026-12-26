import { computed, ref, shallowRef, triggerRef } from 'vue'
import { usePages } from '@/lib/pages'
import { treeRows } from '@/lib/tree'
import {
  api,
  message,
  type Email,
  type Listing,
  type ListRow,
  type Property,
  type TreeFolder,
} from '@/services/api'
import { useApp } from './useApp'

const source = ref(0)
const tree = shallowRef<TreeFolder[]>([])
const closed = shallowRef(new Set<number>())
const hidden = ref(false) // show folders that Outlook hides
const folder = shallowRef<TreeFolder | null>(null)
const how = ref<Listing>({ sort: 'date', up: false, filter: '' })
const all = ref(0) // items in the folder, before the filter
const problem = ref('')
const busy = ref(false)
const version = ref(0)
const selected = ref(-1)
const email = shallowRef<Email | null>(null)
const emailProblem = ref('')
const emailLoading = ref(false)
const info = shallowRef<{ title: string; rows: Property[] } | null>(null)

let listing = 0
let opening = 0
const pages = usePages<ListRow>(
  async (from, count) =>
    (
      await api.Items(
        source.value,
        folder.value?.id ?? 0,
        how.value,
        from,
        count,
      )
    ).rows,
)
const rows = computed(() => treeRows(tree.value, closed.value, hidden.value))

export function useBrowse() {
  const { readable, attempt } = useApp()

  function closeEmail() {
    opening++
    selected.value = -1
    email.value = null
    emailLoading.value = false
    emailProblem.value = ''
  }

  async function openFile(id: number) {
    source.value = id
    tree.value = []
    folder.value = null
    info.value = null
    problem.value = ''
    pages.reset(0)
    closeEmail()
    const mine = ++listing
    busy.value = true
    try {
      const got = (await api.Tree(id)) ?? []
      if (mine !== listing) return
      // A very long tree is easier to use when it starts closed.
      closed.value = new Set(got.length > 200 ? got.map((f) => f.id) : [])
      tree.value = got
    } catch (cause) {
      if (mine === listing) problem.value = message(cause)
      return
    } finally {
      if (mine === listing) busy.value = false
    }
    const shown = tree.value.filter((f) => !f.hidden)
    const first =
      shown.find((f) => f.path === 'Inbox') ??
      shown.find((f) => f.count) ??
      shown[0]
    if (first) await openFolder(first)
  }

  /** Opens the screen with the file that was open, or the first one. */
  async function start() {
    const ids = readable.value.map((f) => f.id)
    if (source.value && ids.includes(source.value) && tree.value.length) return
    const id = ids.includes(source.value) ? source.value : ids[0]
    if (id) await openFile(id)
    else {
      source.value = 0
      tree.value = []
      folder.value = null
      info.value = null
      pages.reset(0)
      closeEmail()
    }
  }

  async function openFolder(f: TreeFolder) {
    folder.value = f
    how.value = { ...how.value, filter: '' }
    void folderInfo()
    await list()
  }

  async function folderInfo() {
    const f = folder.value
    if (!f) return
    const got = await attempt(() => api.FolderInfo(source.value, f.id))
    if (got && folder.value === f && !email.value)
      info.value = { title: f.name, rows: got }
  }

  async function list() {
    const f = folder.value
    if (!f) return
    const mine = ++listing
    closeEmail()
    busy.value = true
    problem.value = ''
    try {
      const got = await api.Items(source.value, f.id, how.value, 0, 0)
      if (mine !== listing) return
      all.value = got.all
      pages.reset(got.total)
      if (got.total) await pages.load(0)
    } catch (cause) {
      if (mine !== listing) return
      all.value = 0
      pages.reset(0)
      problem.value = message(cause)
    } finally {
      if (mine === listing) {
        busy.value = false
        version.value++
      }
    }
  }

  async function sort(by: string) {
    const same = how.value.sort === by
    // Dates and sizes start with the newest and largest, names with A.
    const up = same ? !how.value.up : by !== 'date' && by !== 'size'
    how.value = { ...how.value, sort: by, up }
    await list()
  }

  async function open(position: number) {
    if (position < 0 || position >= pages.total.value) return
    selected.value = position
    const id = ++opening
    if (!pages.row(position)) await pages.load(position)
    const row = pages.row(position)
    if (!row || id !== opening) return
    emailLoading.value = true
    emailProblem.value = ''
    try {
      const got = await api.OpenItem(source.value, row.id)
      if (id !== opening) return
      email.value = got
      info.value = {
        title: got.subject || 'No subject',
        rows: got.properties ?? [],
      }
    } catch (cause) {
      if (id !== opening) return
      email.value = null
      emailProblem.value = message(cause)
    } finally {
      if (id === opening) emailLoading.value = false
    }
  }

  function toggle(id: number) {
    if (!closed.value.delete(id)) closed.value.add(id)
    triggerRef(closed)
  }

  return {
    source,
    tree,
    rows,
    hidden,
    folder,
    how,
    all,
    total: pages.total,
    row: pages.row,
    load: pages.load,
    problem,
    busy,
    version,
    selected,
    email,
    emailProblem,
    emailLoading,
    info,
    start,
    openFile,
    openFolder,
    list,
    sort,
    open,
    toggle,
  }
}
