<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n, type I18nKey } from '@/i18n'
import { api } from '@/api/client'
import { useErrorHandler } from '@/composables/useErrorHandler'
import { useToast } from '@/composables/useToast'
import { COMMON_TIMEZONES, getDeviceTimezone } from '@/composables/timezone'
import ErrorDisplay from '@/components/ErrorDisplay.vue'
import type {
  NotificationChannel,
  NotificationConfigField,
  NotificationEventCatalog,
  NotificationEventDefinition,
  NotificationEventKey,
  NotificationEventOptions,
  NotificationEventSetting,
  NotificationEventSettingInput,
} from '@/types'

interface EventFormState {
  enabled: boolean
  channel_ids: string[]
  quiet_override: boolean
  quiet_enabled: boolean
  quiet_start: string
  quiet_end: string
  quiet_timezone: string
  options: NotificationEventOptions
}

const props = defineProps<{
  moduleId: string
  events: NotificationEventKey[]
  titleKey?: I18nKey
  hintKey?: I18nKey
}>()

const DEFAULT_QUIET_START = '22:00'
const DEFAULT_QUIET_END = '08:00'

const EVENT_LABEL_KEYS: Record<NotificationEventKey, I18nKey> = {
  family_join_request: 'settingsPage.eventFamilyJoinRequest',
  family_join_result: 'settingsPage.eventFamilyJoinResult',
  group_join_request: 'settingsPage.eventGroupJoinRequest',
  group_join_result: 'settingsPage.eventGroupJoinResult',
  chain_next_todo: 'settingsPage.eventChainNextTodo',
  todo_due_soon: 'settingsPage.eventTodoDueSoon',
  todo_overdue: 'settingsPage.eventTodoOverdue',
  daily_digest: 'settingsPage.eventDailyDigest',
}

const OPTION_TEXT_KEYS: Record<string, { label: I18nKey; description: I18nKey }> = {
  'todo_due_soon.lead_minutes': {
    label: 'settingsPage.optionLeadMinutes',
    description: 'settingsPage.optionLeadMinutesHint',
  },
  'todo_overdue.repeat_interval_minutes': {
    label: 'settingsPage.optionRepeatInterval',
    description: 'settingsPage.optionRepeatIntervalHint',
  },
  'todo_overdue.max_repeats': {
    label: 'settingsPage.optionMaxRepeats',
    description: 'settingsPage.optionMaxRepeatsHint',
  },
  'daily_digest.send_times': {
    label: 'settingsPage.optionDigestTimes',
    description: 'settingsPage.optionDigestTimesHint',
  },
  'daily_digest.include_overdue': {
    label: 'settingsPage.optionIncludeOverdue',
    description: 'settingsPage.optionIncludeOverdueHint',
  },
  'daily_digest.include_undated': {
    label: 'settingsPage.optionIncludeUndated',
    description: 'settingsPage.optionIncludeUndatedHint',
  },
  'daily_digest.max_items': {
    label: 'settingsPage.optionMaxItems',
    description: 'settingsPage.optionMaxItemsHint',
  },
}

const { t } = useI18n()
const toast = useToast()
const { error, setError, clearError } = useErrorHandler()

const channels = ref<NotificationChannel[]>([])
const definitions = ref<NotificationEventDefinition[]>([])
const eventForms = reactive<Record<string, EventFormState>>({})
const loading = ref(false)
const saving = ref(false)
const timezoneOptions = computed(() => Array.from(new Set([getDeviceTimezone(), ...COMMON_TIMEZONES])))
const selectedEvents = computed(() => new Set(props.events))

function visibleChannelIds(): Set<string> {
  return new Set(channels.value.map(channel => channel.id))
}

function buildEventOptions(definition: NotificationEventDefinition, saved?: NotificationEventSetting): NotificationEventOptions {
  const options: NotificationEventOptions = { ...definition.defaults }
  if (saved?.options) {
    for (const field of definition.options) {
      if (saved.options[field.key] !== undefined) {
        options[field.key] = saved.options[field.key]
      }
    }
  }
  return options
}

function applyCatalog(catalog: NotificationEventCatalog) {
  definitions.value = (Array.isArray(catalog.definitions) ? catalog.definitions : [])
    .filter(definition => selectedEvents.value.has(definition.event))
  const savedByEvent = new Map<string, NotificationEventSetting>()
  for (const item of catalog.settings || []) {
    savedByEvent.set(item.event, item)
  }
  const allowed = visibleChannelIds()
  for (const definition of definitions.value) {
    const saved = savedByEvent.get(definition.event)
    const quiet = saved?.quiet_hours
    eventForms[definition.event] = {
      enabled: saved ? !!saved.enabled : true,
      channel_ids: Array.isArray(saved?.channel_ids)
        ? saved.channel_ids.filter(id => allowed.has(id))
        : [],
      quiet_override: !!quiet,
      quiet_enabled: !!quiet?.enabled,
      quiet_start: quiet?.start || DEFAULT_QUIET_START,
      quiet_end: quiet?.end || DEFAULT_QUIET_END,
      quiet_timezone: quiet?.timezone || getDeviceTimezone() || 'UTC',
      options: buildEventOptions(definition, saved),
    }
  }
}

