import type { TemplateParameter } from '@/types'
import type { TemplateParamTypeDef } from './paramDefinition'

export { arrayToText, textToArray } from './paramUtils'
export type { TemplateParamTypeDef } from './paramDefinition'

const registry = new Map<string, TemplateParamTypeDef>()

export function registerParamType(def: TemplateParamTypeDef) {
  if (registry.has(def.type)) {
    throw new Error(`duplicate template parameter type: ${def.type}`)
  }
  registry.set(def.type, def)
}

// 自动加载 components/taskTemplate/paramTypes/*.ts。
// 新增模板参数类型只需新增一个类型定义模块（含字段组件与默认值策略），无需修改此文件。
const typeModules = import.meta.glob('./paramTypes/*.ts', { eager: true }) as Record<string, { default: TemplateParamTypeDef }>
Object.values(typeModules).forEach(mod => registerParamType(mod.default))

export function getParamTypes(): TemplateParamTypeDef[] {
  return Array.from(registry.values()).sort((a, b) => (a.order ?? 1000) - (b.order ?? 1000))
}

export function getParamTypeDef(type: string): TemplateParamTypeDef {
  return registry.get(type) || registry.get('string')!
}

export function getParamFieldComponent(type: string): TemplateParamTypeDef['fieldComponent'] {
  return getParamTypeDef(type).fieldComponent
}

export function defaultValueForParam(param: TemplateParameter): any {
  return getParamTypeDef(param.type).defaultValue(param)
}

export function inputTypeForParam(param: TemplateParameter): string {
  return getParamTypeDef(param.type).inputType(param)
}
