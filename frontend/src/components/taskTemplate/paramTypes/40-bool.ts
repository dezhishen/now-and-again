import type { TemplateParamTypeDef } from '../paramDefinition'
import ParamBoolField from '../fields/ParamBoolField.vue'

const def: TemplateParamTypeDef = {
  order: 40,
  type: 'bool',
  editorLabel: '布尔',
  fieldComponent: ParamBoolField,
  defaultValue: param => param.default !== undefined ? param.default : false,
  inputType: () => 'checkbox',
}

export default def
