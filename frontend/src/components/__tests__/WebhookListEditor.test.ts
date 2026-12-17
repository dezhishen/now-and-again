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
import WebhookListEditor from '@/components/WebhookListEditor.vue'
import { createWebhookForm } from '@/composables/useWebhookForm'

function mountEditor(props: Record<string, unknown>) {
  return mount(WebhookListEditor, {
    props: props as any,
    global: { plugins: [i18n] },
  })
}

describe('WebhookListEditor', () => {
  it('adds and removes webhook items', async () => {
    const wrapper = mountEditor({ modelValue: [] })
    await wrapper.get('[data-testid="webhook-add"]').trigger('click')
    const added = wrapper.emitted('update:modelValue')?.[0]?.[0] as any[]
    expect(added).toHaveLength(1)
    expect(added[0]).toEqual(createWebhookForm())

    const editWrapper = mountEditor({ modelValue: [{ ...createWebhookForm(), url: 'https://example.com' }] })
    await editWrapper.get('[data-testid="webhook-remove"]').trigger('click')
    expect(editWrapper.emitted('update:modelValue')?.[0]?.[0]).toEqual([])
  })

  it('updates url and toggles events', async () => {
    const form = { ...createWebhookForm() }
    const wrapper = mountEditor({ modelValue: [form] })
    await wrapper.get('[data-testid="webhook-url"]').setValue('https://example.com/hook')
    const afterUrl = wrapper.emitted('update:modelValue')?.[0]?.[0] as any[]
    expect(afterUrl[0].url).toBe('https://example.com/hook')

    const eventWrapper = mountEditor({ modelValue: [form] })
    await eventWrapper.get('[data-testid="webhook-event-todo.created"]').trigger('change')
    const afterEvent = eventWrapper.emitted('update:modelValue')?.[0]?.[0] as any[]
    expect(afterEvent[0].events).toEqual(['todo.created'])
  })

  it('shows task blacklist when enabled', async () => {
    const form = { ...createWebhookForm(), excluded_task_ids: ['t1'] }
    const wrapper = mountEditor({
      modelValue: [form],
      showExcluded: true,
      tasks: [{ id: 't1', name: 'Task 1' }, { id: 't2', name: 'Task 2' }],
    })
    const checkbox = wrapper.get('[data-testid="webhook-excluded-t2"]')
    expect((checkbox.element as HTMLInputElement).checked).toBe(false)
    await checkbox.trigger('change')
    const updated = wrapper.emitted('update:modelValue')?.[0]?.[0] as any[]
    expect(updated[0].excluded_task_ids).toEqual(['t1', 't2'])
  })
})
