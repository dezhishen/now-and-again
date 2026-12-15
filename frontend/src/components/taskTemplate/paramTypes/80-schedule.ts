import type { TemplateParamTypeDef } from '../paramDefinition'
import ParamTextField from '../fields/ParamTextField.vue'

const def: TemplateParamTypeDef = {
  order: 80,
  type: 'schedule',
  editorLabel: '调度',
  fieldComponent: ParamTextField,
  defaultValue: param => param.default !== undefined ? param.default : '',
  inputType: () => 'text',
}

export default def
