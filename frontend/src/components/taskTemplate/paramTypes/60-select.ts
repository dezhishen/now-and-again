import type { TemplateParamTypeDef } from '../paramDefinition'
import ParamSelectField from '../fields/ParamSelectField.vue'
import SelectOptionsEditor from '../fields/SelectOptionsEditor.vue'

const def: TemplateParamTypeDef = {
  order: 60,
  type: 'select',
  editorLabel: '下拉选择',
  fieldComponent: ParamSelectField,
  extraEditor: SelectOptionsEditor,
  defaultValue: param => param.default !== undefined ? param.default : '',
  inputType: () => 'text',
}

export default def
