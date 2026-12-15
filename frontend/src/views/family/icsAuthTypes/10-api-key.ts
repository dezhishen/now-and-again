import type { IcsAuthDef } from '../icsAuthDefinition'
import ApiKeyAuthFields from '../icsAuthFields/ApiKeyAuthFields.vue'

const def: IcsAuthDef = {
  order: 10,
  type: 'api_key',
  optionLabel: () => 'API Key',
  fieldComponent: ApiKeyAuthFields,
  label: feed => feed.api_key_prefix ? `API Key: ${feed.api_key_prefix}` : 'API Key',
  icsUrl: base => base + '?key=你的API_KEY',
  usageHint: () => '将 ?key= 替换为你的 API Key 完整值',
  applyPayload: (body, fields) => { body.api_key_id = fields.apiKeyId },
}

export default def
