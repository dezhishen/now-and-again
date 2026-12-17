<script setup lang="ts">
import { useI18n, type I18nKey } from '@/i18n'
import {
  WEBHOOK_EVENTS,
  WEBHOOK_METHODS,
  createWebhookForm,
  parseWebhookHeaders,
  type WebhookForm,
} from '@/composables/useWebhookForm'

const props = defineProps<{
  modelValue: WebhookForm[]
  showExcluded?: boolean
  tasks?: { id: string; name: string }[]
}>()

const emit = defineEmits<{ 'update:modelValue': [value: WebhookForm[]] }>()

const { t, td } = useI18n()

const EVENT_LABEL_KEYS: Record<string, I18nKey> = {
  'task.created': 'webhook.eventTaskCreated',
  'task.updated': 'webhook.eventTaskUpdated',
  'task.deleted': 'webhook.eventTaskDeleted',
  'todo.created': 'webhook.eventTodoCreated',
  'todo.completed': 'webhook.eventTodoCompleted',
  'todo.skipped': 'webhook.eventTodoSkipped',
  'todo.interrupted': 'webhook.eventTodoInterrupted',
}

function eventLabel(event: string): string {
  const key = EVENT_LABEL_KEYS[event]
  return key ? t(key) : td(event)
}

function add() {
  emit('update:modelValue', [...props.modelValue, createWebhookForm()])
}

function remove(index: number) {
  emit('update:modelValue', props.modelValue.filter((_, idx) => idx !== index))
}

function update(index: number, patch: Partial<WebhookForm>) {
  emit('update:modelValue', props.modelValue.map((item, idx) => idx === index ? { ...item, ...patch } : item))
}

function onTextInput(index: number, field: 'name' | 'url' | 'headersText', event: Event) {
  update(index, { [field]: (event.target as HTMLInputElement | HTMLTextAreaElement).value })
}

function onMethodChange(index: number, event: Event) {
  update(index, { method: (event.target as HTMLSelectElement).value })
}

function onTimeoutInput(index: number, event: Event) {
  update(index, { timeout_seconds: Number((event.target as HTMLInputElement).value) || 0 })
}

function onEnabledChange(index: number, event: Event) {
  update(index, { enabled: (event.target as HTMLInputElement).checked })
}

function toggleEvent(index: number, event: string) {
  const form = props.modelValue[index]
  const events = form.events.includes(event)
    ? form.events.filter(e => e !== event)
    : [...form.events, event]
  update(index, { events })
}

function toggleExcluded(index: number, taskId: string) {
  const form = props.modelValue[index]
  const excluded = form.excluded_task_ids.includes(taskId)
    ? form.excluded_task_ids.filter(id => id !== taskId)
    : [...form.excluded_task_ids, taskId]
  update(index, { excluded_task_ids: excluded })
}

function headerError(form: WebhookForm): string | null {
  return parseWebhookHeaders(form.headersText).error
}
</script>

<template>
  <div class="space-y-2">
    <p v-if="modelValue.length === 0" class="text-xs text-gray-400">{{ t('webhook.empty') }}</p>
    <div
      v-for="(form, i) in modelValue"
      :key="i"
      :data-testid="`webhook-item-${i}`"
      class="border border-gray-200 dark:border-gray-700 rounded-lg p-3 space-y-2"
    >
      <div class="flex items-center gap-2">
        <input
          :value="form.name"
          data-testid="webhook-name"
          class="input flex-1"
          :placeholder="t('webhook.namePlaceholder')"
          @input="onTextInput(i, 'name', $event)"
        />
        <label class="flex items-center gap-1 text-xs text-gray-500 dark:text-gray-400 whitespace-nowrap">
          <input type="checkbox" :checked="form.enabled" @change="onEnabledChange(i, $event)" />
          {{ t('webhook.enabled') }}
        </label>
        <button type="button" class="text-gray-400 hover:text-danger text-sm" data-testid="webhook-remove" @click="remove(i)">✕</button>
      </div>
      <div class="grid grid-cols-2 sm:grid-cols-4 gap-2">
        <input
          :value="form.url"
          data-testid="webhook-url"
          class="input col-span-2"
          placeholder="https://example.com/webhook"
          @input="onTextInput(i, 'url', $event)"
        />
        <select :value="form.method" data-testid="webhook-method" class="input" @change="onMethodChange(i, $event)">
          <option v-for="m in WEBHOOK_METHODS" :key="m" :value="m">{{ m }}</option>
        </select>
        <input
          type="number"
          min="1"
          max="300"
          :value="form.timeout_seconds"
          data-testid="webhook-timeout"
          class="input"
          :title="t('webhook.timeoutHint')"
          @input="onTimeoutInput(i, $event)"
        />
      </div>
      <div>
        <label class="text-xs text-gray-400 block mb-1">{{ t('webhook.headers') }}</label>
        <textarea
          :value="form.headersText"
          data-testid="webhook-headers"
          rows="2"
          class="input font-mono text-xs"
          :placeholder="t('webhook.headersPlaceholder')"
          @input="onTextInput(i, 'headersText', $event)"
        />
        <p v-if="headerError(form)" class="text-xs text-danger mt-1">{{ headerError(form) }}</p>
      </div>
      <div>
        <label class="text-xs text-gray-400 block mb-1">
          {{ t('webhook.events') }}
          <span class="text-gray-400">· {{ t('webhook.eventsHint') }}</span>
        </label>
        <div class="flex flex-wrap gap-x-3 gap-y-1">
          <label v-for="event in WEBHOOK_EVENTS" :key="event" class="flex items-center gap-1 text-xs text-gray-600 dark:text-gray-300">
            <input type="checkbox" :data-testid="`webhook-event-${event}`" :checked="form.events.includes(event)" @change="toggleEvent(i, event)" />
            <span>{{ eventLabel(event) }}</span>
          </label>
        </div>
      </div>
      <div v-if="showExcluded">
        <label class="text-xs text-gray-400 block mb-1">{{ t('webhook.excludedTasks') }}</label>
        <p class="text-xs text-gray-400 mb-1">{{ t('webhook.excludedTasksHint') }}</p>
        <div v-if="tasks && tasks.length > 0" class="max-h-32 overflow-auto border border-gray-200 dark:border-gray-700 rounded p-2 space-y-1">
          <label v-for="task in tasks" :key="task.id" class="flex items-center gap-1.5 text-xs text-gray-600 dark:text-gray-300">
            <input
              type="checkbox"
              :data-testid="`webhook-excluded-${task.id}`"
              :checked="form.excluded_task_ids.includes(task.id)"
              @change="toggleExcluded(i, task.id)"
            />
            <span class="truncate">{{ task.name }}</span>
          </label>
        </div>
        <p v-else class="text-xs text-gray-400">{{ t('webhook.noTasks') }}</p>
      </div>
    </div>
    <button type="button" class="btn-secondary text-xs" data-testid="webhook-add" @click="add">+ {{ t('webhook.add') }}</button>
  </div>
</template>
