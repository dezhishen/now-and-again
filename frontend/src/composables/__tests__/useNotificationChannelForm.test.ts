import { describe, expect, it } from 'vitest'
import {
  changeNotificationChannelPlugin,
  channelToNotificationChannelForm,
  coerceNotificationFieldValue,
  createNotificationChannelForm,
  defaultNotificationChannelConfig,
  findNotificationPlugin,
  formToNotificationChannelInput,
  notificationChannelConfigSummary,
  validateNotificationChannelForm,
} from '@/composables/useNotificationChannelForm'
import type { NotificationChannel, NotificationChannelPlugin } from '@/types'

const emailPlugin: NotificationChannelPlugin = {
  name: 'email',
  display_name: '邮件',
  description: 'SMTP 邮件',
  config_schema: [
    { key: 'smtp_host', label: 'SMTP 服务器', type: 'text', required: true },
    { key: 'smtp_port', label: 'SMTP 端口', type: 'number', required: true, default: '587' },
    { key: 'username', label: '用户名', type: 'text' },
    { key: 'password', label: '密码', type: 'password' },
    { key: 'from', label: '发件人', type: 'email', required: true },
    { key: 'to', label: '收件人', type: 'text', required: true },
  ],
}

const webhookPlugin: NotificationChannelPlugin = {
  name: 'webhook',
  display_name: 'Webhook',
  config_schema: [
    { key: 'url', label: 'URL', type: 'text', required: true },
    { key: 'enabled', label: '启用', type: 'checkbox', default: 'true' },
    { key: 'mode', label: '模式', type: 'select', options: [{ label: '普通', value: 'normal' }] },
    { key: 'body', label: '内容', type: 'textarea' },
  ],
}

const plugins = [emailPlugin, webhookPlugin]

const apiChannel: NotificationChannel = {
  id: 'c1',
  family_id: 'f1',
  name: 'family-email',
  channel: 'email',
  enabled: true,
  config: {
    smtp_host: 'smtp.example.com',
    smtp_port: 465,
    from: 'sender@example.com',
    to: 'a@example.com, b@example.com',
    custom_key: 'keep-me',
  },
  sort_order: 2,
}

describe('useNotificationChannelForm', () => {
  it('finds plugins and builds default config from schema', () => {
    expect(findNotificationPlugin('email', plugins)?.display_name).toBe('邮件')
    expect(findNotificationPlugin('missing', plugins)).toBeUndefined()
    expect(defaultNotificationChannelConfig(emailPlugin)).toEqual({
      smtp_host: '',
      smtp_port: 587,
      username: '',
      password: '',
      from: '',
      to: '',
    })
    expect(defaultNotificationChannelConfig(webhookPlugin)).toEqual({
      url: '',
      enabled: true,
      mode: '',
      body: '',
    })
  })

  it('creates a form with the first plugin by default', () => {
    expect(createNotificationChannelForm('', plugins)).toEqual({
      name: '',
      channel: 'email',
      enabled: true,
      config: defaultNotificationChannelConfig(emailPlugin),
      sort_order: 0,
    })
    expect(createNotificationChannelForm('webhook', plugins).channel).toBe('webhook')
  })

  it('converts API channels to forms, merging defaults and preserving unknown config', () => {
    const form = channelToNotificationChannelForm(apiChannel, plugins)
    expect(form.name).toBe('family-email')
    expect(form.channel).toBe('email')
    expect(form.enabled).toBe(true)
    expect(form.sort_order).toBe(2)
    expect(form.config).toEqual({
      smtp_host: 'smtp.example.com',
      smtp_port: 465,
      username: '',
      password: '',
      from: 'sender@example.com',
      to: 'a@example.com, b@example.com',
      custom_key: 'keep-me',
    })
  })

  it('switches plugin and resets config to new plugin defaults', () => {
    const form = channelToNotificationChannelForm(apiChannel, plugins)
    const switched = changeNotificationChannelPlugin({ ...form, name: 'my-channel' }, 'webhook', plugins)
    expect(switched.channel).toBe('webhook')
    expect(switched.name).toBe('my-channel')
    expect(switched.config).toEqual(defaultNotificationChannelConfig(webhookPlugin))
  })

  it('coerces input values based on field type', () => {
    expect(coerceNotificationFieldValue(emailPlugin.config_schema[1], '2525')).toBe(2525)
    expect(coerceNotificationFieldValue(emailPlugin.config_schema[1], '')).toBe('')
    expect(coerceNotificationFieldValue(emailPlugin.config_schema[1], 'abc')).toBe('abc')
    expect(coerceNotificationFieldValue(webhookPlugin.config_schema[1], true)).toBe(true)
    expect(coerceNotificationFieldValue(emailPlugin.config_schema[0], ' host ')).toBe(' host ')
  })

  it('converts form to API input without server-owned fields', () => {
    const form = channelToNotificationChannelForm(apiChannel, plugins)
    form.config.smtp_port = '2525'
    form.name = '  family-email  '
    const input = formToNotificationChannelInput(form, plugins)
    expect(input).toEqual({
      name: 'family-email',
      channel: 'email',
      enabled: true,
      config: {
        smtp_host: 'smtp.example.com',
        smtp_port: 2525,
        username: '',
        password: '',
        from: 'sender@example.com',
        to: 'a@example.com, b@example.com',
        custom_key: 'keep-me',
      },
      sort_order: 2,
    })
    expect('id' in input).toBe(false)
    expect('family_id' in input).toBe(false)

    const emptyNumber = createNotificationChannelForm('email', plugins)
    emptyNumber.config.smtp_host = 'smtp.example.com'
    emptyNumber.config.from = 'sender@example.com'
    emptyNumber.config.to = 'a@example.com'
    emptyNumber.config.smtp_port = ''
    expect('smtp_port' in formToNotificationChannelInput(emptyNumber, plugins).config).toBe(false)
  })

  it('validates plugins, required fields, numbers and emails', () => {
    const valid = createNotificationChannelForm('email', plugins)
    valid.config.smtp_host = 'smtp.example.com'
    valid.config.from = 'sender@example.com'
    valid.config.to = 'a@example.com'
    expect(validateNotificationChannelForm(valid, plugins)).toBeNull()

    expect(validateNotificationChannelForm({ ...valid, channel: '' }, plugins)).toEqual({ code: 'pluginRequired' })
    expect(validateNotificationChannelForm({ ...valid, channel: 'nope' }, plugins)).toEqual({ code: 'pluginNotFound' })
    expect(validateNotificationChannelForm({ ...valid, name: 'x'.repeat(129) }, plugins)).toEqual({ code: 'nameTooLong' })
    expect(validateNotificationChannelForm({ ...valid, config: { ...valid.config, smtp_host: '  ' } }, plugins)).toEqual({ code: 'fieldRequired', fieldKey: 'smtp_host' })
    expect(validateNotificationChannelForm({ ...valid, config: { ...valid.config, from: 'not-email' } }, plugins)).toEqual({ code: 'fieldEmail', fieldKey: 'from' })
    expect(validateNotificationChannelForm({ ...valid, config: { ...valid.config, smtp_port: 'abc' } }, plugins)).toEqual({ code: 'fieldNumber', fieldKey: 'smtp_port' })
  })

  it('builds a non-secret config summary', () => {
    expect(notificationChannelConfigSummary(apiChannel, emailPlugin)).toBe(
      'SMTP 服务器: smtp.example.com · SMTP 端口: 465 · 发件人: sender@example.com',
    )
    expect(notificationChannelConfigSummary(apiChannel, undefined)).toBe('')
  })
})
