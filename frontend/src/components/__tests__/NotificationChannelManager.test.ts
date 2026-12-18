import { beforeEach, describe, expect, it, vi } from 'vitest'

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

const apiMock = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  put: vi.fn(),
  delete: vi.fn(),
}))

vi.mock('@/api/client', () => ({ api: apiMock }))

import { flushPromises, mount } from '@vue/test-utils'
import i18n from '@/i18n'
import NotificationChannelManager from '@/components/NotificationChannelManager.vue'
import type { NotificationChannel, NotificationChannelPlugin } from '@/types'

const plugins: NotificationChannelPlugin[] = [
  {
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
  },
]

const channels: NotificationChannel[] = [
  {
    id: 'c1',
    user_id: 'u1',
    name: 'personal-email',
    channel: 'email',
    enabled: true,
    config: {
      smtp_host: 'smtp.example.com',
      smtp_port: 587,
      from: 'sender@example.com',
      to: 'receiver@example.com',
      password: 'secret',
    },
    sort_order: 0,
  },
]

function mountManager() {
  return mount(NotificationChannelManager, {
    global: {
      plugins: [i18n],
      stubs: { Teleport: true },
      directives: { esc: () => {} },
    },
  })
}

beforeEach(() => {
  vi.clearAllMocks()
  apiMock.get.mockImplementation((path: string) => {
    if (path === '/notification-channel-plugins') return Promise.resolve(plugins)
    if (path === '/users/me/notification-channels') return Promise.resolve(channels)
    return Promise.resolve([])
  })
  apiMock.post.mockResolvedValue({ success: true })
  apiMock.put.mockResolvedValue({})
  apiMock.delete.mockResolvedValue({})
})

describe('NotificationChannelManager', () => {
  it('loads plugins and channels and renders channel summary', async () => {
    const wrapper = mountManager()
    await flushPromises()
    expect(apiMock.get).toHaveBeenCalledWith('/notification-channel-plugins')
    expect(apiMock.get).toHaveBeenCalledWith('/users/me/notification-channels')
    expect(wrapper.text()).toContain('personal-email')
    expect(wrapper.text()).toContain('邮件')
    expect(wrapper.text()).toContain('SMTP 服务器: smtp.example.com')
    expect(wrapper.text()).not.toContain('secret')
    expect(wrapper.findAll('[data-testid="notification-channel-item"]')).toHaveLength(1)
  })

  it('sends a test request for a channel', async () => {
    apiMock.post.mockResolvedValue({ success: true, channel_id: 'c1' })
    const wrapper = mountManager()
    await flushPromises()
    await wrapper.get('[data-testid="notification-channel-test"]').trigger('click')
    await flushPromises()
    expect(apiMock.post).toHaveBeenCalledWith('/users/me/notification-channels/c1/test', {})
  })

  it('creates a channel from the dynamic schema modal', async () => {
    apiMock.post.mockResolvedValue({ ...channels[0], id: 'c2' })
    const wrapper = mountManager()
    await flushPromises()
    await wrapper.get('[data-testid="notification-channel-add"]').trigger('click')
    expect(wrapper.find('[data-testid="notification-channel-modal"]').exists()).toBe(true)

    await wrapper.get('[data-testid="notification-channel-name"]').setValue('secondary-email')
    await wrapper.get('[data-testid="notification-config-smtp_host"]').setValue('smtp.example.com')
    await wrapper.get('[data-testid="notification-config-from"]').setValue('sender@example.com')
    await wrapper.get('[data-testid="notification-config-to"]').setValue('receiver@example.com')
    await wrapper.get('[data-testid="notification-channel-save"]').trigger('click')
    await flushPromises()

    expect(apiMock.post).toHaveBeenCalledWith('/users/me/notification-channels', expect.objectContaining({
      name: 'secondary-email',
      channel: 'email',
      enabled: true,
      config: expect.objectContaining({
        smtp_host: 'smtp.example.com',
        smtp_port: 587,
        username: '',
        password: '',
        from: 'sender@example.com',
        to: 'receiver@example.com',
      }),
    }))
  })
})
