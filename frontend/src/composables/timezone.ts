/**
 * Timezone helpers for wall-clock task schedules.
 *
 * - Task schedule_data (time/date) is ALWAYS wall-clock in the task's own
 *   IANA timezone; it is never converted to/from UTC at the API boundary.
 * - Instants (created_at, completed_at, due_start, scheduled_at, ...) are
 *   RFC 3339 UTC strings; format them for display with Intl/timeZone.
 */

export const COMMON_TIMEZONES: readonly string[] = [
  'UTC',
  'Asia/Shanghai',
  'Asia/Hong_Kong',
  'Asia/Taipei',
  'Asia/Tokyo',
  'Asia/Seoul',
  'Asia/Singapore',
  'Asia/Bangkok',
  'Asia/Kolkata',
  'Asia/Dubai',
  'Europe/London',
  'Europe/Paris',
  'Europe/Berlin',
  'Europe/Madrid',
  'Europe/Moscow',
  'America/New_York',
  'America/Chicago',
  'America/Denver',
  'America/Los_Angeles',
  'America/Sao_Paulo',
  'Australia/Sydney',
  'Pacific/Auckland',
  'Pacific/Honolulu',
]

export function isValidTimezone(tz: string): boolean {
  if (!tz || tz === 'Local') return false
  try {
    new Intl.DateTimeFormat('en-US', { timeZone: tz }).format()
    return true
  } catch {
    return false
  }
}

/** Current device/browser IANA timezone (fallback UTC). */
export function getDeviceTimezone(): string {
  try {
    const tz = Intl.DateTimeFormat().resolvedOptions().timeZone
    if (tz && isValidTimezone(tz)) return tz
  } catch { /* ignore */ }
  return 'UTC'
}

function partsInZone(date: Date, tz: string): Record<string, string> {
  const fmt = new Intl.DateTimeFormat('en-CA', {
    timeZone: tz,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hourCycle: 'h23',
  })
  const out: Record<string, string> = {}
  for (const p of fmt.formatToParts(date)) {
    if (p.type !== 'literal') out[p.type] = p.value
  }
  return out
}

/** Format an instant as "YYYY-MM-DD HH:mm" wall time in tz. */
export function formatInstantInTimezone(iso: string, tz: string): string {
  const zone = isValidTimezone(tz) ? tz : 'UTC'
  const date = new Date(iso)
  if (isNaN(date.getTime())) return ''
  const p = partsInZone(date, zone)
  return `${p.year}-${p.month}-${p.day} ${p.hour}:${p.minute}`
}

function zoneOffsetMinutes(utcMs: number, tz: string): number {
  const p = partsInZone(new Date(utcMs), tz)
  const localAsUTC = Date.UTC(
    parseInt(p.year, 10), parseInt(p.month, 10) - 1, parseInt(p.day, 10),
    parseInt(p.hour, 10), parseInt(p.minute, 10), parseInt(p.second, 10),
  )
  return Math.round((localAsUTC - utcMs) / 60000)
}

/**
 * Resolve wall-clock date ("YYYY-MM-DD") + time ("HH:MM") in tz to a UTC Date.
 *
 * - Nonexistent local times (DST spring-forward gap) return null.
 * - Ambiguous local times (DST fall-back) return the earliest occurrence.
 */
export function wallTimeToInstant(dateStr: string, timeStr: string, tz: string): Date | null {
  if (!isValidTimezone(tz)) return null
  const dm = /^(\d{4})-(\d{2})-(\d{2})$/.exec(dateStr)
  const tm = /^(\d{2}):(\d{2})$/.exec(timeStr)
  if (!dm || !tm) return null
  const year = Number(dm[1])
  const month = Number(dm[2])
  const day = Number(dm[3])
  const hour = Number(tm[1])
  const minute = Number(tm[2])
  if (hour > 23 || minute > 59) return null

  const naive = Date.UTC(year, month - 1, day, hour, minute, 0)
  const check = new Date(naive)
  if (
    check.getUTCFullYear() !== year || check.getUTCMonth() !== month - 1 ||
    check.getUTCDate() !== day || check.getUTCHours() !== hour ||
    check.getUTCMinutes() !== minute
  ) {
    return null
  }

  // Collect candidate offsets around the target instant (covers DST changes).
  const offsets = new Set<number>()
  for (const deltaHours of [-48, -24, -2, -1, 0, 1, 2, 24, 48]) {
    offsets.add(zoneOffsetMinutes(naive + deltaHours * 3600000, tz))
  }
  const want = `${dateStr} ${timeStr}`
  const candidates: number[] = []
  for (const off of offsets) {
    const candidate = naive - off * 60000
    const p = partsInZone(new Date(candidate), tz)
    const wall = `${p.year}-${p.month}-${p.day} ${p.hour}:${p.minute}`
    if (wall === want) candidates.push(candidate)
  }
  if (candidates.length === 0) return null
  candidates.sort((a, b) => a - b)
  return new Date(candidates[0])
}
