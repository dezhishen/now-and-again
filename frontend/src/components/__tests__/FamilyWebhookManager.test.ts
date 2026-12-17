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
import FamilyWebhookManager from '@/components/FamilyWebhookManager.vue'
import type { Task, Webhook } from '@/types'

const existingWebhook: Webhook = {
  id: 'w1',
  family_id: 'f1',
  name: 'family-hook',
  enabled: true,
  url: 'https://example.com/hook',
  method: 'POST',
  headers: { Authorization: 'Bearer token' },
  timeout_seconds: 10,
  events: ['todo.created'],
  excluded_task_ids: ['t1'],
}

const tasks: Task[] = [
  { id: 't1', name: 'Task 1' } as Task,
]

function mountManager() {
  return mount(FamilyWebhookManager, {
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
    if (path === '/family-webhooks') return Promise.resolve([existingWebhook])
    if (path === '/tasks') return Promise.resolve(tasks)
    return Promise.resolve([])
  })
  apiMock.put.mockResolvedValue([existingWebhook])
})

describe('FamilyWebhookManager', () => {
  it('loads and renders webhook summary', async () => {
    const wrapper = mountManager()
    await flushPromises()
    expect(apiMock.get).toHaveBeenCalledWith('/family-webhooks')
    expect(apiMock.get).toHaveBeenCalledWith('/tasks')
    expect(wrapper.text()).toContain('family-hook')
    expect(wrapper.text()).toContain('https://example.com/hook')
    expect(wrapper.text()).toContain('待办生成')
    expect(wrapper.text()).toContain('已排除 1 个任务')
    expect(wrapper.findAll('[data-testid="webhook-item"]')).toHaveLength(1)
  })

  it('creates a webhook through the modal and replaces the family list', async () => {
    apiMock.put.mockImplementation((_path: string, body: { webhooks: any[] }) => {
      return Promise.resolve(body.webhooks.map((item, idx) => ({ ...item, id: `w${idx + 1}`, family_id: 'f1' })))
    })
    const wrapper = mountManager()
    await flushPromises()
    await wrapper.get('[data-testid="webhook-add"]').trigger('click')
    expect(wrapper.find('[data-testid="webhook-modal"]').exists()).toBe(true)

    await wrapper.get('[data-testid="webhook-name"]').setValue('new-hook')
    await wrapper.get('[data-testid="webhook-url"]').setValue('https://example.com/new')
    await wrapper.get('[data-testid="webhook-event-todo.completed"]').trigger('change')
    await wrapper.get('[data-testid="webhook-excluded-t1"]').trigger('change')
    await wrapper.get('[data-testid="webhook-save"]').trigger('click')
    await flushPromises()

    expect(apiMock.put).toHaveBeenCalledWith('/family-webhooks', {
      webhooks: [
        {
          name: 'family-hook',
          enabled: true,
          url: 'https://example.com/hook',
          method: 'POST',
          headers: { Authorization: 'Bearer token' },
          timeout_seconds: 10,
          events: ['todo.created'],
          excluded_task_ids: ['t1'],
        },
        {
          name: 'new-hook',
          enabled: true,
          url: 'https://example.com/new',
          method: 'POST',
          headers: {},
          timeout_seconds: 10,
          events: ['todo.completed'],
          excluded_task_ids: ['t1'],
        },
      ],
    })
  })
})
