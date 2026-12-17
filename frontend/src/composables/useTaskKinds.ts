import type { Component } from 'vue'
import type { I18nKey } from '@/i18n'

// ── Plugin kinds MUST NOT leak internal types to the main flow. ──
// All plugin-specific data is typed as `any` / `any[]` here.
// Concrete types (e.g. CheckItem) belong inside the plugin's own files.

export interface TaskKindDef {
  card: Component
  inspectComponent?: Component
  todoInfo?: Component
  todoActions: Component
  /** Component for kind-specific extra fields (e.g. check items for inspection).
   *  Receives v-model with extra data array. Main panel owns common fields. */
  formComponent?: Component
  todoBadgeKey?: I18nKey
  labelKey: I18nKey
  createLabelKey: I18nKey
  /** Tailwind background class for template kind badges. */
  badgeClass?: string
  /** Tailwind background class for calendar events and legend. */
  calendarColorClass?: string
  /** Marks this kind as the default used when kind is omitted. */
  isDefault?: boolean
  /** Display order in kind selectors/menus. */
  order?: number
  defaultCheckItems?: any[]
  /** 从 { task, extra } 生成 display_summary。插件自行解析 extra。 */
  buildDisplaySummary?: (taskWithExtra: { task: any; extra: any }) => string
  serializeExtra?: (formData: any[]) => any
  parseExtra?: (extra: any) => any[]

  // ── Template wizard (new) ───────────────────────────────────
  /** Component for kind-specific Step 2 in the template wizard.
   *  Receives v-model with extra data. If undefined, wizard falls back to raw YAML editor. */
  templateWizardStep?: Component
  /** Label for the wizard's kind-specific step */
  wizardStepLabel?: string
}

const kinds: Record<string, TaskKindDef> = {}
let defaultKind = ''

export function getDefaultTaskKind(): string {
  if (defaultKind) return defaultKind
  return getTaskKinds()[0]?.kind || ''
}

export function registerTaskKind(kind: string, def: TaskKindDef) {
  kinds[kind] = def
  if (def.isDefault) defaultKind = kind
}

export function getTaskKind(kind: string): TaskKindDef | undefined {
  return kinds[kind]
}

export function getTaskCard(kind: string): Component | null {
  return kinds[kind]?.card || null
}

export function getTodoActions(kind: string): Component | null {
  return kinds[kind]?.todoActions || null
}

export function getTodoInfo(kind: string): Component | null {
  return kinds[kind]?.todoInfo || null
}

export function getTodoBadgeKey(kind: string): string {
  return kinds[kind]?.todoBadgeKey || ''
}

export function getFormComponent(kind: string): Component | null {
  return kinds[kind]?.formComponent || null
}

export function getInspectComponent(kind: string): Component | null {
  return kinds[kind]?.inspectComponent || null
}

export function getCreateLabelKey(kind: string): string {
  return kinds[kind]?.createLabelKey || 'taskKind.create'
}

export function getTaskKindBadgeClass(kind: string): string {
  return kinds[kind]?.badgeClass || 'bg-blue-400'
}

export function getTaskKindColor(kind: string): string {
  return kinds[kind]?.calendarColorClass || 'bg-gray-500'
}

export function getDefaultCheckItems(kind: string): any[] | undefined {
  return kinds[kind]?.defaultCheckItems
}

export function buildDisplaySummary(kind: string, taskWithExtra: { task: any; extra: any }): string {
  return kinds[kind]?.buildDisplaySummary?.(taskWithExtra) || ''
}

export function serializeExtra(kind: string, formData: any[]): any {
  return kinds[kind]?.serializeExtra?.(formData)
}

export function parseExtra(kind: string, extra: any): any[] {
  return kinds[kind]?.parseExtra?.(extra) || []
}

export function getTaskKinds(): {
  kind: string
  labelKey: I18nKey
  order: number
  calendarColorClass?: string
  isDefault?: boolean
}[] {
  return Object.entries(kinds)
    .map(([kind, def]) => ({
      kind,
      labelKey: def.labelKey,
      order: def.order ?? 1000,
      calendarColorClass: def.calendarColorClass,
      isDefault: def.isDefault,
    }))
    .sort((a, b) => a.order - b.order)
}
