<script setup lang="ts">
import { computed } from 'vue'
import { getIcsAuthDef } from '../icsAuthRegistry'

const props = defineProps<{
  authType: string
  apiKeys: { id: string; name: string; key_prefix: string }[]
  baseUrl: string
}>()
const apiKeyId = defineModel<string>('apiKeyId', { default: '' })
const appPassword = defineModel<string>('appPassword', { default: '' })
const fieldComponent = computed(() => getIcsAuthDef(props.authType).fieldComponent)
</script>

<template>
  <component
    :is="fieldComponent"
    v-model:api-key-id="apiKeyId"
    v-model:app-password="appPassword"
    :api-keys="apiKeys"
    :base-url="baseUrl"
  />
</template>
