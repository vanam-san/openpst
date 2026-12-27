<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from '@/components/ui/dialog'
import { useApp } from '@/composables/useApp'
import { useExport } from '@/composables/useExport'
import { nameFields, sampleName } from '@/lib/kinds'
import type { Options } from '@/services/api'

const { state } = useApp()
const { target, status, run } = useExport()
const o = ref<Options | null>(null)
const busy = ref(false)

watch(target, (now) => {
  if (now && state.value) o.value = { ...state.value.settings.export }
})
const whole = computed(() => target.value?.folder === 0)
const sample = computed(() => {
  if (!o.value) return ''
  const ending = { html: '.html', eml: '.eml', msg: '.msg', txt: '.txt' }[
    o.value.format
  ]
  return sampleName(o.value.name, ending ?? '.html')
})

async function save() {
  if (!o.value || busy.value) return
  busy.value = true
  await run({ ...o.value, subfolders: whole.value || o.value.subfolders })
  busy.value = false
}
const whats = [
  { id: 'emails', text: 'Emails and other items' },
  { id: 'attachments', text: 'Only the attachments' },
  { id: 'properties', text: 'A table of all properties (CSV)' },
]
const formats = [
  { id: 'html', text: 'Web page (HTML)' },
  { id: 'eml', text: 'EML, for most mail apps' },
  { id: 'msg', text: 'MSG, for Outlook' },
  { id: 'txt', text: 'Plain text (TXT)' },
  { id: 'original', text: 'Only the message text, as it was stored' },
]
const check = 'flex w-fit items-center gap-2.5 text-sm'
const box = 'size-4.5 shrink-0 accent-primary'
</script>

<template>
  <Dialog :open="!!target" @update:open="(open) => !open && (target = null)">
    <DialogContent
      v-if="target && o"
      class="max-h-[92vh] gap-0 overflow-y-auto rounded-lg p-7 text-[15px] sm:max-w-140"
    >
      <form @submit.prevent="save">
        <DialogTitle
          class="pr-8 text-[20px] leading-tight font-semibold break-words"
          >Export {{ target.name }}</DialogTitle
        >
        <DialogDescription class="mt-1 text-muted-foreground"
          >{{
            whole ? 'Everything in this file.' : 'The items in this folder.'
          }}
          Your file is not changed.</DialogDescription
        >
        <fieldset class="mt-5 space-y-2">
          <legend class="mb-2 text-sm font-medium">What to save</legend>
          <label v-for="w in whats" :key="w.id" :class="check"
            ><input
              v-model="o.what"
              type="radio"
              :value="w.id"
              :class="box"
            />{{ w.text }}</label
          >
        </fieldset>
        <template v-if="o.what === 'emails'">
          <label class="mt-5 block text-sm font-medium"
            >Format
            <select
              v-model="o.format"
              class="mt-1.5 h-10 w-full rounded-md border border-input bg-card px-2.5 text-[15px] font-normal"
            >
              <option v-for="f in formats" :key="f.id" :value="f.id">
                {{ f.text }}
              </option>
            </select>
          </label>
          <label class="mt-4 block text-sm font-medium" for="export-name"
            >File names</label
          >
          <input
            id="export-name"
            v-model="o.name"
            type="text"
            class="mt-1.5 h-10 w-full rounded-md border border-input bg-card px-2.5 font-mono text-[13px]"
            spellcheck="false"
            autocomplete="off"
            aria-describedby="export-sample"
          />
          <div class="mt-1.5 flex flex-wrap gap-1">
            <button
              v-for="f in nameFields"
              :key="f"
              type="button"
              class="rounded border border-border bg-muted px-1.5 py-0.5 font-mono text-xs hover:bg-accent"
              :title="`Add ${f} to the name`"
              @click="o.name = `${o.name.trimEnd()} ${f}`.trimStart()"
            >
              {{ f }}
            </button>
          </div>
          <p
            id="export-sample"
            class="mt-1.5 text-[13px] break-words text-muted-foreground"
          >
            Example: {{ sample }}
          </p>
        </template>
        <fieldset class="mt-5 space-y-2">
          <legend class="sr-only">Choices</legend>
          <label v-if="!whole" :class="check"
            ><input v-model="o.subfolders" type="checkbox" :class="box" />Also
            the folders inside</label
          >
          <template v-if="o.what !== 'properties'">
            <label :class="check"
              ><input v-model="o.keep" type="checkbox" :class="box" />Make the
              same folders on disk</label
            >
            <label v-if="o.what === 'emails'" :class="check"
              ><input v-model="o.files" type="checkbox" :class="box" />Save
              attachments as separate files too</label
            >
            <template v-if="o.what === 'emails' && o.format === 'html'">
              <label :class="check"
                ><input v-model="o.embed" type="checkbox" :class="box" />Put
                attachments inside each page</label
              >
              <label :class="check"
                ><input v-model="o.headers" type="checkbox" :class="box" />Add
                internet headers</label
              >
              <label :class="check"
                ><input
                  v-model="o.properties"
                  type="checkbox"
                  :class="box"
                />Add all properties</label
              >
            </template>
            <label :class="check"
              ><input v-model="o.hidden" type="checkbox" :class="box" />Include
              attachments that Outlook hides</label
            >
          </template>
        </fieldset>
        <div class="mt-7 flex justify-end gap-3">
          <Button type="button" variant="outline" @click="target = null"
            >Cancel</Button
          >
          <Button type="submit" :disabled="busy || status?.running"
            >Choose where to save</Button
          >
        </div>
      </form>
    </DialogContent>
  </Dialog>
</template>
