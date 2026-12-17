export interface TemplateProviderDisplay {
  Label(): string
}

const registry = new Map<string, TemplateProviderDisplay>([
  ['family', { Label: () => '自定义' }],
])

const fallbackDisplay: TemplateProviderDisplay = {
  Label: () => '系统',
}

export function templateProviderLabel(providerCode: string): string {
  return (registry.get(providerCode) || fallbackDisplay).Label()
}
