import type { TemplateParamTypeDef } from '../paramDefinition'
import ParamGroupField from '../fields/ParamGroupField.vue'

const def: TemplateParamTypeDef = {
  order: 90,
  type: 'group',
  editorLabel: '小组',
  fieldComponent: ParamGroupField,
  defaultValue: param => param.default || '',
  inputType: () => 'text',
}

export default def
