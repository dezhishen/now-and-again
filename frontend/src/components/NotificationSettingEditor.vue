<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { useI18n } from '@/i18n'
import { api } from '@/api/client'
import { useErrorHandler } from '@/composables/useErrorHandler'
import ErrorDisplay from '@/components/ErrorDisplay.vue'
import { useToast } from '@/composables/useToast'
import type { NotificationChannel, NotificationSetting, NotificationSettingInput } from '@/types'

const props = withDefaults(defineProps<{
  scope: 'family' | 'task'
  taskId?: string
  showTitle?: boolean
}>(), {
  showTitle: true,
})

const { t } = useI18n()
const toast = useToast()
const { error, setError, clearError } = useErrorHandler()

const channels = ref<NotificationChannel[]>([])
const loading = ref(false)
const saving = ref(false)
const hasOverride = ref(false)
const mode = ref<'inherit' | 'override'>('inherit')
const enabled = ref(false)
const channelIds = ref<string[]>([])

function settingPath(): string {
  return props.scope === 'task'
    ? `/tasks/${props.taskId}/notification-settings`
    : '/notification-settings'
}

async function load() {
  if (props.scope === 'task' && !props.taskId) return
  loading.value = true
  clearError()
  try {
    const [channelList, setting] = await Promise.all([
      api.get<NotificationChannel[]>('/notification-channels'),
      api.get<NotificationSetting | null>(settingPath()),
    ])
    channels.value = (Array.isArray(channelList) ? channelList : []).filter(c => c.enabled)
    if (setting && setting.id) {
      hasOverride.value = true
      mode.value = 'override'
      enabled.value = !!setting.enabled
      channelIds.value = Array.isArray(setting.channel_ids) ? [...setting.channel_ids] : []
    } else {
      hasOverride.value = false
      mode.value = 'inherit'
      enabled.value = false
      channelIds.value = []
    }
  } catch (e) {
    setError(e)
  } finally {
    loading.value = false
  }
}

onMounted(() => { void load() })
watch(() => props.taskId, () => { void load() })

function toggleChannel(id: string) {
  channelIds.value = channelIds.value.includes(id)
    ? channelIds.value.filter(x => x !== id)
    : [...channelIds.value, id]
}

async function save() {
  if (props.scope === 'task' && !props.taskId) return
  saving.value = true
  clearError()
  try {
    if (props.scope === 'task' && mode.value === 'inherit') {
      await api.delete(settingPath())
      hasOverride.value = false
      enabled.value = false
      channelIds.value = []
      toast.success(t('settingsPage.notificationSettingSaved'))
      return
    }
    const input: NotificationSettingInput = { enabled: enabled.value, channel_ids: channelIds.value }
    const saved = await api.put<NotificationSetting>(settingPath(), input)
    hasOverride.value = true
    mode.value = 'override'
    enabled.value = !!saved.enabled
    channelIds.value = Array.isArray(saved.channel_ids) ? [...saved.channel_ids] : []
    toast.success(t('settingsPage.notificationSettingSaved'))
  } catch (e) {
    setError(e)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div data-testid="notification-setting-editor">
    <ErrorDisplay :error="error" @close="clearError" />
    <div v-if="showTitle" class="mb-3">
      <h3 class="text-sm font-semibold text-gray-700 dark:text-gray-200">{{ t('settingsPage.notificationSetting') }}</h3>
      <p class="text-xs text-gray-400 mt-1">
        {{ scope === 'task' ? t('settingsPage.notificationOverrideHint') : t('settingsPage.notificationSettingHint') }}
      </p>
    </div>

    <p v-if="loading" class="text-xs text-gray-400">{{ t('app.loading') }}</p>
    <template v-else>
      <div v-if="scope === 'task'" class="mb-3">
        <label class="form-label">{{ t('settingsPage.notificationTaskMode') }}</label>
        <div class="flex gap-3 text-sm">
          <label class="flex items-center gap-1.5 dark:text-gray-200">
            <input type="radio" name="notification-mode" value="inherit" v-model="mode" data-testid="notification-mode-inherit" />
            {{ t('settingsPage.notificationUseFamilyDefault') }}
          </label>
          <label class="flex items-center gap-1.5 dark:text-gray-200">
            <input type="radio" name="notification-mode" value="override" v-model="mode" data-testid="notification-mode-override" />
            {{ t('settingsPage.notificationOverride') }}
          </label>
        </div>
        <p v-if="mode === 'inherit'" class="text-xs text-gray-400 mt-2">{{ t('settingsPage.notificationTaskDisabledHint') }}</p>
      </div>

      <div v-if="scope !== 'task' || mode === 'override'" class="space-y-3">
        <label class="flex items-center gap-2 text-sm dark:text-gray-200">
          <input type="checkbox" v-model="enabled" data-testid="notification-setting-enabled" />
          {{ t('settingsPage.notificationEnabled') }}
        </label>

        <div>
          <p class="text-xs text-gray-400 mb-2">{{ t('settingsPage.notificationChannelsSelect') }}</p>
          <p v-if="channels.length === 0" class="text-xs text-gray-400">{{ t('settingsPage.notificationNoChannels') }}</p>
          <div v-else class="space-y-1.5">
            <label
              v-for="channel in channels"
              :key="channel.id"
              class="flex items-center gap-2 text-sm dark:text-gray-200"
              :data-testid="`notification-setting-channel-${channel.id}`"
            >
              <input
                type="checkbox"
                :checked="channelIds.includes(channel.id)"
                @change="toggleChannel(channel.id)"
              />
              <span class="truncate">{{ channel.name }}</span>
              <span class="text-[11px] text-gray-400">({{ channel.channel }})</span>
            </label>
          </div>
        </div>
      </div>

      <div class="mt-4">
        <button
          type="button"
          class="btn-primary text-sm"
          data-testid="notification-setting-save"
          :disabled="saving"
          @click="save"
        >
          {{ saving ? t('app.saving') : t('settingsPage.saveNotificationSetting') }}
        </button>
      </div>
    </template>
  </div>
</template>
