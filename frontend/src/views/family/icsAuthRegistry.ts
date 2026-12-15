import type { IcsAuthDef } from './icsAuthDefinition'
import BasicAuthFields from './icsAuthFields/BasicAuthFields.vue'

export type { IcsFeedAuthView, IcsAuthPayloadFields, IcsAuthDef } from './icsAuthDefinition'

const registry = new Map<string, IcsAuthDef>()

export function registerIcsAuth(def: IcsAuthDef) {
  if (registry.has(def.type)) {
    throw new Error(`duplicate ics auth type: ${def.type}`)
  }
  registry.set(def.type, def)
}

// 自动加载 views/family/icsAuthTypes/*.ts。
// 新增 ICS 鉴权类型只需新增一个类型定义模块（含字段组件与动作方法），无需修改此文件。
const typeModules = import.meta.glob('./icsAuthTypes/*.ts', { eager: true }) as Record<string, { default: IcsAuthDef }>
Object.values(typeModules).forEach(mod => registerIcsAuth(mod.default))

const unknownIcsAuth: IcsAuthDef = {
  type: 'unknown',
  optionLabel: () => '',
  fieldComponent: BasicAuthFields,
  label: feed => feed.auth_type || '',
  icsUrl: base => base,
  usageHint: () => '',
  applyPayload: () => {},
}

export function getIcsAuthDef(authType: string): IcsAuthDef {
  return registry.get(authType) || unknownIcsAuth
}

export function getIcsAuthTypes(): IcsAuthDef[] {
  return Array.from(registry.values()).sort((a, b) => (a.order ?? 1000) - (b.order ?? 1000))
}

export function getDefaultIcsAuthType(): string {
  return getIcsAuthTypes()[0].type
}
