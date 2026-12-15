<script setup lang="ts">
import { useI18n } from '@/i18n'

const appPassword = defineModel<string>('appPassword', { default: '' })
const { t } = useI18n()
</script>

<template>
  <div class="space-y-2">
    <p class="text-xs text-gray-500">{{ t('ics.basicHint') }}</p>
    <div>
      <label class="text-xs text-gray-400 block mb-1">{{ t('ics.password') }}</label>
      <input v-model="appPassword" type="password" class="input" :placeholder="t('ics.passwordPlaceholder')" />
    </div>
  </div>
</template>
