import type { TemplateParamTypeDef } from '../paramDefinition'
import ParamArrayField from '../fields/ParamArrayField.vue'

const def: TemplateParamTypeDef = {
  order: 100,
  type: 'array',
  editorLabel: '数组',
  fieldComponent: ParamArrayField,
  defaultValue: param => param.default || '[]',
  inputType: () => 'text',
}

export default def
