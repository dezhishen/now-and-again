<script setup lang="ts">
import { inject, onMounted, ref, watch, type Ref } from 'vue'
import { useI18n, type I18nKey } from '@/i18n'
import { api } from '@/api/client'
import { useToast } from '@/composables/useToast'
import { useConfirm } from '@/composables/useConfirm'
import { useErrorHandler, formatApiError } from '@/composables/useErrorHandler'
import ErrorDisplay from '@/components/ErrorDisplay.vue'
import WebhookFormModal from '@/components/WebhookFormModal.vue'
import {
  createWebhookForm,
  formToWebhookInput,
  webhooksToForms,
  type WebhookForm,
} from '@/composables/useWebhookForm'
import { ApiRequestError } from '@/types'
import type { Task, Webhook, WebhookInput } from '@/types'

const { t, td } = useI18n()
const toast = useToast()
const { error, setError, clearError } = useErrorHandler()

const webhooks = ref<Webhook[]>([])
const tasks = ref<{ id: string; name: string }[]>([])
const loading = ref(false)
const form = ref<WebhookForm | null>(null)
const editingId = ref<string | null>(null)
const saving = ref(false)
const modalError = ref<string | null>(null)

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

const refreshKey = inject<Ref<string>>('refreshKey', ref(''))
watch(refreshKey, (newVal) => {
  if (newVal === 'settings') void loadAll()
})

onMounted(() => { void loadAll() })

async function loadAll() {
  loading.value = true
  clearError()
  try {
    const [hooksResult, tasksResult] = await Promise.allSettled([
      api.get<Webhook[]>('/family-webhooks'),
      api.get<Task[]>('/tasks'),
    ])
    if (hooksResult.status === 'fulfilled') {
      webhooks.value = Array.isArray(hooksResult.value) ? hooksResult.value : []
    } else {
      setError(hooksResult.reason)
    }
    if (tasksResult.status === 'fulfilled') {
      const list = Array.isArray(tasksResult.value) ? tasksResult.value : []
      tasks.value = list.map((task) => ({ id: task.id, name: task.name }))
    } else {
      tasks.value = []
    }
  } finally {
    loading.value = false
  }
}

function webhookToInput(webhook: Webhook): WebhookInput {
  return {
    name: webhook.name,
    enabled: webhook.enabled,
    url: webhook.url,
    method: webhook.method,
    headers: webhook.headers || {},
    timeout_seconds: webhook.timeout_seconds,
    events: [...(webhook.events || [])],
    excluded_task_ids: [...(webhook.excluded_task_ids || [])],
  }
}

function apiErrorMessage(e: unknown): string {
  if (e instanceof ApiRequestError) return formatApiError(e, t)
  if (e instanceof Error) return e.message
  return String(e)
}

function openCreate() {
  modalError.value = null
  editingId.value = null
  form.value = createWebhookForm()
}

function openEdit(webhook: Webhook) {
  modalError.value = null
  editingId.value = webhook.id
  form.value = webhooksToForms([webhook])[0] || createWebhookForm()
}

function closeModal() {
  if (saving.value) return
  form.value = null
  editingId.value = null
  modalError.value = null
}

async function saveWebhook(value: WebhookForm) {
  saving.value = true
  modalError.value = null
  let succeeded = false
  const wasEditing = !!editingId.value
  try {
    const input = formToWebhookInput(value)
    const next = wasEditing
      ? webhooks.value.map((webhook) => webhook.id === editingId.value ? input : webhookToInput(webhook))
      : [...webhooks.value.map(webhookToInput), input]
    const saved = await api.put<Webhook[]>('/family-webhooks', { webhooks: next })
    webhooks.value = Array.isArray(saved) ? saved : []
    toast.success(wasEditing ? t('webhook.updated') : t('webhook.created'))
    succeeded = true
  } catch (e) {
    modalError.value = apiErrorMessage(e)
  } finally {
    saving.value = false
  }
  if (succeeded) closeModal()
}

