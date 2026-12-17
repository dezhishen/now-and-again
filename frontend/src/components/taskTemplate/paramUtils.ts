export function arrayToText(val: any): string {
  try {
    const arr = typeof val === 'string' ? JSON.parse(val) : val
    return Array.isArray(arr) ? arr.join('\n') : ''
  } catch {
    return typeof val === 'string' ? val : ''
  }
}

export function textToArray(text: string): string {
  const items = text.split('\n').map(s => s.trim()).filter(Boolean)
  return JSON.stringify(items)
}
