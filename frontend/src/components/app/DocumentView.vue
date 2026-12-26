<script setup lang="ts">
import type { Preview } from '@/services/api'

defineProps<{ blocks: NonNullable<Preview['blocks']>; more: boolean }>()
const styles: Record<string, string> = {
  h1: 'mt-6 text-2xl font-semibold',
  h2: 'mt-5 text-xl font-semibold',
  h3: 'mt-4 text-lg font-semibold',
  h4: 'mt-3 font-semibold',
  li: 'ml-6 list-item list-disc',
  p: 'mt-2',
}
</script>

<template>
  <div class="h-full overflow-auto p-6" tabindex="0">
    <div
      class="mx-auto min-h-full max-w-200 bg-card px-14 py-10 break-words shadow-md select-text"
    >
      <template v-for="(b, i) in blocks" :key="i">
        <table
          v-if="b.style === 'table'"
          class="my-4 w-full border-collapse text-sm"
        >
          <tbody>
            <tr v-for="(r, y) in b.rows" :key="y">
              <td
                v-for="(c, x) in r"
                :key="x"
                class="border border-edge px-2 py-1 align-top whitespace-pre-wrap"
              >
                {{ c }}
              </td>
            </tr>
          </tbody>
        </table>
        <component
          :is="/^h[1-4]$/.test(b.style) ? b.style : 'p'"
          v-else
          class="min-h-3 whitespace-pre-wrap"
          :class="styles[b.style] ?? styles.p"
          ><span
            v-for="(r, k) in b.runs"
            :key="k"
            :class="{
              'font-semibold': r.bold,
              italic: r.italic,
              underline: r.underline,
            }"
            >{{ r.text }}</span
          ></component
        >
      </template>
      <p v-if="!blocks.length" class="text-muted-foreground">
        This document has no text.
      </p>
      <p v-if="more" class="mt-6 text-sm text-muted-foreground">
        This is only the first part of the document. Save the file to see all of
        it.
      </p>
    </div>
  </div>
</template>
