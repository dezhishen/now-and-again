<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n, type I18nKey } from '@/i18n'
import WebhookFormFields from '@/components/WebhookFormFields.vue'
import {
  createWebhookForm,
  validateWebhookForm,
  webhookValidationErrorKey,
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

const detailIndex = ref<number | null>(null)
const detailIsNew = ref(false)
const detailSnapshot = ref<WebhookForm | null>(null)
const detailError = ref('')

const currentForm = computed(() => {
  if (detailIndex.value === null) return null
  return props.modelValue[detailIndex.value] || null
})

function eventLabel(event: string): string {
  const key = EVENT_LABEL_KEYS[event]
  return key ? t(key) : td(event)
}

function cloneForm(form: WebhookForm): WebhookForm {
  return {
    ...form,
    events: [...form.events],
    excluded_task_ids: [...form.excluded_task_ids],
  }
}

function add() {
  const index = props.modelValue.length
  emit('update:modelValue', [...props.modelValue, createWebhookForm()])
  detailIndex.value = index
  detailIsNew.value = true
  detailSnapshot.value = null
  detailError.value = ''
}

function edit(index: number) {
  const form = props.modelValue[index]
  if (!form) return
  detailIndex.value = index
  detailIsNew.value = false
  detailSnapshot.value = cloneForm(form)
  detailError.value = ''
}

function remove(index: number) {
  emit('update:modelValue', props.modelValue.filter((_, idx) => idx !== index))
}

function updateDetail(updated: WebhookForm) {
  if (detailIndex.value === null) return
  emit('update:modelValue', props.modelValue.map((item, idx) => idx === detailIndex.value ? updated : item))
  detailError.value = ''
}

function closeDetail() {
  detailIndex.value = null
  detailIsNew.value = false
  detailSnapshot.value = null
  detailError.value = ''
}

function cancelDetail() {
  if (detailIndex.value === null) return
  if (detailIsNew.value) {
    emit('update:modelValue', props.modelValue.filter((_, idx) => idx !== detailIndex.value))
  } else if (detailSnapshot.value) {
    const restored = detailSnapshot.value
    emit('update:modelValue', props.modelValue.map((item, idx) => idx === detailIndex.value ? restored : item))
  }
  closeDetail()
}

function finishDetail() {
  const form = currentForm.value
  if (!form) {
    closeDetail()
    return
  }
  const err = validateWebhookForm(form)
  if (err) {
    const key = webhookValidationErrorKey(err)
    detailError.value = key ? t(key) : err
    return
  }
  closeDetail()
}
</script>

<template>
  <div>
    <!-- Detail view: inline drill-down, no nested modal -->
    <div v-if="currentForm" data-testid="webhook-detail">
      <div class="flex items-center gap-2 mb-3">
        <button
          type="button"
          class="text-xs text-gray-500 hover:text-primary transition-colors"
          data-testid="webhook-back"
          @click="finishDetail"
        >
          ← {{ t('webhook.backToList') }}
        </button>
        <span class="text-gray-300 dark:text-gray-600">·</span>
        <span class="text-sm font-medium dark:text-gray-200">
          {{ detailIsNew ? t('webhook.addTitle') : t('webhook.editTitle') }}
        </span>
      </div>

      <p v-if="detailError" class="mb-3 text-xs text-danger rounded-lg border border-red-200 dark:border-red-900 bg-red-50 dark:bg-red-900/20 px-3 py-2" data-testid="webhook-detail-error">
        {{ detailError }}
      </p>

      <WebhookFormFields
        :form="currentForm"
        :tasks="tasks"
        :show-excluded="showExcluded"
        @update:form="updateDetail"
      />

      <div class="flex justify-end gap-2 mt-3">
        <button type="button" class="btn-secondary text-xs" data-testid="webhook-detail-cancel" @click="cancelDetail">
          {{ t('webhook.cancel') }}
        </button>
        <button type="button" class="btn-primary text-xs" data-testid="webhook-detail-done" @click="finishDetail">
          {{ t('webhook.done') }}
        </button>
      </div>
    </div>

    <!-- List view -->
    <div v-else class="space-y-2">
      <p v-if="modelValue.length === 0" class="text-xs text-gray-400">{{ t('webhook.empty') }}</p>
      <div
        v-for="(form, i) in modelValue"
        :key="i"
        :data-testid="`webhook-item-${i}`"
        class="border border-gray-200 dark:border-gray-700 rounded-lg p-2.5"
      >
        <div class="flex items-start justify-between gap-2">
          <div class="min-w-0">
            <div class="flex items-center gap-2 flex-wrap">
              <span class="font-medium text-sm dark:text-gray-200 truncate">{{ form.name || 'Webhook' }}</span>
              <span class="text-[11px] px-1.5 py-0.5 rounded bg-gray-100 dark:bg-gray-700 text-gray-500 dark:text-gray-300">
                {{ form.method }}
              </span>
              <span class="text-[11px]" :class="form.enabled ? 'text-green-600 dark:text-green-400' : 'text-gray-400'">
                {{ form.enabled ? t('webhook.enabled') : t('webhook.disabled') }}
              </span>
            </div>
            <p class="text-xs text-gray-400 truncate mt-1" :title="form.url">{{ form.url }}</p>
            <div class="flex flex-wrap items-center gap-1 mt-1.5">
              <span v-if="!form.events.length" class="text-[11px] text-gray-400">{{ t('webhook.allEvents') }}</span>
              <span
                v-for="event in form.events"
                :key="event"
                class="text-[11px] px-1.5 py-0.5 rounded bg-primary/10 text-primary"
              >
                {{ eventLabel(event) }}
              </span>
              <span v-if="form.excluded_task_ids.length" class="text-[11px] text-gray-400">
                {{ t('webhook.excludedCount', { count: form.excluded_task_ids.length }) }}
              </span>
            </div>
          </div>
          <div class="flex items-center gap-1 flex-shrink-0">
            <button type="button" class="btn-secondary text-xs whitespace-nowrap" data-testid="webhook-edit" @click="edit(i)">
              {{ t('webhook.edit') }}
            </button>
            <button type="button" class="btn-danger text-xs whitespace-nowrap" data-testid="webhook-remove" @click="remove(i)">
              {{ t('webhook.delete') }}
            </button>
          </div>
        </div>
      </div>
      <button type="button" class="btn-primary text-xs" data-testid="webhook-add" @click="add">+ {{ t('webhook.add') }}</button>
    </div>
  </div>
</template>
