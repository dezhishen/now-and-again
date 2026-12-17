<script setup lang="ts">
import type { TemplateParameter } from '@/types'

defineProps<{ param: TemplateParameter; inputType?: string }>()
const value = defineModel<any>({ required: true })
</script>

<template>
  <input
    v-model="value"
    :type="inputType || 'text'"
    :placeholder="param.placeholder || ''"
    :required="param.required"
    class="w-full rounded-md border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-700 px-3 py-2 text-sm"
  />
</template>
