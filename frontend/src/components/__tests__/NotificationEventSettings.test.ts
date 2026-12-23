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
import NotificationEventSettings from '@/components/NotificationEventSettings.vue'
import type {
  NotificationChannel,
  NotificationEventCatalog,
  NotificationEventKey,
  NotificationEventSetting,
} from '@/types'

const channels: NotificationChannel[] = [
  { id: 'c1', user_id: 'u1', name: 'personal-email', channel: 'email', enabled: true, config: {}, sort_order: 0 },
  { id: 'c2', user_id: 'u1', name: 'work-webhook', channel: 'webhook', enabled: true, config: {}, sort_order: 1 },
  { id: 'c3', user_id: 'u1', name: 'disabled-email', channel: 'email', enabled: false, config: {}, sort_order: 2 },
]

const eventKeys: NotificationEventKey[] = [
  'family_join_request',
  'family_join_result',
  'group_join_request',
  'group_join_result',
  'chain_next_todo',
  'todo_due_soon',
  'todo_overdue',
  'daily_digest',
]

const catalog: NotificationEventCatalog = {
  definitions: [
    { event: 'family_join_request', options: [], defaults: {} },
    { event: 'family_join_result', options: [], defaults: {} },
    { event: 'group_join_request', options: [], defaults: {} },
    { event: 'group_join_result', options: [], defaults: {} },
    { event: 'chain_next_todo', options: [], defaults: {} },
    {
      event: 'todo_due_soon',
      options: [{
        key: 'lead_minutes', label: '临期提前时间（分钟）', type: 'number',
        default: '1440', min: '1', max: '10080', step: '1',
      }],
      defaults: { lead_minutes: 1440 },
    },
    {
      event: 'todo_overdue',
      options: [
        {
          key: 'repeat_interval_minutes', label: '重复提醒间隔（分钟）', type: 'number',
          default: '0', min: '0', max: '10080', step: '1',
        },
        {
          key: 'max_repeats', label: '最多重复次数', type: 'number',
          default: '3', min: '0', max: '100', step: '1',
        },
      ],
      defaults: { repeat_interval_minutes: 0, max_repeats: 3 },
    },
    {
      event: 'daily_digest',
      options: [
        { key: 'send_times', label: '每日发送时间', type: 'text', default: '09:00', placeholder: '09:00, 18:30' },
        { key: 'include_overdue', label: '包含已逾期待办', type: 'checkbox', default: 'true' },
        { key: 'include_undated', label: '包含无截止时间待办', type: 'checkbox', default: 'true' },
        { key: 'max_items', label: '摘要最多条目数', type: 'number', default: '10', min: '1', max: '100', step: '1' },
      ],
      defaults: { send_times: '09:00', include_overdue: true, include_undated: true, max_items: 10 },
    },
  ],
  settings: eventKeys.map((event) => ({ event, enabled: true, channel_ids: ['c1'], options: {} })),
}
catalog.settings = catalog.settings.map((item) => {
  if (item.event === 'todo_due_soon') return { ...item, options: { lead_minutes: 60 } }
  if (item.event === 'todo_overdue') return { ...item, options: { repeat_interval_minutes: 30, max_repeats: 4 } }
  if (item.event === 'daily_digest') {
    return {
      ...item,
      enabled: false,
      channel_ids: ['c1', 'deleted-channel'],
      quiet_hours: { enabled: true, start: '23:00', end: '07:00', timezone: 'Asia/Shanghai' },
      options: { send_times: '08:30, 18:00', include_overdue: false, include_undated: true, max_items: 5 },
    }
  }
  return item
})

function mountSection(events: NotificationEventKey[], moduleId = 'todo') {
  return mount(NotificationEventSettings, {
    props: { moduleId, events },
    global: { plugins: [i18n] },
  })
}

beforeEach(() => {
  vi.clearAllMocks()
  apiMock.get.mockImplementation((path: string) => {
    if (path === '/users/me/notification-channels') return Promise.resolve(channels)
    if (path === '/users/me/notification-event-settings') return Promise.resolve(catalog)
    return Promise.resolve([])
  })
  apiMock.put.mockImplementation((_path: string, input: NotificationEventSetting[]) => Promise.resolve(input))
})

