<script setup lang="ts">
import { computed } from 'vue'
import { useI18n, type I18nKey } from '@/i18n'
import {
  WEBHOOK_EVENTS,
  WEBHOOK_METHODS,
  parseWebhookHeaders,
  webhookValidationErrorKey,
  type WebhookForm,
} from '@/composables/useWebhookForm'

const props = withDefaults(defineProps<{
  form: WebhookForm
  tasks?: { id: string; name: string }[]
  showExcluded?: boolean
}>(), {
  tasks: () => [],
  showExcluded: false,
})

const emit = defineEmits<{ 'update:form': [value: WebhookForm] }>()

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

const headersError = computed(() => {
  const err = parseWebhookHeaders(props.form.headersText).error
  if (!err) return ''
  const key = webhookValidationErrorKey(err)
  return key ? t(key) : err
})

function update(patch: Partial<WebhookForm>) {
  emit('update:form', { ...props.form, ...patch })
}

function onNameInput(event: Event) {
  update({ name: (event.target as HTMLInputElement).value })
}

function onUrlInput(event: Event) {
  update({ url: (event.target as HTMLInputElement).value })
}

function onMethodChange(event: Event) {
  update({ method: (event.target as HTMLSelectElement).value })
}

function onTimeoutInput(event: Event) {
  update({ timeout_seconds: Number((event.target as HTMLInputElement).value) || 0 })
}

function onHeadersInput(event: Event) {
  update({ headersText: (event.target as HTMLTextAreaElement).value })
}

function onEnabledChange(event: Event) {
  update({ enabled: (event.target as HTMLInputElement).checked })
}

function toggleEvent(event: string) {
  const events = props.form.events.includes(event)
    ? props.form.events.filter((e) => e !== event)
    : [...props.form.events, event]
  update({ events })
}

function toggleExcluded(taskId: string) {
  const excluded = props.form.excluded_task_ids.includes(taskId)
    ? props.form.excluded_task_ids.filter((id) => id !== taskId)
    : [...props.form.excluded_task_ids, taskId]
  update({ excluded_task_ids: excluded })
}
</script>

<template>
  <div>
    <div class="flex items-center gap-2 mb-3">
      <input
        :value="form.name"
        class="input flex-1 min-w-0"
        data-testid="webhook-name"
        :placeholder="t('webhook.namePlaceholder')"
        @input="onNameInput"
      />
      <label class="flex items-center gap-1 text-xs text-gray-500 dark:text-gray-400 whitespace-nowrap">
        <input type="checkbox" :checked="form.enabled" data-testid="webhook-enabled" @change="onEnabledChange" />
        {{ t('webhook.enabled') }}
      </label>
    </div>

    <div class="grid grid-cols-2 sm:grid-cols-4 gap-2 mb-3">
      <input
        :value="form.url"
        data-testid="webhook-url"
        class="input col-span-2"
        placeholder="https://example.com/webhook"
        @input="onUrlInput"
      />
      <select :value="form.method" data-testid="webhook-method" class="input" @change="onMethodChange">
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
        @input="onTimeoutInput"
      />
    </div>

    <div class="mb-3">
      <label class="text-xs text-gray-400 block mb-1">{{ t('webhook.headers') }}</label>
      <textarea
        :value="form.headersText"
        data-testid="webhook-headers"
        rows="2"
        class="input font-mono text-xs"
        :placeholder="t('webhook.headersPlaceholder')"
        @input="onHeadersInput"
      />
      <p v-if="headersError" class="text-xs text-danger mt-1">{{ headersError }}</p>
    </div>

    <div class="mb-3">
      <label class="text-xs text-gray-400 block mb-1">
        {{ t('webhook.events') }}
        <span class="text-gray-400">· {{ t('webhook.eventsHint') }}</span>
      </label>
      <div class="flex flex-wrap gap-x-3 gap-y-1">
        <label v-for="event in WEBHOOK_EVENTS" :key="event" class="flex items-center gap-1 text-xs text-gray-600 dark:text-gray-300">
          <input type="checkbox" :data-testid="`webhook-event-${event}`" :checked="form.events.includes(event)" @change="toggleEvent(event)" />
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
            @change="toggleExcluded(task.id)"
          />
          <span class="truncate">{{ task.name }}</span>
        </label>
      </div>
      <p v-else class="text-xs text-gray-400">{{ t('webhook.noTasks') }}</p>
    </div>
  </div>
</template>