function eventForm(event: NotificationEventKey): EventFormState {
  return eventForms[event]
}

function eventLabel(event: NotificationEventKey): string {
  return t(EVENT_LABEL_KEYS[event])
}

function optionLabel(event: NotificationEventKey, field: NotificationConfigField): string {
  const text = OPTION_TEXT_KEYS[`${event}.${field.key}`]
  return text ? t(text.label) : field.label
}

function optionDescription(event: NotificationEventKey, field: NotificationConfigField): string {
  const text = OPTION_TEXT_KEYS[`${event}.${field.key}`]
  return text ? t(text.description) : (field.description || '')
}

async function load() {
  loading.value = true
  clearError()
  try {
    const [channelList, eventCatalog] = await Promise.all([
      api.get<NotificationChannel[]>('/users/me/notification-channels'),
      api.get<NotificationEventCatalog>('/users/me/notification-event-settings'),
    ])
    channels.value = (Array.isArray(channelList) ? channelList : []).filter(c => c.enabled)
    applyCatalog(eventCatalog)
  } catch (e) {
    setError(e)
  } finally {
    loading.value = false
  }
}

onMounted(() => { void load() })

function toggleEventChannel(form: EventFormState, id: string) {
  form.channel_ids = form.channel_ids.includes(id)
    ? form.channel_ids.filter(x => x !== id)
    : [...form.channel_ids, id]
}

function buildEventInput(definition: NotificationEventDefinition): NotificationEventSettingInput {
  const form = eventForm(definition.event)
  const input: NotificationEventSettingInput = {
    event: definition.event,
    enabled: form.enabled,
    channel_ids: [...form.channel_ids],
    options: { ...form.options },
  }
  if (form.quiet_override) {
    input.quiet_hours = {
      enabled: form.quiet_enabled,
      start: form.quiet_start,
      end: form.quiet_end,
      timezone: form.quiet_timezone.trim(),
    }
  }
  return input
}

