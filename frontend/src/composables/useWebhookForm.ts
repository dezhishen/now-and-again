import type { Webhook, WebhookInput } from '@/types'
import type { I18nKey } from '@/i18n'

export const WEBHOOK_EVENTS = [
  'task.created',
  'task.updated',
  'task.deleted',
  'todo.created',
  'todo.completed',
  'todo.skipped',
  'todo.interrupted',
] as const

export const WEBHOOK_METHODS = ['POST', 'GET', 'PUT', 'PATCH', 'DELETE'] as const

export interface WebhookForm {
  name: string
  enabled: boolean
  url: string
  method: string
  headersText: string
  timeout_seconds: number
  events: string[]
  excluded_task_ids: string[]
}

export interface HeaderParseResult {
  headers: Record<string, string>
  error: string | null
}

export function createWebhookForm(): WebhookForm {
  return {
    name: '',
    enabled: true,
    url: '',
    method: 'POST',
    headersText: '',
    timeout_seconds: 10,
    events: [],
    excluded_task_ids: [],
  }
}

export function stringifyWebhookHeaders(headers?: Record<string, string> | null): string {
  if (!headers || Object.keys(headers).length === 0) return ''
  return JSON.stringify(headers, null, 2)
}

export function parseWebhookHeaders(text: string): HeaderParseResult {
  const trimmed = (text || '').trim()
  if (!trimmed) return { headers: {}, error: null }
  let parsed: unknown
  try {
    parsed = JSON.parse(trimmed)
  } catch {
    return { headers: {}, error: 'headers must be valid JSON' }
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    return { headers: {}, error: 'headers must be a JSON object' }
  }
  const headers: Record<string, string> = {}
  for (const [key, value] of Object.entries(parsed as Record<string, unknown>)) {
    const k = key.trim()
    if (!k) return { headers: {}, error: 'header name must not be empty' }
    if (typeof value !== 'string') {
      return { headers: {}, error: `header "${k}" must be a string` }
    }
    headers[k] = value
  }
  return { headers, error: null }
}

export function webhooksToForms(webhooks: Webhook[]): WebhookForm[] {
  return (webhooks || []).map((w) => ({
    name: w.name || '',
    enabled: w.enabled,
    url: w.url || '',
    method: w.method || 'POST',
    headersText: stringifyWebhookHeaders(w.headers),
    timeout_seconds: w.timeout_seconds || 10,
    events: [...(w.events || [])],
    excluded_task_ids: [...(w.excluded_task_ids || [])],
  }))
}

export function formToWebhookInput(form: WebhookForm): WebhookInput {
  const parsed = parseWebhookHeaders(form.headersText)
  return {
    name: form.name.trim(),
    enabled: form.enabled,
    url: form.url.trim(),
    method: (form.method || 'POST').toUpperCase(),
    headers: parsed.headers,
    timeout_seconds: Number(form.timeout_seconds),
    events: [...form.events],
    excluded_task_ids: [...form.excluded_task_ids],
  }
}

export function validateWebhookForm(form: WebhookForm): string | null {
  if ((form.name || '').trim().length > 128) return 'name is too long'
  const rawURL = (form.url || '').trim()
  if (!rawURL) return 'url is required'
  let parsedURL: URL
  try {
    parsedURL = new URL(rawURL)
  } catch {
    return 'url must be a valid http/https URL'
  }
  if (parsedURL.protocol !== 'http:' && parsedURL.protocol !== 'https:') {
    return 'url must be a valid http/https URL'
  }
  const method = (form.method || '').toUpperCase()
  if (!(WEBHOOK_METHODS as readonly string[]).includes(method)) {
    return 'method is invalid'
  }
  const timeout = Number(form.timeout_seconds)
  if (!Number.isInteger(timeout) || timeout < 1 || timeout > 300) {
    return 'timeout_seconds must be an integer between 1 and 300'
  }
  const headerResult = parseWebhookHeaders(form.headersText)
  if (headerResult.error) return headerResult.error
  for (const event of form.events || []) {
    if (event !== '*' && !(WEBHOOK_EVENTS as readonly string[]).includes(event)) {
      return `unknown event: ${event}`
    }
  }
  return null
}

export function validateWebhookForms(forms: WebhookForm[]): string | null {
  for (let i = 0; i < forms.length; i++) {
    const err = validateWebhookForm(forms[i])
    if (err) return `webhook[${i}]: ${err}`
  }
  return null
}

/** Map a raw Webhook validation message to an i18n key, when known. */
export function webhookValidationErrorKey(message: string | null | undefined): I18nKey | null {
  if (!message) return null
  const raw = message.replace(/^webhook\[\d+\]:\s*/, '')
  switch (raw) {
    case 'url is required': return 'webhook.errorUrlRequired'
    case 'url must be a valid http/https URL': return 'webhook.errorUrlInvalid'
    case 'method is invalid': return 'webhook.errorMethodInvalid'
    case 'timeout_seconds must be an integer between 1 and 300': return 'webhook.errorTimeout'
    case 'name is too long': return 'webhook.errorNameTooLong'
    case 'headers must be valid JSON':
    case 'headers must be a JSON object':
      return 'webhook.errorHeaders'
    default:
      if (raw.startsWith('header ')) return 'webhook.errorHeaders'
      if (raw.startsWith('unknown event')) return 'webhook.errorEvents'
      return null
  }
}
