<script setup lang="ts">
import { computed } from 'vue'
import type { TemplateParameter } from '@/types'
import { arrayToText, textToArray } from '../paramUtils'

defineProps<{ param: TemplateParameter }>()
const value = defineModel<any>({ required: true })
const text = computed(() => arrayToText(value.value))

function onInput(event: Event) {
  value.value = textToArray((event.target as HTMLTextAreaElement).value)
}
</script>

<template>
  <textarea
    :value="text"
    :placeholder="param.placeholder || '每行一个值'"
    rows="3"
    class="w-full rounded-md border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-700 px-3 py-2 text-sm"
    @input="onInput"
  />
</template>
