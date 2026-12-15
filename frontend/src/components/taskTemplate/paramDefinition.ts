import type { Component } from 'vue'
import type { TemplateParameter } from '@/types'

export interface TemplateParamTypeDef {
  /** Display order in parameter type selector. */
  order?: number
  type: string
  /** Human label shown in the template parameter editor. */
  editorLabel: string
  fieldComponent: Component
  /** Optional extra editor shown in the template parameter editor. */
  extraEditor?: Component
  defaultValue: (param: TemplateParameter) => any
  inputType: (param: TemplateParameter) => string
}
