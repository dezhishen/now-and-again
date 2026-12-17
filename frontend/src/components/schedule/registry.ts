import type { TranslateFn, ScheduleFormState, ScheduleTypeDef } from './definition'

export type { ScheduleFormState, ScheduleTypeDef } from './definition'

const registry = new Map<string, ScheduleTypeDef>()

export function registerScheduleType(def: ScheduleTypeDef) {
  if (registry.has(def.value)) {
    throw new Error(`duplicate schedule type: ${def.value}`)
  }
  registry.set(def.value, def)
}

// 自动加载 components/schedule/types/*.ts。
// 新增调度类型只需新增一个类型定义模块（含字段组件与 Action 方法），无需修改此文件。
const typeModules = import.meta.glob('./types/*.ts', { eager: true }) as Record<string, { default: ScheduleTypeDef }>
Object.values(typeModules).forEach(mod => registerScheduleType(mod.default))

/** All registered schedule types (for select dropdowns). */
export function getScheduleTypes(): ScheduleTypeDef[] {
  return Array.from(registry.values()).sort((a, b) => (a.order ?? 1000) - (b.order ?? 1000))
}

export function getScheduleTypeDef(st: string): ScheduleTypeDef {
  const def = registry.get(st)
  if (def) return def
  const fallback = registry.get('daily')
  if (!fallback) throw new Error('daily schedule type must be registered')
  return fallback
}

/**
 * Builds a one-line schedule summary.
 * @param st  schedule_type value
 * @param sd  schedule_data object
 * @param t   i18n translate function
 */
export function scheduleLabel(st: string, sd: Record<string, any>, t: TranslateFn): string {
  return getScheduleTypeDef(st).summary(sd, t)
}

export function compactScheduleLabel(st: string, sd: Record<string, any>): string {
  return getScheduleTypeDef(st).compactSummary(sd)
}

export function isOneShotSchedule(st: string): boolean {
  return getScheduleTypeDef(st).isOneShot()
}

export function buildScheduleDataForType(st: string, state: ScheduleFormState): Record<string, any> {
  return getScheduleTypeDef(st).buildData(state)
}

export function applyTemplateForType(st: string, data: Record<string, any>, state: ScheduleFormState): ScheduleFormState {
  getScheduleTypeDef(st).applyTemplate(data, state)
  return state
}

export function emptyScheduleState(): ScheduleFormState {
  return { date: '', time: '09:00', days: [], yearDay: 1 }
}

export function scheduleStateFromData(st: string, data: Record<string, any> = {}): ScheduleFormState {
  return applyTemplateForType(st, data, emptyScheduleState())
}
