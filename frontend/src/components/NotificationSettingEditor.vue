<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from '@/i18n'
import { api } from '@/api/client'
import { useErrorHandler } from '@/composables/useErrorHandler'
import { useToast } from '@/composables/useToast'
import { COMMON_TIMEZONES, getDeviceTimezone } from '@/composables/timezone'
import ErrorDisplay from '@/components/ErrorDisplay.vue'
import type { NotificationChannel, NotificationSetting, NotificationSettingInput } from '@/types'

const DEFAULT_QUIET_START = '22:00'
const DEFAULT_QUIET_END = '08:00'

const { t } = useI18n()
const toast = useToast()
const { error, setError, clearError } = useErrorHandler()

const channels = ref<NotificationChannel[]>([])
const loading = ref(false)
const saving = ref(false)
const enabled = ref(false)
const channelIds = ref<string[]>([])
const quietEnabled = ref(false)
const quietStart = ref(DEFAULT_QUIET_START)
const quietEnd = ref(DEFAULT_QUIET_END)
const quietTimezone = ref(getDeviceTimezone() || 'UTC')

const timezoneOptions = computed(() => Array.from(new Set([getDeviceTimezone(), ...COMMON_TIMEZONES])))

function visibleChannelIds(): Set<string> {
  return new Set(channels.value.map(channel => channel.id))
}

function applySetting(setting: NotificationSetting | null) {
  if (setting && setting.id) {
    enabled.value = !!setting.enabled
    const allowed = visibleChannelIds()
    channelIds.value = Array.isArray(setting.channel_ids)
      ? setting.channel_ids.filter(id => allowed.has(id))
      : []
    const quiet = setting.quiet_hours
    quietEnabled.value = !!quiet?.enabled
    quietStart.value = quiet?.start || DEFAULT_QUIET_START
    quietEnd.value = quiet?.end || DEFAULT_QUIET_END
    quietTimezone.value = quiet?.timezone || getDeviceTimezone() || 'UTC'
    return
  }
  enabled.value = false
  channelIds.value = []
  quietEnabled.value = false
  quietStart.value = DEFAULT_QUIET_START
  quietEnd.value = DEFAULT_QUIET_END
  quietTimezone.value = getDeviceTimezone() || 'UTC'
}

async function load() {
  loading.value = true
  clearError()
  try {
    const [channelList, setting] = await Promise.all([
      api.get<NotificationChannel[]>('/users/me/notification-channels'),
      api.get<NotificationSetting | null>('/users/me/notification-settings'),
    ])
    channels.value = (Array.isArray(channelList) ? channelList : []).filter(c => c.enabled)
    applySetting(setting)
  } catch (e) {
    setError(e)
  } finally {
    loading.value = false
  }
}

onMounted(() => { void load() })

function toggleChannel(id: string) {
  channelIds.value = channelIds.value.includes(id)
    ? channelIds.value.filter(x => x !== id)
    : [...channelIds.value, id]
}

async function save() {
  saving.value = true
  clearError()
  try {
    const input: NotificationSettingInput = {
      enabled: enabled.value,
      channel_ids: [...channelIds.value],
      quiet_hours: {
        enabled: quietEnabled.value,
        start: quietStart.value,
        end: quietEnd.value,
        timezone: quietTimezone.value.trim(),
      },
    }
    const saved = await api.put<NotificationSetting>('/users/me/notification-settings', input)
    applySetting(saved)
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
    <div class="mb-3">
      <h3 class="text-sm font-semibold text-gray-700 dark:text-gray-200">{{ t('settingsPage.notificationDefaultSetting') }}</h3>
      <p class="text-xs text-gray-400 mt-1">{{ t('settingsPage.notificationDefaultSettingHint') }}</p>
    </div>

    <p v-if="loading" class="text-xs text-gray-400">{{ t('app.loading') }}</p>
    <template v-else>
      <div class="space-y-3">
        <label class="flex items-center gap-2 text-sm dark:text-gray-200">
          <input type="checkbox" v-model="enabled" data-testid="notification-setting-enabled" />
          {{ t('settingsPage.notificationEnabled') }}
        </label>

        <div>
          <p class="text-xs text-gray-500 dark:text-gray-400 mb-2">{{ t('settingsPage.notificationDefaultChannels') }}</p>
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
          <p class="text-xs text-gray-400 mt-1">{{ t('settingsPage.notificationDefaultChannelsHint') }}</p>
        </div>

        <div class="border-t border-gray-100 dark:border-gray-700 pt-3">
          <label class="flex items-center gap-2 text-sm dark:text-gray-200">
            <input type="checkbox" v-model="quietEnabled" data-testid="notification-setting-quiet-enabled" />
            {{ t('settingsPage.quietHoursEnabled') }}
          </label>
          <p class="text-xs text-gray-400 mt-1">{{ t('settingsPage.quietHoursHint') }}</p>
          <div v-if="quietEnabled" class="grid grid-cols-1 sm:grid-cols-3 gap-3 mt-3">
            <div>
              <label class="form-label">{{ t('settingsPage.quietHoursStart') }}</label>
              <input
                v-model="quietStart"
                type="time"
                class="input"
                data-testid="notification-setting-quiet-start"
              />
            </div>
            <div>
              <label class="form-label">{{ t('settingsPage.quietHoursEnd') }}</label>
              <input
                v-model="quietEnd"
                type="time"
                class="input"
                data-testid="notification-setting-quiet-end"
              />
            </div>
            <div>
              <label class="form-label">{{ t('settingsPage.quietHoursTimezone') }}</label>
              <input
                v-model="quietTimezone"
                class="input"
                list="notification-quiet-timezone-options"
                data-testid="notification-setting-quiet-timezone"
              />
              <datalist id="notification-quiet-timezone-options">
                <option v-for="tz in timezoneOptions" :key="tz" :value="tz" />
              </datalist>
            </div>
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
