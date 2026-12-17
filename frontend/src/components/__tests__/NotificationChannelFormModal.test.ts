import { describe, expect, it, vi } from 'vitest'

vi.hoisted(() => {
  const storage = {
    getItem: () => null,
    setItem: () => {},
    removeItem: () => {},
    clear: () => {},
    key: () => null,
    length: 0,
  }
  Object.defineProperty(globalThis, 'localStorage', { value: storage, configurable: true })
})

import { mount } from '@vue/test-utils'
import i18n from '@/i18n'
import NotificationChannelFormModal from '@/components/NotificationChannelFormModal.vue'
import {
  createNotificationChannelForm,
  defaultNotificationChannelConfig,
} from '@/composables/useNotificationChannelForm'
import type { NotificationChannelPlugin } from '@/types'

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

function validForm() {
  return {
    ...createNotificationChannelForm('email', plugins),
    name: 'family-email',
    config: {
      ...defaultNotificationChannelConfig(emailPlugin),
      smtp_host: 'smtp.example.com',
      from: 'sender@example.com',
      to: 'receiver@example.com',
    },
  }
}

function mountModal(props: Record<string, unknown>) {
  return mount(NotificationChannelFormModal, {
    props: props as any,
    global: {
      plugins: [i18n],
      stubs: { Teleport: true },
      directives: { esc: () => {} },
    },
  })
}

function lastUpdatedForm(wrapper: ReturnType<typeof mountModal>): any {
  const events = wrapper.emitted('update:form') as unknown[][] | undefined
  return events?.[events.length - 1]?.[0] as any
}

describe('NotificationChannelFormModal', () => {
  it('renders dynamic plugin schema fields with default values', () => {
    const form = createNotificationChannelForm('email', plugins)
    const wrapper = mountModal({ form, plugins })
    expect(wrapper.find('[data-testid="notification-channel-modal"]').exists()).toBe(true)
    const host = wrapper.get('[data-testid="notification-config-smtp_host"]')
    expect((host.element as HTMLInputElement).value).toBe('')
    const port = wrapper.get('[data-testid="notification-config-smtp_port"]')
    expect((port.element as HTMLInputElement).value).toBe('587')
    const password = wrapper.get('[data-testid="notification-config-password"]')
    expect((password.element as HTMLInputElement).type).toBe('password')
    expect(wrapper.text()).toContain('SMTP 服务器')
  })

  it('emits updated form when plugin config and name change', async () => {
    const form = createNotificationChannelForm('email', plugins)
    const wrapper = mountModal({ form, plugins })
    await wrapper.get('[data-testid="notification-config-smtp_host"]').setValue('smtp.example.com')
    let updated = lastUpdatedForm(wrapper)
    expect(updated.config.smtp_host).toBe('smtp.example.com')
    expect(updated.channel).toBe('email')

    await wrapper.get('[data-testid="notification-channel-name"]').setValue('my-email')
    updated = lastUpdatedForm(wrapper)
    expect(updated.name).toBe('my-email')

    const port = wrapper.get('[data-testid="notification-config-smtp_port"]')
    await port.setValue('2525')
    updated = lastUpdatedForm(wrapper)
    expect(updated.config.smtp_port).toBe(2525)

    const pluginSelect = wrapper.get('[data-testid="notification-channel-plugin"]')
    await pluginSelect.setValue('webhook')
    updated = lastUpdatedForm(wrapper)
    expect(updated.channel).toBe('webhook')
    expect(updated.config).toEqual(defaultNotificationChannelConfig(webhookPlugin))
  })

  it('blocks save and shows field errors for invalid config', async () => {
    const form = createNotificationChannelForm('email', plugins)
    const wrapper = mountModal({ form, plugins })
    await wrapper.get('[data-testid="notification-channel-save"]').trigger('click')
    expect(wrapper.emitted('save')).toBeUndefined()
    expect(wrapper.get('[data-testid="notification-channel-error"]').text()).toContain('SMTP 服务器')

    const valid = mountModal({ form: validForm(), plugins })
    await valid.get('[data-testid="notification-channel-save"]').trigger('click')
    expect(valid.emitted('save')).toHaveLength(1)
  })

  it('shows server errors and emits close', async () => {
    const form = validForm()
    const wrapper = mountModal({ form, plugins, error: '配置校验失败' })
    expect(wrapper.get('[data-testid="notification-channel-error"]').text()).toContain('配置校验失败')

    await wrapper.get('[data-testid="notification-channel-cancel"]').trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(1)
  })
})
