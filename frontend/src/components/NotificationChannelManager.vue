<script setup lang="ts">
import { computed, inject, onMounted, ref, watch, type Ref } from 'vue'
import { useI18n } from '@/i18n'
import { api } from '@/api/client'
import { useToast } from '@/composables/useToast'
import { useConfirm } from '@/composables/useConfirm'
import { useErrorHandler, formatApiError } from '@/composables/useErrorHandler'
import ErrorDisplay from '@/components/ErrorDisplay.vue'
import NotificationChannelFormModal from '@/components/NotificationChannelFormModal.vue'
import {
  channelToNotificationChannelForm,
  createNotificationChannelForm,
  findNotificationPlugin,
  formToNotificationChannelInput,
  notificationChannelConfigSummary,
  type NotificationChannelForm,
} from '@/composables/useNotificationChannelForm'
import { ApiRequestError } from '@/types'
import type {
  NotificationChannel,
  NotificationChannelPlugin,
  NotificationSendResult,
} from '@/types'

const { t } = useI18n()
const toast = useToast()
const { error, setError, clearError } = useErrorHandler()

const plugins = ref<NotificationChannelPlugin[]>([])
const channels = ref<NotificationChannel[]>([])
const loading = ref(false)
const editingId = ref<string | null>(null)
const channelForm = ref<NotificationChannelForm | null>(null)
const saving = ref(false)
const modalError = ref<string | null>(null)
const testingId = ref<string | null>(null)

const refreshKey = inject<Ref<string>>('refreshKey', ref(''))
watch(refreshKey, (newVal) => {
  if (newVal === 'settings') void loadAll()
})

onMounted(() => { void loadAll() })

async function loadAll() {
  loading.value = true
  clearError()
  try {
    const [pluginList, channelList] = await Promise.all([
      api.get<NotificationChannelPlugin[]>('/notification-channel-plugins'),
      api.get<NotificationChannel[]>('/notification-channels'),
    ])
    plugins.value = Array.isArray(pluginList) ? pluginList : []
    channels.value = Array.isArray(channelList) ? channelList : []
  } catch (e) {
    setError(e)
  } finally {
    loading.value = false
  }
}

async function loadChannels() {
  try {
    const list = await api.get<NotificationChannel[]>('/notification-channels')
    channels.value = Array.isArray(list) ? list : []
  } catch (e) {
    setError(e)
  }
}

function pluginFor(channel: NotificationChannel) {
  return findNotificationPlugin(channel.channel, plugins.value)
}

function pluginDisplayName(name: string): string {
  const plugin = findNotificationPlugin(name, plugins.value)
  return plugin?.display_name || name
}

function channelSummary(channel: NotificationChannel): string {
  return notificationChannelConfigSummary(channel, pluginFor(channel))
}

function apiErrorMessage(e: unknown): string {
  if (e instanceof ApiRequestError) return formatApiError(e, t)
  if (e instanceof Error) return e.message
  return String(e)
}

function openCreate() {
  modalError.value = null
  editingId.value = null
  channelForm.value = createNotificationChannelForm('', plugins.value)
}

function openEdit(channel: NotificationChannel) {
  modalError.value = null
  editingId.value = channel.id
  channelForm.value = channelToNotificationChannelForm(channel, plugins.value)
}

function closeModal() {
  if (saving.value) return
  channelForm.value = null
  editingId.value = null
  modalError.value = null
}

async function saveChannel(value: NotificationChannelForm) {
  saving.value = true
  modalError.value = null
  let succeeded = false
  try {
    const input = formToNotificationChannelInput(value, plugins.value)
    if (editingId.value) {
      await api.put<NotificationChannel>('/notification-channels/' + editingId.value, input)
      toast.success(t('notificationChannel.updated'))
    } else {
      await api.post<NotificationChannel>('/notification-channels', input)
      toast.success(t('notificationChannel.created'))
    }
    await loadChannels()
    succeeded = true
  } catch (e) {
    modalError.value = apiErrorMessage(e)
  } finally {
    saving.value = false
  }
  if (succeeded) closeModal()
}

