<script setup lang="ts">
import { useTabs } from '@/composables/useTabs'
import type { Email } from '@/services/api'
import EmailTabs from './EmailTabs.vue'
import ExportButton from './ExportButton.vue'

defineProps<{
  email: Email | null
  problem: string
  loading: boolean
  hint: string // shown while nothing is open
  find: RegExp | null
}>()
const emit = defineEmits<{ preview: [email: Email, index: number] }>()
const { current } = useTabs()
</script>

<template>
  <section class="flex min-h-0 min-w-0 flex-col" aria-label="Email">
    <template v-if="email">
      <div class="flex shrink-0 items-center gap-3 px-6 pt-2">
        <p
          class="min-w-0 flex-1 truncate text-[13px] text-muted-foreground"
          :title="email.path"
        >
          {{ email.file
          }}<template v-if="email.folder"> / {{ email.folder }}</template>
        </p>
        <ExportButton :email="current ?? email" size="sm" />
      </div>
      <EmailTabs
        class="flex-1"
        :email="email"
        :find="find"
        @preview="(e, i) => emit('preview', e, i)"
      />
    </template>
    <div
      v-else
      class="flex h-full items-center justify-center px-10 text-center text-muted-foreground"
    >
      <p v-if="problem" class="select-text" role="alert">{{ problem }}</p>
      <p v-else>{{ loading ? 'Opening the email' : hint }}</p>
    </div>
  </section>
</template>
