<script setup lang="ts">
import { useEventListener, useResizeObserver } from '@vueuse/core'
import { computed, ref, useTemplateRef, watch } from 'vue'
import { useApp } from '@/composables/useApp'
import { links, markDocument } from '@/lib/highlight'
import type { Email } from '@/services/api'
import MarkedText from './MarkedText.vue'

const props = defineProps<{ email: Email; find: RegExp | null }>()
const { link } = useApp()

// The body is shown in a frame that can't run scripts, and whose policy lets it load nothing.
// Go has also removed everything active or remote from the HTML before it gets here.
const page = computed(
  () => `<!doctype html><html><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'">
<style>html{background:#fff;color:#16222b;overflow-y:hidden}body{margin:0;padding:16px 20px 20px;font:15px/1.5 "Segoe UI",sans-serif;overflow-wrap:break-word}
img{max-width:100%}[data-href]{color:#0b5f73;text-decoration:underline;cursor:pointer}[data-href]:focus-visible{outline:3px solid #e0a100}mark{background:#ffe08a;color:#16222b}</style>
</head><body>${props.email.html}</body></html>`,
)
const frame = useTemplateRef<HTMLIFrameElement>('frame')
const inner = ref<Document | null>(null)
const height = ref(200)

function fit() {
  const doc = inner.value
  if (!doc?.body) return
  const wide = doc.documentElement.scrollWidth > doc.documentElement.clientWidth
  height.value = Math.max(
    80,
    Math.ceil(doc.body.getBoundingClientRect().height) + (wide ? 18 : 0),
  )
}

function loaded() {
  const doc = frame.value?.contentDocument ?? null
  inner.value = doc
  if (!doc) return
  markDocument(doc.body, props.find)
  fit()
  // Shows a match further down in a long email. A match already in view stays where it is.
  requestAnimationFrame(() =>
    doc.querySelector('mark')?.scrollIntoView({ block: 'nearest' }),
  )
}

useResizeObserver(() => inner.value?.body ?? null, fit)

function follow(event: Event) {
  if (event instanceof KeyboardEvent && event.key !== 'Enter') return
  const target = event.target as Element | null
  const href = target?.closest?.('[data-href]')?.getAttribute('data-href')
  if (!href) return
  event.preventDefault()
  link.value = href
}
useEventListener(inner, ['click', 'keydown'], follow)
// The frame keeps its keys to itself. The shortcuts of the app must work there too.
useEventListener(inner, 'keydown', (event: KeyboardEvent) => {
  if (!event.ctrlKey || !/^[spf]$/i.test(event.key)) return
  const { key, ctrlKey, altKey, shiftKey, repeat } = event
  const same = { key, ctrlKey, altKey, shiftKey, repeat, cancelable: true }
  if (!window.dispatchEvent(new KeyboardEvent('keydown', same)))
    event.preventDefault()
})

const lines = computed(() => links(props.email.text))
watch(
  () => props.email.key,
  () => (height.value = 200),
)
</script>

<template>
  <iframe
    v-if="email.html"
    ref="frame"
    :srcdoc="page"
    sandbox="allow-same-origin"
    title="Message"
    class="block w-full rounded-md border border-border bg-white"
    :style="{ height: `${height}px` }"
    @load="loaded"
  />
  <p
    v-else-if="email.text.trim()"
    class="break-words whitespace-pre-wrap select-text"
  >
    <template v-for="(p, i) in lines" :key="i"
      ><a
        v-if="p.href"
        href="#"
        class="text-primary underline"
        @click.prevent="link = p.href"
        >{{ p.text }}</a
      ><MarkedText v-else :text="p.text" :find="find"
    /></template>
  </p>
  <p v-else class="text-muted-foreground">This email has no text.</p>
</template>
