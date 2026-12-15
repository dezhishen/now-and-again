import type { I18nKey } from '@/i18n'

export interface ScopeGroupAction {
  Id(): string
  Icon(): string
  LabelKey(): I18nKey
  IndicatorScope(): string
  Apply(current: string[]): string[]
}

const READ_SCOPES = ['family:read', 'floorplan:read', 'task:read', 'ics:read', 'user:read']
const WRITE_SCOPES = [
  'family:read', 'family:write',
  'floorplan:read', 'floorplan:write',
  'task:read', 'task:write',
  'ics:read', 'user:read',
]
const ALL_SCOPES = [
  'family:read', 'family:write', 'family:admin',
  'floorplan:read', 'floorplan:write',
  'task:read', 'task:write',
  'ics:read', 'user:read',
  'admin:read', 'admin:write',
]

function mergeUnique(current: string[], add: string[]): string[] {
  return [...new Set([...current, ...add])]
}

const registry = new Map<string, ScopeGroupAction>()

function registerScopeGroup(action: ScopeGroupAction) {
  if (registry.has(action.Id())) {
    throw new Error(`duplicate scope group: ${action.Id()}`)
  }
  registry.set(action.Id(), action)
}

registerScopeGroup({
  Id: () => 'read',
  Icon: () => '📖',
  LabelKey: () => 'apiKey.readonly',
  IndicatorScope: () => 'family:read',
  Apply: current => READ_SCOPES.every(s => current.includes(s))
    ? current.filter(s => !READ_SCOPES.includes(s))
    : mergeUnique(current, READ_SCOPES),
})

registerScopeGroup({
  Id: () => 'write',
  Icon: () => '✏️',
  LabelKey: () => 'apiKey.readwrite',
  IndicatorScope: () => 'family:write',
  Apply: current => WRITE_SCOPES.every(s => current.includes(s))
    ? current.filter(s => !WRITE_SCOPES.includes(s))
    : mergeUnique(current, WRITE_SCOPES),
})

registerScopeGroup({
  Id: () => 'admin',
  Icon: () => '🔧',
  LabelKey: () => 'apiKey.admin',
  IndicatorScope: () => 'admin:write',
  Apply: current => ALL_SCOPES.every(s => current.includes(s)) ? [] : [...ALL_SCOPES],
})

export function getScopeGroups(): ScopeGroupAction[] {
  return Array.from(registry.values())
}

export function getScopeGroupAction(id: string): ScopeGroupAction | undefined {
  return registry.get(id)
}
