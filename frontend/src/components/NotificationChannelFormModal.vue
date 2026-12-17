<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from '@/i18n'
import type { NotificationChannelPlugin, NotificationConfigField } from '@/types'
import {
  changeNotificationChannelPlugin,
  coerceNotificationFieldValue,
  findNotificationPlugin,
  notificationChannelValidationKey,
  validateNotificationChannelForm,
  type NotificationChannelForm,
  type NotificationChannelValidationError,
} from '@/composables/useNotificationChannelForm'

const props = withDefaults(defineProps<{
  form: NotificationChannelForm | null
  plugins: NotificationChannelPlugin[]
  editing?: boolean
  saving?: boolean
  error?: string | null
}>(), {
  editing: false,
  saving: false,
  error: null,
})

const emit = defineEmits<{
  'update:form': [value: NotificationChannelForm]
  close: []
  save: [value: NotificationChannelForm]
}>()

const { t, td } = useI18n()
const localError = ref<NotificationChannelValidationError | null>(null)

const selectedPlugin = computed(() => findNotificationPlugin(props.form?.channel, props.plugins))

watch(() => props.form, () => {
  localError.value = null
})

function fieldLabel(fieldKey: string): string {
  const field = selectedPlugin.value?.config_schema?.find((f) => f.key === fieldKey)
  return field?.label || fieldKey
}

function translateValidation(error: NotificationChannelValidationError): string {
  const key = notificationChannelValidationKey(error)
  const fieldKey = 'fieldKey' in error ? error.fieldKey : ''
  return td(key, { field: fieldLabel(fieldKey) })
}

const displayError = computed(() => {
  if (props.error) return props.error
  if (!localError.value) return ''
  return translateValidation(localError.value)
})

function update(patch: Partial<NotificationChannelForm>) {
  if (!props.form) return
  emit('update:form', { ...props.form, ...patch })
}

function updateConfig(key: string, value: any) {
  if (!props.form) return
  emit('update:form', {
    ...props.form,
    config: { ...(props.form.config || {}), [key]: value },
  })
}

function fieldValue(field: NotificationConfigField): any {
  const value = props.form?.config?.[field.key]
  return value === null || value === undefined ? '' : value
}

function inputType(field: NotificationConfigField): string {
  switch (field.type) {
    case 'password': return 'password'
    case 'number': return 'number'
    case 'email': return 'email'
    default: return 'text'
  }
}

function onNameInput(event: Event) {
  update({ name: (event.target as HTMLInputElement).value })
}

function onEnabledChange(event: Event) {
  update({ enabled: (event.target as HTMLInputElement).checked })
}

function onPluginChange(event: Event) {
  if (!props.form) return
  localError.value = null
  emit('update:form', changeNotificationChannelPlugin(props.form, (event.target as HTMLSelectElement).value, props.plugins))
}

function onFieldInput(field: NotificationConfigField, event: Event) {
  const target = event.target as HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement
  const raw = field.type === 'checkbox'
    ? (target as HTMLInputElement).checked
    : target.value
  updateConfig(field.key, coerceNotificationFieldValue(field, raw))
}

function close() {
  if (props.saving) return
  emit('close')
}

function submit() {
  if (!props.form) return
  const validation = validateNotificationChannelForm(props.form, props.plugins)
  if (validation) {
    localError.value = validation
    return
  }
  localError.value = null
  emit('save', props.form)
}
</script>

