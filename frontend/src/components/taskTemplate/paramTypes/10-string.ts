import type { TemplateParamTypeDef } from '../paramDefinition'
import ParamTextField from '../fields/ParamTextField.vue'

const def: TemplateParamTypeDef = {
  order: 10,
  type: 'string',
  editorLabel: '文本',
  fieldComponent: ParamTextField,
  defaultValue: param => param.default !== undefined ? param.default : '',
  inputType: () => 'text',
}

export default def
