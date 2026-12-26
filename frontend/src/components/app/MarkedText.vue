<script setup lang="ts">
import { computed } from 'vue'
import { highlight } from '@/lib/highlight'

const props = defineProps<{ text: string; find: RegExp | null }>()
const pieces = computed(() => highlight(props.text, props.find))
</script>

<template>
  <template v-for="(p, i) in pieces" :key="i"
    ><mark v-if="p.hit">{{ p.text }}</mark
    ><template v-else>{{ p.text }}</template></template
  >
</template>