<template>
  <Teleport to="body">
    <div
      v-if="form"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/40"
      data-testid="notification-channel-modal"
      @click.self="close"
    >
      <div class="bg-white dark:bg-gray-800 rounded-xl shadow-xl p-6 w-full max-w-lg mx-4 max-h-[90vh] overflow-y-auto" v-esc="close">
        <h3 class="text-lg font-semibold mb-4 dark:text-gray-200">
          {{ editing ? t('notificationChannel.editTitle') : t('notificationChannel.addTitle') }}
        </h3>

        <p v-if="displayError" class="mb-3 text-xs text-danger rounded-lg border border-red-200 dark:border-red-900 bg-red-50 dark:bg-red-900/20 px-3 py-2" data-testid="notification-channel-error">
          {{ displayError }}
        </p>

        <!-- Plugin -->
        <label class="block text-sm text-gray-500 dark:text-gray-400 mb-1">{{ t('notificationChannel.plugin') }}</label>
        <select
          :value="form.channel"
          class="input mb-1"
          data-testid="notification-channel-plugin"
          @change="onPluginChange"
        >
          <option v-if="plugins.length === 0" value="">{{ t('notificationChannel.pluginPlaceholder') }}</option>
          <option v-for="plugin in plugins" :key="plugin.name" :value="plugin.name">
            {{ plugin.display_name || plugin.name }}
          </option>
        </select>
        <p v-if="selectedPlugin?.description" class="text-xs text-gray-400 mb-3">{{ selectedPlugin.description }}</p>
        <div v-else class="mb-3"></div>

        <!-- Name -->
        <label class="block text-sm text-gray-500 dark:text-gray-400 mb-1">{{ t('notificationChannel.name') }}</label>
        <input
          :value="form.name"
          class="input mb-3"
          data-testid="notification-channel-name"
          :placeholder="t('notificationChannel.namePlaceholder')"
          @input="onNameInput"
        />

        <!-- Enabled -->
        <label class="flex items-center gap-2 text-sm text-gray-600 dark:text-gray-300 mb-4">
          <input
            type="checkbox"
            :checked="form.enabled"
            data-testid="notification-channel-enabled"
            @change="onEnabledChange"
          />
          {{ t('notificationChannel.enabled') }}
        </label>

        <!-- Dynamic plugin config -->
        <div v-if="selectedPlugin && selectedPlugin.config_schema?.length" class="space-y-3 mb-4">
          <div v-for="field in selectedPlugin.config_schema" :key="field.key">
            <template v-if="field.type === 'checkbox'">
              <label class="flex items-center gap-2 text-sm text-gray-600 dark:text-gray-300">
                <input
                  type="checkbox"
                  :checked="Boolean(fieldValue(field))"
                  :data-testid="`notification-config-${field.key}`"
                  @change="onFieldInput(field, $event)"
                />
                <span>{{ field.label || field.key }}</span>
                <span v-if="field.required" class="text-danger">*</span>
              </label>
            </template>
            <template v-else>
              <label class="block text-sm text-gray-500 dark:text-gray-400 mb-1">
                {{ field.label || field.key }}
                <span v-if="field.required" class="text-danger">*</span>
              </label>
              <select
                v-if="field.type === 'select'"
                :value="fieldValue(field)"
                class="input"
                :data-testid="`notification-config-${field.key}`"
                @change="onFieldInput(field, $event)"
              >
                <option value="">{{ t('notificationChannel.selectPlaceholder') }}</option>
                <option v-for="option in field.options || []" :key="option.value" :value="option.value">
                  {{ option.label }}
                </option>
              </select>
              <textarea
                v-else-if="field.type === 'textarea'"
                :value="fieldValue(field)"
                rows="3"
                class="input"
                :placeholder="field.placeholder || ''"
                :data-testid="`notification-config-${field.key}`"
                @input="onFieldInput(field, $event)"
              />
              <input
                v-else
                :type="inputType(field)"
                :value="fieldValue(field)"
                class="input"
                :placeholder="field.placeholder || ''"
                :data-testid="`notification-config-${field.key}`"
                @input="onFieldInput(field, $event)"
              />
            </template>
            <p v-if="field.description" class="text-xs text-gray-400 mt-1">{{ field.description }}</p>
          </div>
        </div>

        <div class="flex gap-2 justify-end">
          <button type="button" class="btn-secondary text-sm" data-testid="notification-channel-cancel" :disabled="saving" @click="close">
            {{ t('notificationChannel.cancel') }}
          </button>
          <button type="button" class="btn-primary text-sm" data-testid="notification-channel-save" :disabled="saving" @click="submit">
            {{ saving ? t('notificationChannel.saving') : t('notificationChannel.save') }}
          </button>
        </div>
      </div>
    </div>
  </Teleport>
</template>
