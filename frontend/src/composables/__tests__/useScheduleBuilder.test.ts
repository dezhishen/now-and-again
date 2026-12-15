import { describe, it, expect } from 'vitest'
import { useScheduleBuilder } from '../useScheduleBuilder'

describe('useScheduleBuilder', () => {
  it('builds schedule_data for every supported schedule type', () => {
    const b = useScheduleBuilder()
    b.time.value = '08:30'

    b.schedule.value = 'daily'
    expect(b.buildScheduleData()).toEqual({ time: '08:30' })

    b.schedule.value = 'once'
    b.date.value = '2026-05-01'
    expect(b.buildScheduleData()).toEqual({ date: '2026-05-01', time: '08:30' })

    b.schedule.value = 'weekly'
    b.days.value = [1, 3, 5]
    expect(b.buildScheduleData()).toEqual({ days: [1, 3, 5], time: '08:30' })

    b.schedule.value = 'monthly'
    expect(b.buildScheduleData()).toEqual({ days: [1, 3, 5], time: '08:30' })

    b.schedule.value = 'yearly'
    b.yearDay.value = 15
    expect(b.buildScheduleData()).toEqual({ day: 15, days: [1, 3, 5], time: '08:30' })

    b.schedule.value = 'interval'
    expect(b.buildScheduleData()).toEqual({ days: 1, time: '08:30' })
    b.days.value = [4]
    expect(b.buildScheduleData()).toEqual({ days: 4, time: '08:30' })
  })

  it('normalizes template schedule_data with singular day', () => {
    const b = useScheduleBuilder()
    b.setScheduleType('weekly')
    b.openTemplate({ time: '07:00', day: 2 })

    expect(b.schedule.value).toBe('weekly')
    expect(b.time.value).toBe('07:00')
    expect(b.days.value).toEqual([2])
    expect(b.yearDay.value).toBe(2)
    expect(b.buildScheduleData()).toEqual({ days: [2], time: '07:00' })
  })

  it('keeps yearly day separate from selected months', () => {
    const b = useScheduleBuilder()
    b.schedule.value = 'yearly'
    b.openTemplate({ time: '10:00', day: 9, days: [1, 5] })

    expect(b.days.value).toEqual([1, 5])
    expect(b.yearDay.value).toBe(9)
    expect(b.buildScheduleData()).toEqual({ day: 9, days: [1, 5], time: '10:00' })
  })

  it('loads existing task data and resets defaults', () => {
    const b = useScheduleBuilder()
    b.setScheduleType('once')
    b.loadData({ date: '2026-09-01', time: '22:00', days: [7], day: 12 })
    expect(b.buildScheduleData()).toEqual({ date: '2026-09-01', time: '22:00' })
    expect(b.days.value).toEqual([7])
    expect(b.yearDay.value).toBe(12)

    b.toggleDay(7)
    expect(b.days.value).toEqual([])
    b.reset()
    expect(b.schedule.value).toBe('daily')
    expect(b.time.value).toBe('09:00')
    expect(b.buildScheduleData()).toEqual({ time: '09:00' })
  })
})
