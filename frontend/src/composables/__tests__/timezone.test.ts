import { describe, it, expect } from 'vitest'
import {
  COMMON_TIMEZONES,
  formatInstantInTimezone,
  getDeviceTimezone,
  isValidTimezone,
  wallTimeToInstant,
} from '../timezone'

describe('isValidTimezone', () => {
  it('accepts IANA timezones', () => {
    expect(isValidTimezone('Asia/Shanghai')).toBe(true)
    expect(isValidTimezone('UTC')).toBe(true)
    expect(isValidTimezone('America/New_York')).toBe(true)
  })

  it('rejects empty, Local and unknown zones', () => {
    expect(isValidTimezone('')).toBe(false)
    expect(isValidTimezone('Local')).toBe(false)
    expect(isValidTimezone('Not/AZone')).toBe(false)
  })
})

describe('getDeviceTimezone', () => {
  it('returns a valid IANA timezone', () => {
    const tz = getDeviceTimezone()
    expect(tz.length).toBeGreaterThan(0)
    expect(isValidTimezone(tz)).toBe(true)
  })
})

describe('wallTimeToInstant', () => {
  it('converts wall-clock time in the task timezone to UTC', () => {
    const d = wallTimeToInstant('2026-08-15', '10:00', 'Asia/Shanghai')
    expect(d?.toISOString()).toBe('2026-08-15T02:00:00.000Z')
  })

  it('handles negative UTC offsets across the date line', () => {
    const d = wallTimeToInstant('2026-08-15', '22:00', 'America/Los_Angeles')
    expect(d?.toISOString()).toBe('2026-08-16T05:00:00.000Z')
  })

  it('returns null for nonexistent DST local times', () => {
    expect(wallTimeToInstant('2026-03-08', '02:30', 'America/New_York')).toBeNull()
  })

  it('picks the earliest occurrence for ambiguous DST local times', () => {
    const d = wallTimeToInstant('2026-11-01', '01:30', 'America/New_York')
    expect(d?.toISOString()).toBe('2026-11-01T05:30:00.000Z')
  })

  it('rejects invalid calendar dates and timezones', () => {
    expect(wallTimeToInstant('2026-02-30', '10:00', 'Asia/Shanghai')).toBeNull()
    expect(wallTimeToInstant('2026-08-15', '10:00', 'Not/AZone')).toBeNull()
  })
})

describe('formatInstantInTimezone', () => {
  it('formats an instant as wall time in the requested zone', () => {
    expect(formatInstantInTimezone('2026-08-15T02:00:00Z', 'Asia/Shanghai')).toBe('2026-08-15 10:00')
    expect(formatInstantInTimezone('2026-08-15T02:00:00Z', 'America/Los_Angeles')).toBe('2026-08-14 19:00')
  })

  it('converts Tokyo morning to the previous day in Los Angeles', () => {
    // 2026-08-02 09:00 Tokyo = 2026-08-02T00:00Z = 2026-08-01 17:00 PDT
    expect(formatInstantInTimezone('2026-08-02T00:00:00Z', 'America/Los_Angeles')).toBe('2026-08-01 17:00')
  })
})

describe('COMMON_TIMEZONES', () => {
  it('contains valid unique zones including common ones', () => {
    expect(COMMON_TIMEZONES).toContain('Asia/Shanghai')
    expect(COMMON_TIMEZONES).toContain('UTC')
    expect(new Set(COMMON_TIMEZONES).size).toBe(COMMON_TIMEZONES.length)
    for (const tz of COMMON_TIMEZONES) {
      expect(isValidTimezone(tz)).toBe(true)
    }
  })
})
