<script setup lang="ts">
import { computed, ref } from 'vue'
import { Button } from '@/components/ui/button'
import type { Preview } from '@/services/api'

const props = defineProps<{ sheets: NonNullable<Preview['sheets']> }>()
const at = ref(0)
const sheet = computed(() => props.sheets[at.value])
const width = computed(() =>
  Math.max(1, ...(sheet.value?.rows ?? []).map((r) => r?.length ?? 0)),
)
function column(i: number): string {
  let name = ''
  for (let n = i + 1; n > 0; n = Math.floor((n - 1) / 26))
    name = String.fromCharCode(65 + ((n - 1) % 26)) + name
  return name
}
</script>

<template>
  <div class="flex h-full flex-col bg-card">
    <div
      v-if="sheets.length > 1"
      class="flex shrink-0 gap-1 overflow-x-auto border-b border-border p-2"
    >
      <Button
        v-for="(s, i) in sheets"
        :key="i"
        variant="outline"
        size="sm"
        :aria-pressed="i === at"
        @click="at = i"
        >{{ s.name }}</Button
      >
    </div>
    <div class="min-h-0 flex-1 overflow-auto" tabindex="0">
      <p v-if="!sheet?.rows?.length" class="p-6 text-muted-foreground">
        This sheet is empty.
      </p>
      <table v-else class="border-collapse text-sm select-text">
        <thead>
          <tr class="sticky top-0 bg-muted text-muted-foreground">
            <th class="border border-border px-2 py-1" />
            <th
              v-for="c in width"
              :key="c"
              class="border border-border px-2 py-1 font-normal"
            >
              {{ column(c - 1) }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(r, i) in sheet.rows" :key="i">
            <th
              class="border border-border bg-muted px-2 py-1 text-right font-normal text-muted-foreground"
            >
              {{ i + 1 }}
            </th>
            <td
              v-for="c in width"
              :key="c"
              class="max-w-80 border border-border px-2 py-1 align-top break-words whitespace-pre-wrap"
            >
              {{ r?.[c - 1] }}
            </td>
          </tr>
        </tbody>
      </table>
      <p v-if="sheet?.more" class="p-3 text-sm text-muted-foreground">
        This is only the first part of the sheet. Save the file to see all of
        it.
      </p>
    </div>
  </div>
</template>
