<script setup lang="ts">
import { Mail, X } from 'lucide-vue-next'
import { watch } from 'vue'
import { useTabs } from '@/composables/useTabs'
import type { Email } from '@/services/api'
import EmailReader from './EmailReader.vue'

const props = defineProps<{ email: Email; find: RegExp | null }>()
const emit = defineEmits<{ preview: [email: Email, index: number] }>()
const { inner, place, current, show, open, close } = useTabs()

watch(() => props.email, show, { immediate: true })

function look(index: number) {
  const email = current.value
  if (!email) return
  const a = email.attachments?.find((x) => x.index === index)
  if (a?.preview === 'email') void open(email, index)
  else emit('preview', email, index)
}
const tab =
  'flex h-9 min-w-0 items-center gap-1.5 rounded-t-md border border-b-0 px-3 text-sm'
</script>

<template>
  <div class="flex min-h-0 flex-col">
    <div
      v-if="inner.length"
      class="flex shrink-0 gap-1 overflow-x-auto border-b border-border bg-muted px-4 pt-1.5"
      role="group"
      aria-label="Emails inside this email"
    >
      <button
        type="button"
        :class="[
          tab,
          place === 0
            ? 'border-border bg-card font-medium'
            : 'border-transparent text-muted-foreground',
        ]"
        :aria-pressed="place === 0"
        @click="place = 0"
      >
        <Mail class="size-3.5 shrink-0" aria-hidden="true" />
        <span class="whitespace-nowrap">Outermost message</span>
      </button>
      <div
        v-for="(e, i) in inner"
        :key="e.key"
        class="flex min-w-24 items-center"
        :class="[
          tab,
          'pr-1',
          place === i + 1
            ? 'border-border bg-card font-medium'
            : 'border-transparent text-muted-foreground',
        ]"
      >
        <button
          type="button"
          class="max-w-52 min-w-0 flex-1 truncate text-left"
          :title="e.subject || 'No subject'"
          :aria-pressed="place === i + 1"
          @click="place = i + 1"
        >
          {{ e.subject || 'No subject' }}
        </button>
        <button
          type="button"
          class="rounded p-0.5 hover:bg-accent"
          :aria-label="`Close ${e.subject || 'No subject'}`"
          @click="close(i + 1)"
        >
          <X class="size-3.5" />
        </button>
      </div>
    </div>
    <EmailReader
      v-if="current"
      class="min-h-0 flex-1"
      :email="current"
      :find="place ? null : find"
      @preview="look"
    />
  </div>
</template>
