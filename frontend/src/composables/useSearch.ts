import { computed, reactive, ref, shallowRef, watch } from 'vue'
import { usePages } from '@/lib/pages'
import {
  api,
  message,
  type Email,
  type Folder,
  type Query,
  type Row,
  type Term,
} from '@/services/api'
import { pattern } from '@/lib/highlight'
import { fromField } from '@/lib/format'

export interface Filters {
  text: string
  sender: string
  recipient: string
  from: string // yyyy-mm-dd
  until: string
  files: boolean
  oldest: boolean
  folder: string // "<source id>/<path>", or empty
  kind: string // "email", "contact" and so on, or empty for everything
}

const filters = reactive<Filters>({
  text: '',
  sender: '',
  recipient: '',
  from: '',
  until: '',
  files: false,
  oldest: false,
  folder: '',
  kind: '',
})
const unselected = ref<number[]>([])
const folders = shallowRef<Folder[]>([])
const terms = shallowRef<Term[]>([])
const busy = ref(false)
const problem = ref('')
const selected = ref(-1) // position in the results
const email = shallowRef<Email | null>(null)
const emailProblem = ref('')
const emailLoading = ref(false)

let search = 0 // id of the newest search, in this file
let result = 0 // id the service gave its results
let opening = 0
let openRow: Row | null = null // the email on screen, or being opened
const pages = usePages<Row>((from, count) => api.Page(result, from, count))
const { total, load, row } = pages
const searched = ref('') // the files as they were in the last search

/** Makes the query for the service, or null when no file is selected. */
export function buildQuery(
  f: Filters,
  selectedFiles: number[],
  allFiles: number,
  known: Folder[],
): Query | null {
  if (!selectedFiles.length) return null
  let inFolders: number[] = []
  if (f.folder) {
    const at = f.folder.indexOf('/')
    const source = Number(f.folder.slice(0, at))
    const path = f.folder.slice(at + 1)
    inFolders = known
      .filter(
        (k) =>
          k.source === source &&
          (k.path === path || k.path.startsWith(`${path}/`)),
      )
      .map((k) => k.id)
  }
  return {
    text: f.text,
    sender: f.sender,
    recipient: f.recipient,
    from: fromField(f.from),
    until: fromField(f.until, 1), // the last day counts too
    files: f.files,
    sources: selectedFiles.length === allFiles ? [] : selectedFiles,
    folders: inFolders,
    oldest: f.oldest,
    kind: f.kind,
  }
}

export function useSearch() {
  const find = computed(() => pattern(terms.value))
  const filtered = computed(
    () =>
      !!(
        filters.text ||
        filters.sender ||
        filters.recipient ||
        filters.from ||
        filters.until ||
        filters.files ||
        filters.folder ||
        filters.kind
      ),
  )

  /** Searches again. With keep, the email on screen and the place in the list stay. */
  async function run(fileIds: number[], keep = false) {
    const id = ++search
    const chosen = fileIds.filter((f) => !unselected.value.includes(f))
    const query = buildQuery(filters, chosen, fileIds.length, folders.value)
    problem.value = ''
    if (!query) {
      reset(0, [])
      busy.value = false
      return
    }
    busy.value = true
    try {
      const found = await api.Search(query)
      if (id !== search) return
      result = found.id
      if (keep && openRow && chosen.includes(openRow.source)) {
        terms.value = found.terms ?? []
        pages.reset(found.total)
        selected.value = -1
        await pages.again()
        if (id === search)
          selected.value = pages.find((r) => r.id === openRow?.id)
        return
      }
      reset(found.total, found.terms ?? [])
      if (found.total) await (keep ? pages.again() : load(0))
    } catch (cause) {
      if (id !== search) return
      reset(0, [])
      problem.value = message(cause)
    } finally {
      if (id === search) busy.value = false
    }
  }

  function reset(n: number, found: Term[]) {
    pages.reset(n)
    terms.value = found
    selected.value = -1
    opening++ // an email that is still being opened no longer belongs here
    openRow = null
    email.value = null
    emailLoading.value = false
    emailProblem.value = ''
  }

  async function open(position: number) {
    if (position < 0 || position >= total.value) return
    selected.value = position
    const id = ++opening
    if (!row(position)) await load(position)
    const target = row(position)
    if (!target || id !== opening) return
    openRow = target
    emailLoading.value = true
    emailProblem.value = ''
    try {
      const got = await api.Open(target.id)
      if (id === opening) email.value = got
    } catch (cause) {
      if (id !== opening) return
      email.value = null
      emailProblem.value = message(cause)
    } finally {
      if (id === opening) emailLoading.value = false
    }
  }

  async function loadFolders() {
    folders.value = (await api.Folders()) ?? []
    // The file of the chosen folder may have been removed.
    const source = parseInt(filters.folder)
    if (filters.folder && !folders.value.some((f) => f.source === source))
      filters.folder = ''
  }

  function clear() {
    Object.assign(filters, {
      text: '',
      sender: '',
      recipient: '',
      from: '',
      until: '',
      files: false,
      folder: '',
      kind: '',
    })
  }

  return {
    filters,
    unselected,
    folders,
    total,
    terms,
    find,
    filtered,
    busy,
    problem,
    selected,
    email,
    emailProblem,
    emailLoading,
    searched,
    run,
    load,
    row,
    open,
    loadFolders,
    clear,
  }
}

/** Saves which files are selected, whenever that changes. */
export function rememberSelection() {
  watch(unselected, (ids) => void api.SetUnselected(ids))
}
