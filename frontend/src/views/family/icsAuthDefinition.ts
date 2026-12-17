import type { Component } from 'vue'
import type { I18nKey } from '@/i18n'

export interface IcsFeedAuthView {
  auth_type: string
  api_key_prefix?: string
  app_username?: string
}

export interface IcsAuthPayloadFields {
  apiKeyId: string
  appPassword: string
}

export interface IcsAuthDef {
  /** Display order in auth type radio list. */
  order?: number
  type: string
  /** Label used in the selector radio list. */
  optionLabel: (t: (key: I18nKey) => string) => string
  /** Form fields for this auth type. */
  fieldComponent: Component
  /** Feed list label. */
  label: (feed: IcsFeedAuthView) => string
  /** ICS URL shown/copied for this auth type. */
  icsUrl: (base: string, feed: IcsFeedAuthView) => string
  usageHint: (feed: IcsFeedAuthView) => string
  /** Adds auth-specific fields to the create/update payload. */
  applyPayload: (body: Record<string, any>, fields: IcsAuthPayloadFields) => void
}
