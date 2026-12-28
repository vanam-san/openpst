<script setup lang="ts">
import { Check, TriangleAlert } from 'lucide-vue-next'
import { computed } from 'vue'
import AppMark from '@/components/app/AppMark.vue'
import ThemeButton from '@/components/app/ThemeButton.vue'
import { Button } from '@/components/ui/button'
import { useApp } from '@/composables/useApp'
import { count, drive, percent } from '@/lib/format'
import { api } from '@/services/api'

const { state, files, ready, queued, view, attempt, startIndexing } = useApp()

const counted = computed(() =>
  files.value.filter((f) =>
    ['ready', 'changed', 'indexing', 'waiting'].includes(f.status),
  ),
)
// The number of emails in a file is known once it has been opened.
const total = computed(() =>
  counted.value.reduce((n, f) => n + (f.total || f.emails), 0),
)
const done = computed(() => counted.value.reduce((n, f) => n + f.done, 0))
const unopened = computed(
  () =>
    counted.value.filter(
      (f) => ['waiting', 'indexing'].includes(f.status) && !f.total,
    ).length,
)
const finished = computed(() => !queued.value.length)
const share = computed(() => {
  if (finished.value) return 100
  // Files not opened yet are weighed by their size.
  const known = counted.value.filter((f) => f.total)
  const all = counted.value.reduce((n, f) => n + f.size, 0)
  const read = known.reduce((n, f) => n + (f.size * f.done) / f.total, 0)
  return Math.min(99, percent(read, all))
})
const slow = computed(() =>
  files.value.some((f) => f.drive.kind === 'Hard drive'),
)
</script>

<template>
  <main class="mx-auto flex h-full max-w-270 flex-col px-8 py-7">
    <header class="flex items-start gap-4">
      <AppMark class="mt-1 size-9 shrink-0" />
      <div class="flex-1" aria-live="polite">
        <h1 class="text-[28px] leading-tight font-semibold">
          {{
            finished
              ? 'Your email is indexed'
              : state?.running
                ? 'Indexing your email'
                : 'Indexing is paused'
          }}
        </h1>
        <p class="mt-1 text-muted-foreground">
          <template v-if="finished"
            >{{ count(total, 'email') }} ready to search</template
          >
          <template v-else
            >{{ count(done) }} of {{ count(total, 'email')
            }}<template v-if="unopened"
              >, and {{ count(unopened, 'file') }} not opened yet</template
            ></template
          >
        </p>
      </div>
      <p class="text-[40px] leading-11 font-semibold text-primary">
        {{ share }}%
      </p>
      <ThemeButton />
    </header>
    <div
      class="mt-4 h-3 shrink-0 overflow-hidden rounded-full bg-track"
      role="progressbar"
      aria-label="Indexing progress"
      :aria-valuenow="share"
      aria-valuemin="0"
      aria-valuemax="100"
    >
      <div
        class="h-full rounded-full bg-primary transition-[width]"
        :style="{ width: `${share}%` }"
      />
    </div>
    <div
      class="mt-6 min-h-0 overflow-auto rounded-lg border border-border bg-card"
    >
      <table class="w-full table-fixed text-left">
        <thead class="sticky top-0 bg-muted text-sm text-muted-foreground">
          <tr>
            <th class="px-4 py-2.5 font-medium">File</th>
            <th class="w-40 py-2.5 font-medium">Drive</th>
            <th class="w-28 py-2.5 font-medium">Emails</th>
            <th class="w-80 py-2.5 pr-4 font-medium">Status</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="f in files"
            :key="f.id"
            class="h-12 border-t border-border"
          >
            <td class="truncate px-4 font-medium" :title="f.path">
              {{ f.name }}
            </td>
            <td class="truncate pr-2">{{ drive(f.drive) }}</td>
            <td>
              {{
                f.total ? count(f.status === 'ready' ? f.emails : f.total) : ''
              }}
            </td>
            <td class="py-2 pr-4 text-sm">
              <template v-if="f.status === 'ready' || f.status === 'changed'">
                <span v-if="f.damaged" class="flex items-center gap-2 text-warn"
                  ><TriangleAlert class="size-4" aria-hidden="true" /> Indexed,
                  {{ count(f.damaged, 'email') }} partly damaged</span
                >
                <span v-else class="flex items-center gap-2"
                  ><Check class="size-4 text-primary" aria-hidden="true" />
                  Indexed</span
                >
              </template>
              <span
                v-else-if="f.status === 'indexing' && !f.total"
                class="text-muted-foreground"
                >Preparing</span
              >
              <template v-else-if="f.status === 'indexing'">
                {{ state?.running ? 'Indexing' : 'Paused' }},
                {{ percent(f.done, f.total) }}%
                <div class="mt-1 h-1.5 overflow-hidden rounded-full bg-track">
                  <div
                    class="h-full bg-primary"
                    :style="{ width: `${percent(f.done, f.total)}%` }"
                  />
                </div>
              </template>
              <span
                v-else-if="f.status === 'waiting'"
                class="text-muted-foreground"
                >{{
                  state?.running
                    ? `Waiting for drive ${f.drive.name}`
                    : 'Waiting'
                }}</span
              >
              <span v-else class="text-warn">
                <template v-if="f.status === 'failed'"
                  >{{ f.error || 'This file could not be read.' }}
                  <Button
                    variant="ghost"
                    size="sm"
                    class="h-7 px-1.5"
                    @click="attempt(() => api.Retry(f.id))"
                    >Try again</Button
                  ></template
                >
                <template v-else-if="f.status === 'missing'"
                  >Moved or disconnected</template
                >
                <template v-else>Needs a password</template>
              </span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="!finished" class="mt-4 text-sm text-muted-foreground">
      <template v-if="slow"
        >Files on the same mechanical drive are read one at a time, which is
        faster. </template
      >You can search each file as soon as it is indexed. If you close OpenPST,
      it will carry on from here next time.
    </p>
    <div class="flex-1" />
    <footer class="mt-5 flex shrink-0 justify-end gap-3">
      <Button variant="outline" @click="view = 'files'">Add files</Button>
      <Button
        v-if="!finished && state?.running"
        variant="outline"
        @click="attempt(() => api.PauseIndexing())"
        >Pause</Button
      >
      <Button v-else-if="!finished" variant="outline" @click="startIndexing"
        >Continue</Button
      >
      <Button :disabled="!ready.length" @click="view = 'search'"
        >Go to search</Button
      >
    </footer>
  </main>
</template>