async function testChannel(channel: NotificationChannel) {
  if (testingId.value) return
  testingId.value = channel.id
  try {
    const result = await api.post<NotificationSendResult>(`/notification-channels/${channel.id}/test`, {})
    if (result?.success) {
      toast.success(t('notificationChannel.testSuccess', { name: channel.name }))
    } else {
      toast.error(t('notificationChannel.testFailed', { name: channel.name, error: result?.error || '' }))
    }
  } catch (e) {
    setError(e)
  } finally {
    testingId.value = null
  }
}

async function deleteChannel(channel: NotificationChannel) {
  if (!await useConfirm(t('notificationChannel.deleteConfirm', { name: channel.name }))) return
  try {
    await api.delete('/notification-channels/' + channel.id)
    await loadChannels()
    toast.success(t('notificationChannel.deleted'))
  } catch (e) {
    setError(e)
  }
}

const visibleChannels = computed(() => channels.value)
</script>

<template>
  <div data-testid="notification-channel-manager">
    <ErrorDisplay :error="error" @close="clearError" />

    <div class="flex items-start justify-between gap-3 mb-3">
      <p class="text-xs text-gray-400">{{ t('settingsPage.notificationChannelsHint') }}</p>
      <button
        type="button"
        class="btn-primary text-xs whitespace-nowrap"
        data-testid="notification-channel-add"
        :disabled="loading || plugins.length === 0"
        @click="openCreate"
      >
        + {{ t('notificationChannel.add') }}
      </button>
    </div>

    <p v-if="loading && visibleChannels.length === 0" class="text-xs text-gray-400 py-2">
      {{ t('app.loading') }}
    </p>
    <p v-else-if="visibleChannels.length === 0" class="text-xs text-gray-400 py-2">
      {{ t('notificationChannel.empty') }}
    </p>
    <div v-else class="space-y-2">
      <div
        v-for="channel in visibleChannels"
        :key="channel.id"
        class="border border-gray-200 dark:border-gray-700 rounded-lg p-3"
        data-testid="notification-channel-item"
      >
        <div class="flex items-start justify-between gap-2">
          <div class="min-w-0">
            <div class="flex items-center gap-2 flex-wrap">
              <span class="font-medium text-sm dark:text-gray-200 truncate">{{ channel.name }}</span>
              <span class="text-[11px] px-1.5 py-0.5 rounded bg-gray-100 dark:bg-gray-700 text-gray-500 dark:text-gray-300">
                {{ pluginDisplayName(channel.channel) }}
              </span>
              <span
                class="text-[11px]"
                :class="channel.enabled ? 'text-green-600 dark:text-green-400' : 'text-gray-400'"
              >
                {{ channel.enabled ? t('notificationChannel.enabled') : t('notificationChannel.disabled') }}
              </span>
            </div>
            <p v-if="channelSummary(channel)" class="text-xs text-gray-400 truncate mt-1" :title="channelSummary(channel)">
              {{ channelSummary(channel) }}
            </p>
          </div>
          <div class="flex items-center gap-1 flex-shrink-0 flex-wrap justify-end">
            <button
              type="button"
              class="btn-secondary text-xs whitespace-nowrap"
              data-testid="notification-channel-edit"
              @click="openEdit(channel)"
            >
              {{ t('notificationChannel.edit') }}
            </button>
            <button
              type="button"
              class="btn-secondary text-xs whitespace-nowrap"
              data-testid="notification-channel-test"
              :disabled="testingId === channel.id"
              @click="testChannel(channel)"
            >
              {{ testingId === channel.id ? t('notificationChannel.testing') : t('notificationChannel.test') }}
            </button>
            <button
              type="button"
              class="btn-danger text-xs whitespace-nowrap"
              data-testid="notification-channel-delete"
              @click="deleteChannel(channel)"
            >
              {{ t('notificationChannel.delete') }}
            </button>
          </div>
        </div>
      </div>
    </div>

    <NotificationChannelFormModal
      v-model:form="channelForm"
      :plugins="plugins"
      :editing="!!editingId"
      :saving="saving"
      :error="modalError"
      @close="closeModal"
      @save="saveChannel"
    />
  </div>
</template>
