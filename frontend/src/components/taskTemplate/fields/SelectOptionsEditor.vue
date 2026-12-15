<script setup lang="ts">
import type { TemplateParameter } from '@/types'

const props = defineProps<{ param: TemplateParameter }>()

function onInput(event: Event) {
  const lines = (event.target as HTMLTextAreaElement).value.split('\n').filter(Boolean)
  props.param.options = lines.map(line => {
    const [label, ...rest] = line.split(':')
    return { label: label.trim(), value: rest.join(':').trim() || label.trim() }
  })
}
</script>

<template>
  <div class="mt-2">
    <p class="text-xs text-gray-400 mb-1">选项（每行一个，格式：label: value）</p>
    <textarea
      :value="(param.options || []).map(o => o.label + ': ' + o.value).join('\n')"
      rows="3"
      class="w-full rounded border dark:border-gray-600 bg-white dark:bg-gray-700 px-2 py-1 text-xs"
      placeholder="正常: normal&#10;异常: abnormal"
      @input="onInput"
    />
  </div>
</template>
