<script setup lang="ts">
import type { TemplateParameter } from '@/types'

defineProps<{ param: TemplateParameter }>()
const value = defineModel<any>({ required: true })
</script>

<template>
  <label class="flex items-center gap-2 cursor-pointer">
    <input v-model="value" type="checkbox" class="rounded border-gray-300 text-green-500 focus:ring-green-500" />
    <span class="text-sm text-gray-700 dark:text-gray-300">{{ param.label }}</span>
  </label>
</template>