async function deleteWebhook(webhook: Webhook) {
  if (!await useConfirm(t('webhook.deleteConfirm', { name: webhook.name || 'Webhook' }))) return
  try {
    const next = webhooks.value.filter((item) => item.id !== webhook.id).map(webhookToInput)
    const saved = await api.put<Webhook[]>('/family-webhooks', { webhooks: next })
    webhooks.value = Array.isArray(saved) ? saved : []
    toast.success(t('webhook.deleted'))
  } catch (e) {
    setError(e)
  }
}
</script>

<template>
  <div data-testid="family-webhook-manager">
    <ErrorDisplay :error="error" @close="clearError" />

    <div class="flex items-start justify-between gap-3 mb-3">
      <p class="text-xs text-gray-400">{{ t('settingsPage.familyWebhooksHint') }}</p>
      <button
        type="button"
        class="btn-primary text-xs whitespace-nowrap"
        data-testid="webhook-add"
        :disabled="loading"
        @click="openCreate"
      >
        + {{ t('webhook.add') }}
      </button>
    </div>

    <p v-if="loading && webhooks.length === 0" class="text-xs text-gray-400 py-2">
      {{ t('app.loading') }}
    </p>
    <p v-else-if="webhooks.length === 0" class="text-xs text-gray-400 py-2">
      {{ t('webhook.empty') }}
    </p>
    <div v-else class="space-y-2">
      <div
        v-for="webhook in webhooks"
        :key="webhook.id"
        class="border border-gray-200 dark:border-gray-700 rounded-lg p-3"
        data-testid="webhook-item"
      >
        <div class="flex items-start justify-between gap-2">
          <div class="min-w-0">
            <div class="flex items-center gap-2 flex-wrap">
              <span class="font-medium text-sm dark:text-gray-200 truncate">{{ webhook.name || 'Webhook' }}</span>
              <span class="text-[11px] px-1.5 py-0.5 rounded bg-gray-100 dark:bg-gray-700 text-gray-500 dark:text-gray-300">
                {{ webhook.method }}
              </span>
              <span
                class="text-[11px]"
                :class="webhook.enabled ? 'text-green-600 dark:text-green-400' : 'text-gray-400'"
              >
                {{ webhook.enabled ? t('webhook.enabled') : t('webhook.disabled') }}
              </span>
            </div>
            <p class="text-xs text-gray-400 truncate mt-1" :title="webhook.url">{{ webhook.url }}</p>
            <div class="flex flex-wrap items-center gap-1 mt-1.5">
              <span v-if="!(webhook.events && webhook.events.length)" class="text-[11px] text-gray-400">
                {{ t('webhook.allEvents') }}
              </span>
              <span
                v-for="event in webhook.events || []"
                :key="event"
                class="text-[11px] px-1.5 py-0.5 rounded bg-primary/10 text-primary"
              >
                {{ eventLabel(event) }}
              </span>
              <span v-if="webhook.excluded_task_ids?.length" class="text-[11px] text-gray-400">
                {{ t('webhook.excludedCount', { count: webhook.excluded_task_ids.length }) }}
              </span>
            </div>
          </div>
          <div class="flex items-center gap-1 flex-shrink-0 flex-wrap justify-end">
            <button
              type="button"
              class="btn-secondary text-xs whitespace-nowrap"
              data-testid="webhook-edit"
              @click="openEdit(webhook)"
            >
              {{ t('webhook.edit') }}
            </button>
            <button
              type="button"
              class="btn-danger text-xs whitespace-nowrap"
              data-testid="webhook-delete"
              @click="deleteWebhook(webhook)"
            >
              {{ t('webhook.delete') }}
            </button>
          </div>
        </div>
      </div>
    </div>

    <WebhookFormModal
      v-model:form="form"
      :tasks="tasks"
      :show-excluded="true"
      :editing="!!editingId"
      :saving="saving"
      :error="modalError"
      @close="closeModal"
      @save="saveWebhook"
    />
  </div>
</template>
