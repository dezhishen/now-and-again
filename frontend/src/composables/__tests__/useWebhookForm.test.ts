import { describe, expect, it } from 'vitest'
import {
  WEBHOOK_EVENTS,
  WEBHOOK_METHODS,
  createWebhookForm,
  formToWebhookInput,
  parseWebhookHeaders,
  stringifyWebhookHeaders,
  validateWebhookForm,
  validateWebhookForms,
  webhooksToForms,
} from '@/composables/useWebhookForm'
import type { Webhook } from '@/types'

const apiWebhook: Webhook = {
  id: 'w1',
  family_id: 'f1',
  task_id: null,
  name: 'notify',
  enabled: true,
  url: 'https://example.com/hook',
  method: 'POST',
  headers: { Authorization: 'Bearer token', 'X-Trace': '1' },
  timeout_seconds: 15,
  events: ['todo.created', 'todo.completed'],
  excluded_task_ids: ['task-1'],
}

describe('useWebhookForm', () => {
  it('creates sensible defaults', () => {
    const form = createWebhookForm()
    expect(form).toEqual({
      name: '',
      enabled: true,
      url: '',
      method: 'POST',
      headersText: '',
      timeout_seconds: 10,
      events: [],
      excluded_task_ids: [],
    })
    expect(WEBHOOK_EVENTS).toContain('task.created')
    expect(WEBHOOK_EVENTS).toContain('todo.completed')
    expect(WEBHOOK_METHODS).toContain('POST')
    expect(WEBHOOK_METHODS).toContain('DELETE')
  })

  it('converts API webhooks to editable forms', () => {
    const [form] = webhooksToForms([apiWebhook])
    expect(form.name).toBe('notify')
    expect(form.enabled).toBe(true)
    expect(form.url).toBe('https://example.com/hook')
    expect(form.method).toBe('POST')
    expect(form.timeout_seconds).toBe(15)
    expect(form.events).toEqual(['todo.created', 'todo.completed'])
    expect(form.excluded_task_ids).toEqual(['task-1'])
    expect(JSON.parse(form.headersText)).toEqual({ Authorization: 'Bearer token', 'X-Trace': '1' })
  })

  it('converts forms back to API input without server-owned fields', () => {
    const [form] = webhooksToForms([apiWebhook])
    const input = formToWebhookInput(form)
    expect(input).toEqual({
      name: 'notify',
      enabled: true,
      url: 'https://example.com/hook',
      method: 'POST',
      headers: { Authorization: 'Bearer token', 'X-Trace': '1' },
      timeout_seconds: 15,
      events: ['todo.created', 'todo.completed'],
      excluded_task_ids: ['task-1'],
    })
    expect('id' in input).toBe(false)
    expect('task_id' in input).toBe(false)
  })

  it('parses headers JSON strictly', () => {
    expect(parseWebhookHeaders('')).toEqual({ headers: {}, error: null })
    expect(parseWebhookHeaders('{"X-Test":"yes"}')).toEqual({ headers: { 'X-Test': 'yes' }, error: null })
    expect(parseWebhookHeaders('not json').error).toBeTruthy()
    expect(parseWebhookHeaders('["x"]').error).toBeTruthy()
    expect(parseWebhookHeaders('{"X-Test":1}').error).toBeTruthy()
    expect(parseWebhookHeaders('{"": "blank-key"}').error).toBeTruthy()
  })

  it('serializes headers deterministically', () => {
    expect(stringifyWebhookHeaders(undefined)).toBe('')
    expect(stringifyWebhookHeaders({})).toBe('')
    expect(JSON.parse(stringifyWebhookHeaders({ 'X-Test': 'yes' }))).toEqual({ 'X-Test': 'yes' })
  })

  it('validates a single webhook form', () => {
    const valid = { ...createWebhookForm(), url: 'https://example.com/hook' }
    expect(validateWebhookForm(valid)).toBeNull()

    expect(validateWebhookForm({ ...valid, url: '' })).toBeTruthy()
    expect(validateWebhookForm({ ...valid, url: 'ftp://example.com' })).toBeTruthy()
    expect(validateWebhookForm({ ...valid, method: 'TRACE' })).toBeTruthy()
    expect(validateWebhookForm({ ...valid, timeout_seconds: 0 })).toBeTruthy()
    expect(validateWebhookForm({ ...valid, timeout_seconds: 301 })).toBeTruthy()
    expect(validateWebhookForm({ ...valid, headersText: '{bad' })).toBeTruthy()
    expect(validateWebhookForm({ ...valid, events: ['todo.exploded'] })).toBeTruthy()
    expect(validateWebhookForm({ ...valid, name: 'x'.repeat(129) })).toBeTruthy()
  })

  it('validates the whole list', () => {
    const valid = { ...createWebhookForm(), url: 'https://example.com/hook' }
    expect(validateWebhookForms([valid])).toBeNull()
    expect(validateWebhookForms([valid, { ...valid, url: 'bad' }])).toBeTruthy()
  })
})
