import type { TemplateParamTypeDef } from '../paramDefinition'
import ParamTextField from '../fields/ParamTextField.vue'

const def: TemplateParamTypeDef = {
  order: 20,
  type: 'int',
  editorLabel: '整数',
  fieldComponent: ParamTextField,
  defaultValue: param => param.default !== undefined ? param.default : 0,
  inputType: () => 'number',
}

export default def
