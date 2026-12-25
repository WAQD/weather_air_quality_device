import { describe, it, expect } from 'vitest'
import { parseWeatherTime, formatWeatherTime } from '../../src/utils/timeFormat'

describe('parseWeatherTime', () => {
  it('preserves wall clock of naive date-time strings', () => {
    const parsed = parseWeatherTime('2026-12-25T08:30')
    expect(parsed.getFullYear()).toBe(2026)
    expect(parsed.getMonth()).toBe(11)
    expect(parsed.getDate()).toBe(25)
    expect(parsed.getHours()).toBe(8)
    expect(parsed.getMinutes()).toBe(30)
  })

  it('preserves wall clock of naive date-only strings (midnight)', () => {
    const parsed = parseWeatherTime('2026-12-25')
    expect(parsed.getFullYear()).toBe(2026)
    expect(parsed.getMonth()).toBe(11)
    expect(parsed.getDate()).toBe(25)
    expect(parsed.getHours()).toBe(0)
    expect(parsed.getMinutes()).toBe(0)
  })

  it('strips a misleading Z suffix and keeps the wall clock', () => {
    // The backend's Go parser assigns UTC to naive location-local times, so
    // "2026-12-25T15:56:00Z" actually means 15:56 at the weather location.
    const parsed = parseWeatherTime('2026-12-25T15:56:00Z')
    expect(parsed.getHours()).toBe(15)
    expect(parsed.getMinutes()).toBe(56)
    expect(parsed.getDate()).toBe(25)
  })

  it('strips an offset suffix and keeps the wall clock', () => {
    const parsed = parseWeatherTime('2026-12-25T15:56:00+01:00')
    expect(parsed.getHours()).toBe(15)
    expect(parsed.getMinutes()).toBe(56)
  })

  it('falls back to today for time-only strings', () => {
    const parsed = parseWeatherTime('06:15')
    const now = new Date()
    expect(parsed.getDate()).toBe(now.getDate())
    expect(parsed.getHours()).toBe(6)
    expect(parsed.getMinutes()).toBe(15)
  })
})

describe('formatWeatherTime', () => {
  it('formats timestamps without timezone shifting, with or without Z', () => {
    // Regardless of client timezone, HH:MM must match the source string.
    expect(formatWeatherTime('2026-12-25T08:30', 'en-GB')).toContain('08:30')
    expect(formatWeatherTime('2026-12-25T15:56:00Z', 'en-GB')).toContain('15:56')
    expect(formatWeatherTime('2026-12-25T21:15', 'en-GB')).toContain('21:15')
  })
})
