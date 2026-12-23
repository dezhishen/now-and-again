<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from '@/i18n'
import type { Todo } from '@/types'

const props = defineProps<{
  todo: Todo
  showDate?: boolean
}>()

const emit = defineEmits<{
  (e: 'done', todo: Todo): void
  (e: 'skip', todo: Todo): void
}>()

const { t, locale } = useI18n()
const localeCode = computed(() => locale.value === 'en' ? 'en-US' : 'zh-CN')

const title = computed(() => props.todo.task?.name || props.todo.task_name || props.todo.task_id)
const dueValue = computed(() => props.todo.due_date || props.todo.due_start)

function formatDue(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  const options: Intl.DateTimeFormatOptions = props.showDate
    ? { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' }
    : { hour: '2-digit', minute: '2-digit' }
  return date.toLocaleString(localeCode.value, options)
}
</script>

<template>
  <div
    data-testid="calendar-todo-item"
    class="card !p-2 flex items-start gap-1.5 min-w-0"
  >
    <div class="min-w-0 flex-1">
      <p class="text-xs font-medium dark:text-gray-200 truncate" :title="title">{{ title }}</p>
      <p class="text-[10px] text-gray-400 truncate">
        <span>{{ formatDue(dueValue) }}</span>
        <span v-if="todo.display_summary"> · {{ todo.display_summary }}</span>
      </p>
    </div>
    <div class="flex gap-1 flex-shrink-0">
      <button
        type="button"
        class="w-5 h-5 rounded text-[11px] leading-none flex items-center justify-center bg-green-50 text-green-600 hover:bg-green-100 dark:bg-green-900/30 dark:text-green-300"
        :title="t('dashboard.calendarDone')"
        :aria-label="t('dashboard.calendarDone')"
        @click.stop="emit('done', todo)"
      >✓</button>
      <button
        type="button"
        class="w-5 h-5 rounded text-[11px] leading-none flex items-center justify-center bg-gray-100 text-gray-500 hover:bg-gray-200 dark:bg-gray-700 dark:text-gray-300"
        :title="t('dashboard.calendarSkip')"
        :aria-label="t('dashboard.calendarSkip')"
        @click.stop="emit('skip', todo)"
      >→</button>
    </div>
  </div>
</template>
