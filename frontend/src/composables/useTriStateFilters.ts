import type { I18nKey } from '@/i18n'

export type TriStateFilter = 'unset' | 'true' | 'false'

type TranslateFn = (key: I18nKey) => string

export interface TriStateFilterAction {
  Value(): TriStateFilter
  Next(): TriStateFilter
  QueryValue(): string
  ButtonClass(): string
  Title(t: TranslateFn): string
  Text(t: TranslateFn): string
}

interface TriStateFilterKeys {
  labelKey: I18nKey
  unsetTitleKey: I18nKey
  onlyTitleKey: I18nKey
  hideTitleKey: I18nKey
}

function createTriStateFilterActions(keys: TriStateFilterKeys): Record<TriStateFilter, TriStateFilterAction> {
  return {
    unset: {
      Value: () => 'unset',
      Next: () => 'true',
      QueryValue: () => '',
      ButtonClass: () => 'border-gray-200 dark:border-gray-600 text-gray-400',
      Title: t => t(keys.unsetTitleKey),
      Text: t => t(keys.labelKey),
    },
    true: {
      Value: () => 'true',
      Next: () => 'false',
      QueryValue: () => 'true',
      ButtonClass: () => 'bg-primary/10 border-primary text-primary',
      Title: t => t(keys.onlyTitleKey),
      Text: t => t(keys.labelKey) + ' ✓',
    },
    false: {
      Value: () => 'false',
      Next: () => 'unset',
      QueryValue: () => 'false',
      ButtonClass: () => 'bg-danger/10 border-danger text-danger',
      Title: t => t(keys.hideTitleKey),
      Text: t => t(keys.labelKey) + ' ✗',
    },
  }
}

export const archivedFilterActions = createTriStateFilterActions({
  labelKey: 'taskCard.showArchived',
  unsetTitleKey: 'taskCard.filterArchivedUnset',
  onlyTitleKey: 'taskCard.filterArchivedOnly',
  hideTitleKey: 'taskCard.filterArchivedHide',
})

export const disabledFilterActions = createTriStateFilterActions({
  labelKey: 'taskCard.showDisabled',
  unsetTitleKey: 'taskCard.filterDisabledUnset',
  onlyTitleKey: 'taskCard.filterDisabledOnly',
  hideTitleKey: 'taskCard.filterDisabledHide',
})

export function getTriStateFilterAction(
  actions: Record<TriStateFilter, TriStateFilterAction>,
  value: TriStateFilter,
): TriStateFilterAction {
  return actions[value] || actions.unset
}
