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

import { defineComponent, ref } from 'vue'
import { mount } from '@vue/test-utils'
import i18n from '@/i18n'
import WebhookListEditor from '@/components/WebhookListEditor.vue'
import type { WebhookForm } from '@/composables/useWebhookForm'

const sampleForm: WebhookForm = {
  name: 'notify',
  enabled: true,
  url: 'https://example.com/hook',
  method: 'POST',
  headersText: '{"X-Trace":"1"}',
  timeout_seconds: 10,
  events: ['todo.created'],
  excluded_task_ids: ['t1'],
}

function mountEditor(initial: WebhookForm[] = [], opts: { showExcluded?: boolean; tasks?: { id: string; name: string }[] } = {}) {
  const state = ref<WebhookForm[]>(initial)
  const TestHost = defineComponent({
    components: { WebhookListEditor },
    setup() {
      return { value: state, showExcluded: !!opts.showExcluded, tasks: opts.tasks || [] }
    },
    template: `
      <WebhookListEditor
        v-model="value"
        :show-excluded="showExcluded"
        :tasks="tasks"
      />
    `,
  })
  const wrapper = mount(TestHost, { global: { plugins: [i18n] } })
  return { wrapper, state }
}

describe('WebhookListEditor', () => {
  it('shows an empty list and opens an inline detail view when adding', async () => {
    const { wrapper, state } = mountEditor()
    expect(wrapper.text()).toContain('暂无 Webhook')

    await wrapper.get('[data-testid="webhook-add"]').trigger('click')
    expect(state.value).toHaveLength(1)
    expect(wrapper.find('[data-testid="webhook-detail"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('添加 Webhook')

    await wrapper.get('[data-testid="webhook-url"]').setValue('https://example.com/hook')
    expect(state.value[0].url).toBe('https://example.com/hook')

    await wrapper.get('[data-testid="webhook-detail-done"]').trigger('click')
    expect(wrapper.find('[data-testid="webhook-detail"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="webhook-item-0"]').text()).toContain('https://example.com/hook')
  })

  it('validates before leaving detail and allows cancelling a new item', async () => {
    const { wrapper, state } = mountEditor()
    await wrapper.get('[data-testid="webhook-add"]').trigger('click')
    await wrapper.get('[data-testid="webhook-detail-done"]').trigger('click')
    expect(wrapper.get('[data-testid="webhook-detail-error"]').text()).toBeTruthy()
    expect(wrapper.find('[data-testid="webhook-detail"]').exists()).toBe(true)

    await wrapper.get('[data-testid="webhook-detail-cancel"]').trigger('click')
    expect(state.value).toHaveLength(0)
    expect(wrapper.find('[data-testid="webhook-detail"]').exists()).toBe(false)
  })

  it('edits an item inline and restores the snapshot on cancel', async () => {
    const { wrapper, state } = mountEditor([{ ...sampleForm }], {
      showExcluded: true,
      tasks: [{ id: 't1', name: 'Task 1' }, { id: 't2', name: 'Task 2' }],
    })
    expect(wrapper.get('[data-testid="webhook-item-0"]').text()).toContain('notify')
    expect(wrapper.get('[data-testid="webhook-item-0"]').text()).toContain('https://example.com/hook')

    await wrapper.get('[data-testid="webhook-edit"]').trigger('click')
    expect(wrapper.find('[data-testid="webhook-detail"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('编辑 Webhook')

    await wrapper.get('[data-testid="webhook-event-todo.completed"]').trigger('change')
    expect(state.value[0].events).toEqual(['todo.created', 'todo.completed'])
    await wrapper.get('[data-testid="webhook-excluded-t2"]').trigger('change')
    expect(state.value[0].excluded_task_ids).toEqual(['t1', 't2'])

    await wrapper.get('[data-testid="webhook-detail-cancel"]').trigger('click')
    expect(state.value[0].events).toEqual(['todo.created'])
    expect(state.value[0].excluded_task_ids).toEqual(['t1'])
    expect(wrapper.find('[data-testid="webhook-detail"]').exists()).toBe(false)
  })

  it('removes items from the list', async () => {
    const { wrapper, state } = mountEditor([{ ...sampleForm }])
    await wrapper.get('[data-testid="webhook-remove"]').trigger('click')
    expect(state.value).toEqual([])
    expect(wrapper.text()).toContain('暂无 Webhook')
  })
})
