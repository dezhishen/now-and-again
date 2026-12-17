import type {
  NotificationChannel,
  NotificationChannelInput,
  NotificationChannelPlugin,
  NotificationConfigField,
} from '@/types'

export interface NotificationChannelForm {
  name: string
  channel: string
  enabled: boolean
  config: Record<string, any>
  sort_order: number
}

export type NotificationChannelValidationError =
  | { code: 'pluginRequired' }
  | { code: 'pluginNotFound' }
  | { code: 'nameTooLong' }
  | { code: 'fieldRequired'; fieldKey: string }
  | { code: 'fieldNumber'; fieldKey: string }
  | { code: 'fieldEmail'; fieldKey: string }

const MAX_NAME_LEN = 128
const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

export function findNotificationPlugin(
  name: string | null | undefined,
  plugins: NotificationChannelPlugin[],
): NotificationChannelPlugin | undefined {
  return (plugins || []).find((plugin) => plugin.name === name)
}

export function defaultNotificationFieldValue(field: NotificationConfigField): any {
  const raw = (field.default ?? '') as string | boolean | number | null | undefined
  if (field.type === 'checkbox') {
    return raw === true || raw === 'true' || raw === '1'
  }
  if (field.type === 'number') {
    if (raw === '' || raw === null || raw === undefined) return ''
    const num = Number(raw)
    return Number.isFinite(num) ? num : ''
  }
  return raw
}

export function defaultNotificationChannelConfig(
  plugin: NotificationChannelPlugin | undefined,
): Record<string, any> {
  const config: Record<string, any> = {}
  for (const field of plugin?.config_schema || []) {
    config[field.key] = defaultNotificationFieldValue(field)
  }
  return config
}

export function createNotificationChannelForm(
  pluginName = '',
  plugins: NotificationChannelPlugin[] = [],
): NotificationChannelForm {
  const plugin = findNotificationPlugin(pluginName, plugins) || (pluginName ? undefined : plugins?.[0])
  return {
    name: '',
    channel: plugin?.name || pluginName || '',
    enabled: true,
    config: defaultNotificationChannelConfig(plugin),
    sort_order: 0,
  }
}

export function channelToNotificationChannelForm(
  channel: NotificationChannel,
  plugins: NotificationChannelPlugin[],
): NotificationChannelForm {
  const plugin = findNotificationPlugin(channel.channel, plugins)
  const config: Record<string, any> = { ...(channel.config || {}) }
  for (const field of plugin?.config_schema || []) {
    if (!(field.key in config) || config[field.key] === null || config[field.key] === undefined) {
      config[field.key] = defaultNotificationFieldValue(field)
    }
  }
  return {
    name: channel.name || '',
    channel: channel.channel || '',
    enabled: channel.enabled,
    config,
    sort_order: channel.sort_order || 0,
  }
}

export function changeNotificationChannelPlugin(
  form: NotificationChannelForm,
  pluginName: string,
  plugins: NotificationChannelPlugin[],
): NotificationChannelForm {
  const plugin = findNotificationPlugin(pluginName, plugins)
  return {
    ...form,
    channel: plugin?.name || pluginName || '',
    config: defaultNotificationChannelConfig(plugin),
  }
}

export function coerceNotificationFieldValue(field: NotificationConfigField, raw: unknown): any {
  if (field.type === 'checkbox') return Boolean(raw)
  if (field.type === 'number') {
    if (raw === '' || raw === null || raw === undefined) return ''
    const num = Number(raw)
    return Number.isFinite(num) ? num : raw
  }
  return raw === null || raw === undefined ? '' : String(raw)
}

export function formToNotificationChannelInput(
  form: NotificationChannelForm,
  plugins: NotificationChannelPlugin[],
): NotificationChannelInput {
  const plugin = findNotificationPlugin(form.channel, plugins)
  const config: Record<string, any> = { ...(form.config || {}) }
  for (const field of plugin?.config_schema || []) {
    const value = config[field.key]
    if (field.type === 'number') {
      if (value === '' || value === null || value === undefined) {
        delete config[field.key]
      } else {
        config[field.key] = typeof value === 'number' ? value : Number(value)
      }
    } else if (field.type === 'checkbox') {
      config[field.key] = Boolean(value)
    } else if (value === null || value === undefined) {
      delete config[field.key]
    }
  }
  return {
    name: (form.name || '').trim(),
    channel: form.channel,
    enabled: form.enabled,
    config,
    sort_order: Number(form.sort_order) || 0,
  }
}

function isEmptyValue(value: unknown): boolean {
  if (value === null || value === undefined) return true
  if (typeof value === 'string') return value.trim() === ''
  return false
}

export function validateNotificationChannelForm(
  form: NotificationChannelForm,
  plugins: NotificationChannelPlugin[],
): NotificationChannelValidationError | null {
  if (!form.channel) return { code: 'pluginRequired' }
  const plugin = findNotificationPlugin(form.channel, plugins)
  if (!plugin) return { code: 'pluginNotFound' }
  if ((form.name || '').trim().length > MAX_NAME_LEN) return { code: 'nameTooLong' }

  for (const field of plugin.config_schema || []) {
    const value = form.config?.[field.key]
    if (field.required && isEmptyValue(value)) {
      return { code: 'fieldRequired', fieldKey: field.key }
    }
    if (isEmptyValue(value)) continue
    if (field.type === 'number' && !Number.isFinite(Number(value))) {
      return { code: 'fieldNumber', fieldKey: field.key }
    }
    if (field.type === 'email' && !EMAIL_RE.test(String(value).trim())) {
      return { code: 'fieldEmail', fieldKey: field.key }
    }
  }
  return null
}

/** Human-readable summary of a channel's non-secret config values. */
export function notificationChannelConfigSummary(
  channel: NotificationChannel,
  plugin: NotificationChannelPlugin | undefined,
): string {
  if (!plugin) return ''
  const parts: string[] = []
  for (const field of plugin.config_schema || []) {
    if (field.type === 'password') continue
    const value = channel.config?.[field.key]
    if (isEmptyValue(value)) continue
    parts.push(`${field.label || field.key}: ${String(value)}`)
    if (parts.length >= 3) break
  }
  return parts.join(' · ')
}

/** Translate a validation error into an i18n message key/value pair input. */
export function notificationChannelValidationKey(error: NotificationChannelValidationError): string {
  switch (error.code) {
    case 'pluginRequired': return 'notificationChannel.pluginRequired'
    case 'pluginNotFound': return 'notificationChannel.pluginNotFound'
    case 'nameTooLong': return 'notificationChannel.nameTooLong'
    case 'fieldRequired': return 'notificationChannel.requiredField'
    case 'fieldNumber': return 'notificationChannel.numberField'
    case 'fieldEmail': return 'notificationChannel.emailField'
  }
}
