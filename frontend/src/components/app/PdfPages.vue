<script setup lang="ts">
import type {
  PDFDocumentLoadingTask,
  PDFDocumentProxy,
  RenderTask,
} from 'pdfjs-dist'
import { ChevronLeft, ChevronRight, Minus, Plus } from 'lucide-vue-next'
import {
  onBeforeUnmount,
  onMounted,
  ref,
  shallowRef,
  useTemplateRef,
  watch,
} from 'vue'
import { Button } from '@/components/ui/button'
import { openPdf } from '@/lib/pdf'

const props = defineProps<{ url: string; name: string }>()
const canvas = useTemplateRef<HTMLCanvasElement>('canvas')
const area = useTemplateRef<HTMLElement>('area')
const pdf = shallowRef<PDFDocumentProxy | null>(null)
const page = ref(1)
const zoom = ref(100)
const problem = ref('')
let loading: PDFDocumentLoadingTask | null = null
let task: RenderTask | null = null
let turn = 0

onMounted(async () => {
  try {
    loading = await openPdf(props.url)
    pdf.value = await loading.promise
  } catch (cause) {
    const name = cause instanceof Error ? cause.name : ''
    problem.value =
      name === 'PasswordException'
        ? 'This PDF is protected by a password. Save it to open it in a PDF app.'
        : 'This PDF is damaged and can’t be shown. You can still save it.'
  }
})
onBeforeUnmount(() => {
  turn++
  task?.cancel()
  void loading?.destroy()
})

async function draw() {
  const el = canvas.value
  if (!pdf.value || !el) return
  const mine = ++turn
  task?.cancel()
  try {
    const p = await pdf.value.getPage(page.value)
    if (mine !== turn) return
    const density = window.devicePixelRatio || 1
    // 100% is the size on paper at 96 dots per inch.
    let scale = (zoom.value / 100) * (96 / 72)
    const base = p.getViewport({ scale: 1 })
    // Browsers refuse very large canvases.
    scale = Math.min(scale, 8000 / density / Math.max(base.width, base.height))
    const view = p.getViewport({ scale: scale * density })
    el.width = Math.floor(view.width)
    el.height = Math.floor(view.height)
    el.style.width = `${Math.floor(view.width / density)}px`
    task = p.render({ canvas: el, viewport: view })
    await task.promise
  } catch (cause) {
    if (
      mine === turn &&
      !(cause instanceof Error && cause.name === 'RenderingCancelledException')
    )
      problem.value = 'This page is damaged and can’t be shown.'
  }
}
watch([pdf, page, zoom], draw, { flush: 'post' })

function go(to: number) {
  page.value = Math.max(1, Math.min(pdf.value?.numPages ?? 1, to))
  problem.value = ''
  area.value?.scrollTo(0, 0)
}
</script>

<template>
  <div class="flex h-full flex-col">
    <div
      class="flex h-13 shrink-0 items-center justify-between border-b border-border bg-card px-4"
    >
      <div class="flex items-center gap-2">
        <Button
          variant="ghost"
          size="sm"
          :disabled="page <= 1"
          @click="go(page - 1)"
          ><ChevronLeft /> Previous</Button
        >
        <span class="min-w-24 text-center text-sm" aria-live="polite"
          >Page {{ page }} of {{ pdf?.numPages ?? '…' }}</span
        >
        <Button
          variant="ghost"
          size="sm"
          :disabled="!pdf || page >= pdf.numPages"
          @click="go(page + 1)"
          >Next <ChevronRight
        /></Button>
      </div>
      <div class="flex items-center gap-1">
        <Button
          variant="ghost"
          size="icon"
          aria-label="Zoom out"
          :disabled="zoom <= 25"
          @click="zoom -= 25"
          ><Minus
        /></Button>
        <span class="w-12 text-center text-sm">{{ zoom }}%</span>
        <Button
          variant="ghost"
          size="icon"
          aria-label="Zoom in"
          :disabled="zoom >= 300"
          @click="zoom += 25"
          ><Plus
        /></Button>
      </div>
    </div>
    <div
      ref="area"
      class="min-h-0 flex-1 overflow-auto p-6"
      tabindex="0"
      @keydown.page-down.prevent="go(page + 1)"
      @keydown.page-up.prevent="go(page - 1)"
    >
      <p v-if="problem" class="py-10 text-center" role="alert">{{ problem }}</p>
      <canvas
        v-show="pdf && !problem"
        ref="canvas"
        class="mx-auto bg-white shadow-md"
        role="img"
        :aria-label="`Page ${page} of ${name}`"
      />
    </div>
  </div>
</template>
