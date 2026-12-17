<template>
  <Teleport to="body">
    <div v-if="visible" class="modal-overlay" v-esc="() => $emit('close')">
      <div class="modal-panel max-w-sm">
        <p class="text-sm text-gray-700 dark:text-gray-200 mb-6">{{ message }}</p>
        <div class="flex gap-2 justify-end">
          <button class="btn-secondary" @click="cancel">{{ t('confirm.cancel') }}</button>
          <button class="btn-danger" ref="confirmBtn" @click="ok">{{ t('confirm.ok') }}</button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from '@/i18n'

const { t } = useI18n()

const visible = ref(false)
const message = ref('')
let resolvePromise: ((value: boolean) => void) | null = null

function show(msg: string): Promise<boolean> {
  message.value = msg
  visible.value = true
  return new Promise((resolve) => {
    resolvePromise = resolve
  })
}

function ok() {
  visible.value = false
  resolvePromise?.(true)
  resolvePromise = null
}

function cancel() {
  visible.value = false
  resolvePromise?.(false)
  resolvePromise = null
}

defineExpose({ show })
</script>
