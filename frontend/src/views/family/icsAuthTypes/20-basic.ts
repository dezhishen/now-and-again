import type { IcsAuthDef } from '../icsAuthDefinition'
import BasicAuthFields from '../icsAuthFields/BasicAuthFields.vue'

const def: IcsAuthDef = {
  order: 20,
  type: 'basic',
  optionLabel: t => t('ics.basicAuth'),
  fieldComponent: BasicAuthFields,
  label: feed => `Basic Auth (${feed.app_username || ''})`,
  icsUrl: base => base,
  usageHint: feed => `用户名: ${feed.app_username || ''}，密码: 你设置的密码`,
  applyPayload: (body, fields) => { body.app_password = fields.appPassword },
}

export default def
