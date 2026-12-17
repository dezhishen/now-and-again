<script setup lang="ts">
import type { TemplateParameter } from '@/types'

defineProps<{
  param: TemplateParameter
  groups?: { id: string; name: string }[]
}>()
const value = defineModel<any>({ required: true })
</script>

<template>
  <select v-model="value" class="w-full rounded-md border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-700 px-3 py-2 text-sm">
    <option value="">-- 选择小组 --</option>
    <option v-for="g in groups || []" :key="g.id" :value="g.id">{{ g.name }}</option>
  </select>
</template>
