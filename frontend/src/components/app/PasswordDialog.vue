<script setup lang="ts">
import { Lock } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from '@/components/ui/dialog'
import { useApp } from '@/composables/useApp'
import { count } from '@/lib/format'
import { api } from '@/services/api'

const { locked, asked, asking, files, attempt } = useApp()
const password = ref('')
const visible = ref(false)
const wrong = ref(false)
const busy = ref(false)

const others = computed(
  () =>
    files.value.filter(
      (f) => f.id !== locked.value?.id && f.status !== 'skipped',
    ).length,
)

watch(
  () => locked.value?.id,
  () => {
    password.value = ''
    visible.value = wrong.value = false
  },
)

async function unlock() {
  const file = locked.value
  if (!file || busy.value) return
  busy.value = true
  const ok = await attempt(() => api.Unlock(file.id, password.value))
  busy.value = false
  wrong.value = ok === false
  if (ok) {
    asking.value = 0
    password.value = ''
    asked.value = [...asked.value, file.id]
  }
}

async function skip() {
  const file = locked.value
  if (!file) return
  asking.value = 0
  password.value = ''
  asked.value = [...asked.value, file.id]
  await attempt(() => api.Skip(file.id))
}
</script>

<template>
  <Dialog :open="!!locked" @update:open="(open) => !open && skip()">
    <DialogContent
      v-if="locked"
      class="gap-0 rounded-lg p-8 text-[15px] sm:max-w-125"
      :show-close-button="false"
      @interact-outside.prevent
    >
      <form @submit.prevent="unlock">
        <div class="flex gap-3.5">
          <Lock class="mt-1 size-6 text-primary" aria-hidden="true" />
          <div class="min-w-0">
            <DialogTitle
              class="text-[22px] leading-tight font-semibold break-words"
              >{{ locked.name }} needs a password</DialogTitle
            >
            <DialogDescription
              class="mt-1 font-mono text-[13px] break-all text-muted-foreground"
              >{{ locked.path }}</DialogDescription
            >
          </div>
        </div>
        <label for="pst-password" class="mt-5 block text-sm font-medium"
          >File password</label
        >
        <input
          id="pst-password"
          v-model="password"
          :type="visible ? 'text' : 'password'"
          class="mt-1.5 h-11 w-full rounded-md border border-input bg-card px-3 aria-invalid:border-destructive"
          autocomplete="off"
          spellcheck="false"
          :aria-invalid="wrong"
          aria-describedby="pst-password-error"
          @input="wrong = false"
        />
        <p
          id="pst-password-error"
          class="mt-1.5 text-sm text-destructive"
          role="alert"
        >
          <template v-if="wrong"
            >That password is wrong. Check capital letters and try
            again.</template
          >
        </p>
        <label class="mt-2 flex w-fit items-center gap-2 text-sm">
          <input
            v-model="visible"
            type="checkbox"
            class="size-4.5 accent-primary"
          />
          Show password
        </label>
        <p class="mt-6 text-sm text-muted-foreground">
          <template v-if="others"
            >If you skip this file, the other
            {{ others === 1 ? 'one is' : `${count(others)} are` }} still
            indexed. </template
          >OpenPST can’t recover a lost password.
        </p>
        <div class="mt-5 flex justify-end gap-3">
          <Button type="button" variant="outline" @click="skip"
            >Skip this file</Button
          >
          <Button type="submit" :disabled="busy || !password"
            >Unlock file</Button
          >
        </div>
      </form>
    </DialogContent>
  </Dialog>
</template>
