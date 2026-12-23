import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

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
import { nextTick } from 'vue'
import i18n from '@/i18n'
import NotificationEventSettingsModal from '@/components/NotificationEventSettingsModal.vue'
import type { NotificationEventCatalog } from '@/types'

const catalog: NotificationEventCatalog = {
  definitions: [
    { event: 'chain_next_todo', options: [], defaults: {} },
  ],
  settings: [
    { event: 'chain_next_todo', enabled: true, channel_ids: [], options: {} },
  ],
}

function mountModal() {
  return mount(NotificationEventSettingsModal, {
    props: {
      moduleId: 'chain',
      events: ['chain_next_todo'],
      titleKey: 'settingsPage.chainNotificationTitle',
      hintKey: 'settingsPage.chainNotificationHint',
    },
    global: {
      plugins: [i18n],
      directives: { esc: () => {} },
    },
  })
}

beforeEach(() => {
  vi.clearAllMocks()
  document.body.innerHTML = ''
  apiMock.get.mockImplementation((path: string) => {
    if (path === '/users/me/notification-channels') return Promise.resolve([])
    if (path === '/users/me/notification-event-settings') return Promise.resolve(catalog)
    return Promise.resolve([])
  })
  apiMock.put.mockImplementation((_path: string, input: any) => Promise.resolve(input))
})

afterEach(() => {
  document.body.innerHTML = ''
})

describe('NotificationEventSettingsModal', () => {
  it('stays hidden until opened, then renders only the module event settings', async () => {
    const wrapper = mountModal()
    await flushPromises()

    expect(document.body.querySelector('[data-testid="notification-settings-modal-chain"]')).toBeNull()
    expect(apiMock.get).not.toHaveBeenCalled()

    ;(wrapper.vm as any).open()
    await flushPromises()

    const modal = document.body.querySelector('[data-testid="notification-settings-modal-chain"]')
    expect(modal).not.toBeNull()
    expect(modal?.textContent).toContain('任务链下一步通知')
    expect(modal?.querySelector('[data-testid="notification-event-settings-chain"]')).not.toBeNull()
    expect(modal?.querySelector('[data-testid="notification-event-chain_next_todo"]')).not.toBeNull()
    expect(modal?.querySelector('[data-testid="notification-event-todo_due_soon"]')).toBeNull()
    expect(apiMock.get).toHaveBeenCalledWith('/users/me/notification-channels')
    expect(apiMock.get).toHaveBeenCalledWith('/users/me/notification-event-settings')

    wrapper.unmount()
  })

  it('closes through the header close button and exposed close method', async () => {
    const wrapper = mountModal()
    ;(wrapper.vm as any).open()
    await flushPromises()

    const closeButton = document.body.querySelector(
      '[data-testid="notification-settings-close-chain"]',
    ) as HTMLButtonElement | null
    expect(closeButton).not.toBeNull()
    closeButton?.click()
    await nextTick()

    expect(document.body.querySelector('[data-testid="notification-settings-modal-chain"]')).toBeNull()

    ;(wrapper.vm as any).open()
    await flushPromises()
    expect(document.body.querySelector('[data-testid="notification-settings-modal-chain"]')).not.toBeNull()
    ;(wrapper.vm as any).close()
    await nextTick()
    expect(document.body.querySelector('[data-testid="notification-settings-modal-chain"]')).toBeNull()

    wrapper.unmount()
  })
})
