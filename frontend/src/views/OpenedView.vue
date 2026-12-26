<script setup lang="ts">
import { ArrowLeft } from 'lucide-vue-next'
import EmailTabs from '@/components/app/EmailTabs.vue'
import ExportButton from '@/components/app/ExportButton.vue'
import { Button } from '@/components/ui/button'
import { useApp } from '@/composables/useApp'
import { useTabs } from '@/composables/useTabs'

const { current } = useTabs()
const { opened, ready, view, preview } = useApp()
</script>

<template>
  <div v-if="opened" class="flex h-full flex-col bg-card">
    <header
      class="flex shrink-0 items-center gap-3 border-b border-border px-6 py-3"
    >
      <p
        class="min-w-0 flex-1 truncate font-mono text-[13px] text-muted-foreground select-text"
        :title="opened.path"
      >
        {{ opened.path }}
      </p>
      <Button
        variant="outline"
        @click="view = ready.length ? 'search' : 'files'"
        ><ArrowLeft v-if="!ready.length" />
        {{ ready.length ? 'Search all files' : 'Add files' }}</Button
      >
      <ExportButton :email="current ?? opened" />
    </header>
    <EmailTabs
      class="mx-auto min-h-0 w-full max-w-240 flex-1"
      :email="opened"
      :find="null"
      @preview="(e, i) => preview(e, i, 'opened')"
    />
  </div>
</template>
