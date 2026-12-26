<script setup lang="ts">
import { ref } from 'vue'

defineProps<{ url: string; name: string }>()
const failed = ref(false)
</script>

<template>
  <div class="flex h-full items-center justify-center overflow-auto p-6">
    <p v-if="failed" role="alert">
      This picture is damaged and can’t be shown. You can still save it.
    </p>
    <img
      v-else
      :src="url"
      :alt="name"
      class="max-h-full max-w-full bg-white object-contain shadow-md"
      @error="failed = true"
    />
  </div>
</template>
