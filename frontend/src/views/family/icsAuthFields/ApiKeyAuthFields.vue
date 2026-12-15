<script setup lang="ts">
import { useI18n } from '@/i18n'

defineProps<{
  apiKeys: { id: string; name: string; key_prefix: string }[]
  baseUrl: string
}>()
const apiKeyId = defineModel<string>('apiKeyId', { default: '' })
const { t } = useI18n()
</script>

<template>
  <div>
    <label class="text-xs text-gray-400 block mb-1">{{ t('ics.selectKey') }}</label>
    <select v-model="apiKeyId" class="input">
      <option value="">{{ t('ics.select') }}</option>
      <option v-for="k in apiKeys" :key="k.id" :value="k.id">{{ k.name }} ({{ k.key_prefix }})</option>
    </select>
    <p class="text-xs text-gray-400 mt-1">
      {{ t('ics.noKeyHint') }}<router-link to="/api-keys" class="text-primary underline">{{ t('ics.createKey') }}</router-link>
    </p>
    <p class="text-xs text-gray-500 mt-2">
      💡 {{ t('ics.keyUrlHint') }}<br />
      <code class="text-primary">{{ baseUrl }}/api/ics/xxx.ics?key=你的API_KEY</code>
    </p>
  </div>
</template>