async function save() {
  saving.value = true
  clearError()
  try {
    const eventInputs = definitions.value.map(buildEventInput)
    const savedEvents = await api.put<NotificationEventSetting[]>(
      '/users/me/notification-event-settings',
      eventInputs,
    )
    applyCatalog({ definitions: definitions.value, settings: savedEvents })
    toast.success(t('settingsPage.eventNotificationSaved'))
  } catch (e) {
    setError(e)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <section class="card" :data-testid="`notification-event-settings-${moduleId}`">
    <ErrorDisplay :error="error" @close="clearError" />
    <div class="mb-3">
      <h4 class="text-sm font-semibold text-gray-700 dark:text-gray-200">
        {{ titleKey ? t(titleKey) : t('settingsPage.notificationEvents') }}
      </h4>
      <p class="text-xs text-gray-400 mt-1">
        {{ hintKey ? t(hintKey) : t('settingsPage.notificationEventsHint') }}
      </p>
    </div>

    <p v-if="loading" class="text-xs text-gray-400">{{ t('app.loading') }}</p>
    <template v-else>
      <div class="grid grid-cols-1 lg:grid-cols-2 gap-3">
        <div
          v-for="definition in definitions"
          :key="definition.event"
          class="rounded-md border border-gray-200 dark:border-gray-700 p-3"
          :class="{ 'opacity-70': !eventForm(definition.event).enabled }"
          :data-testid="`notification-event-${definition.event}`"
        >
          <label class="flex items-center gap-2 text-sm font-medium text-gray-700 dark:text-gray-200">
            <input
              v-model="eventForm(definition.event).enabled"
              type="checkbox"
              :data-testid="`notification-setting-event-${definition.event}`"
            />
            <span>{{ eventLabel(definition.event) }}</span>
          </label>

          <div class="mt-3">
            <p class="form-label">{{ t('settingsPage.eventChannels') }}</p>
            <p v-if="channels.length === 0" class="text-xs text-gray-400">{{ t('settingsPage.notificationNoChannels') }}</p>
            <div v-else class="space-y-1">
              <label
                v-for="channel in channels"
                :key="channel.id"
                class="flex items-center gap-2 text-xs dark:text-gray-300"
              >
                <input
                  type="checkbox"
                  :checked="eventForm(definition.event).channel_ids.includes(channel.id)"
                  :data-testid="`notification-event-channel-${definition.event}-${channel.id}`"
                  @change="toggleEventChannel(eventForm(definition.event), channel.id)"
                />
                <span class="truncate">{{ channel.name }}</span>
                <span class="text-[11px] text-gray-400">({{ channel.channel }})</span>
              </label>
            </div>
            <p class="text-[11px] text-gray-400 mt-1">{{ t('settingsPage.eventChannelsHint') }}</p>
          </div>

          <div class="mt-3 pt-2 border-t border-gray-100 dark:border-gray-700">
            <label class="flex items-center gap-2 text-xs dark:text-gray-300">
              <input
                v-model="eventForm(definition.event).quiet_override"
                type="checkbox"
                :data-testid="`notification-event-quiet-override-${definition.event}`"
              />
              {{ t('settingsPage.eventQuietOverride') }}
            </label>
            <p class="text-[11px] text-gray-400 mt-1">{{ t('settingsPage.eventQuietOverrideHint') }}</p>
            <div v-if="eventForm(definition.event).quiet_override" class="mt-2 space-y-2">
              <label class="flex items-center gap-2 text-xs dark:text-gray-300">
                <input
                  v-model="eventForm(definition.event).quiet_enabled"
                  type="checkbox"
                  :data-testid="`notification-event-quiet-enabled-${definition.event}`"
                />
                {{ t('settingsPage.quietHoursEnabled') }}
              </label>
              <div class="grid grid-cols-1 sm:grid-cols-3 gap-2">
                <div>
                  <label class="form-label">{{ t('settingsPage.quietHoursStart') }}</label>
                  <input
                    v-model="eventForm(definition.event).quiet_start"
                    type="time"
                    class="input"
                    :data-testid="`notification-event-quiet-start-${definition.event}`"
                  />
                </div>
                <div>
                  <label class="form-label">{{ t('settingsPage.quietHoursEnd') }}</label>
                  <input
                    v-model="eventForm(definition.event).quiet_end"
                    type="time"
                    class="input"
                    :data-testid="`notification-event-quiet-end-${definition.event}`"
                  />
                </div>
                <div>
                  <label class="form-label">{{ t('settingsPage.quietHoursTimezone') }}</label>
                  <input
                    v-model="eventForm(definition.event).quiet_timezone"
                    class="input"
                    :list="`notification-event-quiet-timezone-options-${definition.event}`"
                    :data-testid="`notification-event-quiet-timezone-${definition.event}`"
                  />
                  <datalist :id="`notification-event-quiet-timezone-options-${definition.event}`">
                    <option v-for="tz in timezoneOptions" :key="tz" :value="tz" />
                  </datalist>
                </div>
              </div>
            </div>
          </div>

          <div class="mt-3 pt-2 border-t border-gray-100 dark:border-gray-700">
            <p class="form-label">{{ t('settingsPage.eventOptions') }}</p>
            <p v-if="definition.options.length === 0" class="text-xs text-gray-400">{{ t('settingsPage.eventNoOptions') }}</p>
            <div v-else class="space-y-2">
              <div v-for="field in definition.options" :key="field.key">
                <label v-if="field.type === 'checkbox'" class="flex items-center gap-2 text-xs dark:text-gray-300">
                  <input
                    v-model="eventForm(definition.event).options[field.key]"
                    type="checkbox"
                    :data-testid="`notification-event-option-${definition.event}-${field.key}`"
                  />
                  {{ optionLabel(definition.event, field) }}
                </label>
                <template v-else>
                  <label class="form-label">{{ optionLabel(definition.event, field) }}</label>
                  <input
                    v-if="field.type === 'number'"
                    v-model.number="eventForm(definition.event).options[field.key]"
                    type="number"
                    class="input"
                    :min="field.min"
                    :max="field.max"
                    :step="field.step || '1'"
                    :placeholder="field.placeholder"
                    :data-testid="`notification-event-option-${definition.event}-${field.key}`"
                  />
                  <input
                    v-else
                    v-model="eventForm(definition.event).options[field.key]"
                    type="text"
                    class="input"
                    :placeholder="field.placeholder"
                    :data-testid="`notification-event-option-${definition.event}-${field.key}`"
                  />
                </template>
                <p class="text-[11px] text-gray-400 mt-0.5">{{ optionDescription(definition.event, field) }}</p>
              </div>
            </div>
          </div>
        </div>
      </div>

      <div class="mt-4">
        <button
          type="button"
          class="btn-primary text-sm"
          :data-testid="`notification-event-settings-save-${moduleId}`"
          :disabled="saving"
          @click="save"
        >
          {{ saving ? t('app.saving') : t('settingsPage.saveEventNotificationSetting') }}
        </button>
      </div>
    </template>
  </section>
</template>
