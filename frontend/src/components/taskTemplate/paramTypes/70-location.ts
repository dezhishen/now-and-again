import type { TemplateParamTypeDef } from '../paramDefinition'
import ParamLocationField from '../fields/ParamLocationField.vue'

const def: TemplateParamTypeDef = {
  order: 70,
  type: 'location',
  editorLabel: '地点',
  fieldComponent: ParamLocationField,
  defaultValue: param => param.default || '',
  inputType: () => 'text',
}

export default def
