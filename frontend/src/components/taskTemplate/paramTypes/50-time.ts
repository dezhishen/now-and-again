import type { TemplateParamTypeDef } from '../paramDefinition'
import ParamTimeField from '../fields/ParamTimeField.vue'

const def: TemplateParamTypeDef = {
  order: 50,
  type: 'time',
  editorLabel: '时间',
  fieldComponent: ParamTimeField,
  defaultValue: param => param.default !== undefined ? param.default : '',
  inputType: () => 'time',
}

export default def
