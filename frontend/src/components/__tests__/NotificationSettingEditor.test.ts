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
  put: vi.fn(),
}))

vi.mock('@/api/client', () => ({ api: apiMock }))

import { flushPromises, mount } from '@vue/test-utils'
import i18n from '@/i18n'
import NotificationSettingEditor from '@/components/NotificationSettingEditor.vue'
import type { NotificationChannel, NotificationSetting } from '@/types'

const channels: NotificationChannel[] = [
  { id: 'c1', user_id: 'u1', name: 'personal-email', channel: 'email', enabled: true, config: {}, sort_order: 0 },
  { id: 'c2', user_id: 'u1', name: 'disabled-email', channel: 'email', enabled: false, config: {}, sort_order: 1 },
]

const setting: NotificationSetting = {
  id: 's1',
  user_id: 'u1',
  enabled: true,
  channel_ids: ['c1'],
  quiet_hours: { enabled: true, start: '22:00', end: '08:00', timezone: 'Asia/Shanghai' },
}

function mountEditor() {
  return mount(NotificationSettingEditor, {
    global: { plugins: [i18n] },
  })
}

beforeEach(() => {
  vi.clearAllMocks()
  apiMock.get.mockImplementation((path: string) => {
    if (path === '/users/me/notification-channels') return Promise.resolve(channels)
    if (path === '/users/me/notification-settings') return Promise.resolve(setting)
    return Promise.resolve([])
  })
  apiMock.put.mockImplementation((_path: string, input: any) => Promise.resolve({ id: 's1', user_id: 'u1', ...input }))
})

describe('NotificationSettingEditor', () => {
  it('loads personal setting and enabled channels only', async () => {
    const wrapper = mountEditor()
    await flushPromises()
    expect(apiMock.get).toHaveBeenCalledWith('/users/me/notification-channels')
    expect(apiMock.get).toHaveBeenCalledWith('/users/me/notification-settings')
    expect((wrapper.get('[data-testid="notification-setting-enabled"]').element as HTMLInputElement).checked).toBe(true)
    expect(wrapper.find('[data-testid="notification-setting-channel-c1"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="notification-setting-channel-c2"]').exists()).toBe(false)
    expect((wrapper.get('[data-testid="notification-setting-quiet-enabled"]').element as HTMLInputElement).checked).toBe(true)
    expect((wrapper.get('[data-testid="notification-setting-quiet-start"]').element as HTMLInputElement).value).toBe('22:00')
    expect((wrapper.get('[data-testid="notification-setting-quiet-timezone"]').element as HTMLInputElement).value).toBe('Asia/Shanghai')
  })

  it('saves enabled channels and quiet hours to the personal endpoint', async () => {
    const wrapper = mountEditor()
    await flushPromises()
    await wrapper.get('[data-testid="notification-setting-channel-c1"] input').setValue(false)
    await wrapper.get('[data-testid="notification-setting-quiet-start"]').setValue('23:00')
    await wrapper.get('[data-testid="notification-setting-quiet-end"]').setValue('07:00')
    await wrapper.get('[data-testid="notification-setting-quiet-timezone"]').setValue('UTC')
    await wrapper.get('[data-testid="notification-setting-save"]').trigger('click')
    await flushPromises()

    expect(apiMock.put).toHaveBeenCalledWith('/users/me/notification-settings', {
      enabled: true,
      channel_ids: [],
      quiet_hours: { enabled: true, start: '23:00', end: '07:00', timezone: 'UTC' },
    })
  })
})