describe('NotificationEventSettings', () => {
  it('renders only events for its module with channels, quiet override and dynamic options', async () => {
    const wrapper = mountSection(['todo_due_soon', 'todo_overdue', 'daily_digest'])
    await flushPromises()

    expect(wrapper.find('[data-testid="notification-event-settings-todo"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="notification-event-todo_due_soon"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="notification-event-todo_overdue"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="notification-event-daily_digest"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="notification-event-family_join_request"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="notification-event-chain_next_todo"]').exists()).toBe(false)

    expect((wrapper.get('[data-testid="notification-event-option-todo_due_soon-lead_minutes"]').element as HTMLInputElement).value).toBe('60')
    expect((wrapper.get('[data-testid="notification-event-option-todo_overdue-repeat_interval_minutes"]').element as HTMLInputElement).value).toBe('30')
    expect((wrapper.get('[data-testid="notification-event-option-todo_overdue-max_repeats"]').element as HTMLInputElement).value).toBe('4')

    expect((wrapper.get('[data-testid="notification-setting-event-daily_digest"]').element as HTMLInputElement).checked).toBe(false)
    expect((wrapper.get('[data-testid="notification-event-channel-daily_digest-c1"]').element as HTMLInputElement).checked).toBe(true)
    expect((wrapper.get('[data-testid="notification-event-channel-daily_digest-c2"]').element as HTMLInputElement).checked).toBe(false)
    expect((wrapper.get('[data-testid="notification-event-quiet-override-daily_digest"]').element as HTMLInputElement).checked).toBe(true)
    expect((wrapper.get('[data-testid="notification-event-quiet-start-daily_digest"]').element as HTMLInputElement).value).toBe('23:00')
    expect((wrapper.get('[data-testid="notification-event-option-daily_digest-send_times"]').element as HTMLInputElement).value).toBe('08:30, 18:00')
    expect((wrapper.get('[data-testid="notification-event-option-daily_digest-include_overdue"]').element as HTMLInputElement).checked).toBe(false)
    expect((wrapper.get('[data-testid="notification-event-option-daily_digest-include_undated"]').element as HTMLInputElement).checked).toBe(true)
    expect((wrapper.get('[data-testid="notification-event-option-daily_digest-max_items"]').element as HTMLInputElement).value).toBe('5')
  })

  it('saves only this module events and preserves independent channels, quiet override and options', async () => {
    const wrapper = mountSection(['todo_due_soon', 'todo_overdue', 'daily_digest'])
    await flushPromises()

    await wrapper.get('[data-testid="notification-event-todo_due_soon"] [data-testid="notification-event-channel-todo_due_soon-c2"]').setValue(true)
    await wrapper.get('[data-testid="notification-setting-event-todo_due_soon"]').setValue(false)
    await wrapper.get('[data-testid="notification-event-quiet-override-todo_due_soon"]').setValue(true)
    await wrapper.get('[data-testid="notification-event-quiet-enabled-todo_due_soon"]').setValue(true)
    await wrapper.get('[data-testid="notification-event-quiet-start-todo_due_soon"]').setValue('22:15')
    await wrapper.get('[data-testid="notification-event-quiet-end-todo_due_soon"]').setValue('06:45')
    await wrapper.get('[data-testid="notification-event-quiet-timezone-todo_due_soon"]').setValue('UTC')
    await wrapper.get('[data-testid="notification-event-option-todo_due_soon-lead_minutes"]').setValue('45')

    await wrapper.get('[data-testid="notification-event-quiet-override-daily_digest"]').setValue(false)
    await wrapper.get('[data-testid="notification-event-option-daily_digest-send_times"]').setValue('07:30, 19:00')
    await wrapper.get('[data-testid="notification-event-option-daily_digest-include_overdue"]').setValue(true)
    await wrapper.get('[data-testid="notification-event-option-daily_digest-max_items"]').setValue('20')
    await wrapper.get('[data-testid="notification-event-option-todo_overdue-repeat_interval_minutes"]').setValue('90')
    await wrapper.get('[data-testid="notification-event-option-todo_overdue-max_repeats"]').setValue('6')

    await wrapper.get('[data-testid="notification-event-settings-save-todo"]').trigger('click')
    await flushPromises()

    expect(apiMock.put).toHaveBeenCalledTimes(1)
    expect(apiMock.put.mock.calls[0][0]).toBe('/users/me/notification-event-settings')
    const payload = apiMock.put.mock.calls[0][1] as any[]
    expect(payload).toHaveLength(3)
    const byEvent = new Map<string, any>(payload.map((item: any) => [item.event, item]))
    expect(byEvent.has('family_join_request')).toBe(false)
    expect(byEvent.get('todo_due_soon')).toEqual({
      event: 'todo_due_soon',
      enabled: false,
      channel_ids: ['c1', 'c2'],
      quiet_hours: { enabled: true, start: '22:15', end: '06:45', timezone: 'UTC' },
      options: { lead_minutes: 45 },
    })
    expect(byEvent.get('todo_overdue')).toEqual({
      event: 'todo_overdue',
      enabled: true,
      channel_ids: ['c1'],
      options: { repeat_interval_minutes: 90, max_repeats: 6 },
    })
    expect(byEvent.get('daily_digest')).toEqual({
      event: 'daily_digest',
      enabled: false,
      channel_ids: ['c1'],
      options: { send_times: '07:30, 19:00', include_overdue: true, include_undated: true, max_items: 20 },
    })
    expect(byEvent.get('daily_digest')).not.toHaveProperty('quiet_hours')
  })
})
