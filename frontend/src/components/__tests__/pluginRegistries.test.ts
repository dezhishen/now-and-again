import { describe, it, expect, vi } from 'vitest'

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

import { initTaskKinds } from '@/components/tasks/init'
import { initLocationKinds } from '@/components/locations/init'
import { getTaskKinds, getDefaultTaskKind, getTaskKindColor } from '@/composables/useTaskKinds'
import { getLocationKinds } from '@/composables/useLocationKinds'
import { getScheduleTypes } from '@/components/schedule/registry'
import { getParamTypes } from '@/components/taskTemplate/paramRegistry'
import { getIcsAuthTypes } from '@/views/family/icsAuthRegistry'

describe('auto-discovered plugin registries', () => {
  it('loads task kinds from plugin modules', () => {
    initTaskKinds()
    expect(getTaskKinds().map(k => k.kind)).toEqual(['simple', 'inspection', 'chain'])
    expect(getDefaultTaskKind()).toBe('simple')
  })

  it('loads calendar colors from task kind plugins', () => {
    initTaskKinds()
    expect(getTaskKindColor('simple')).toBe('bg-blue-500')
    expect(getTaskKindColor('inspection')).toBe('bg-amber-500')
    expect(getTaskKindColor('chain')).toBe('bg-purple-500')
  })

  it('loads location kinds from plugin modules', () => {
    initLocationKinds()
    expect(getLocationKinds().map(k => k.kind)).toContain('indoor')
  })

  it('loads schedule types ordered by plugin order', () => {
    expect(getScheduleTypes().map(t => t.value)).toEqual([
      'once', 'daily', 'weekly', 'monthly', 'yearly', 'interval',
    ])
  })

  it('loads template parameter types from plugin modules', () => {
    const types = getParamTypes().map(t => t.type)
    expect(types).toContain('string')
    expect(types).toContain('array')
    expect(types).toContain('schedule')
  })

  it('loads ICS auth types from plugin modules', () => {
    expect(getIcsAuthTypes().map(t => t.type)).toEqual(['api_key', 'basic'])
  })
})
