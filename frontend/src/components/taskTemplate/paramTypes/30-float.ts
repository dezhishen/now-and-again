import type { TemplateParamTypeDef } from '../paramDefinition'
import ParamTextField from '../fields/ParamTextField.vue'

const def: TemplateParamTypeDef = {
  order: 30,
  type: 'float',
  editorLabel: '小数',
  fieldComponent: ParamTextField,
  defaultValue: param => param.default !== undefined ? param.default : 0,
  inputType: () => 'number',
}

export default def
