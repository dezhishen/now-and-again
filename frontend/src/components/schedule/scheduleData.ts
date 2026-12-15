export function ensureScheduleData(data: Record<string, any>) {
  if (!Array.isArray(data.days)) data.days = []
}

export function toggleScheduleDay(data: Record<string, any>, day: number) {
  ensureScheduleData(data)
  const days = data.days as number[]
  const idx = days.indexOf(day)
  if (idx >= 0) days.splice(idx, 1)
  else days.push(day)
}

export function setScheduleInterval(data: Record<string, any>, value: string) {
  data.days = [parseInt(value) || 1]
}
