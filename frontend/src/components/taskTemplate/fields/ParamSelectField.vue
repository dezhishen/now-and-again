<script setup lang="ts">
import type { TemplateParameter } from '@/types'

defineProps<{ param: TemplateParameter }>()
const value = defineModel<any>({ required: true })
</script>

<template>
  <select v-model="value" class="w-full rounded-md border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-700 px-3 py-2 text-sm">
    <option v-for="opt in param.options" :key="opt.value" :value="opt.value">{{ opt.label }}</option>
  </select>
</template>
