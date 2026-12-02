import { describe, expect, it } from 'vitest'
import { formatDueDate, initials, isOverdue, positionBetween } from './helpers.js'

describe('positionBetween', () => {
  it('seeds the first item at 1000', () => {
    expect(positionBetween(null, null)).toBe(1000)
  })

  it('places an item above the first one', () => {
    expect(positionBetween(null, 1000)).toBe(0)
  })

  it('appends after the last item', () => {
    expect(positionBetween(1000, null)).toBe(2000)
  })

  it('uses the midpoint between neighbours', () => {
    expect(positionBetween(1000, 2000)).toBe(1500)
  })

  it('keeps shrinking the gap without colliding', () => {
    let prev = 1000
    let next = 2000
    let last = prev
    for (let i = 0; i < 20; i += 1) {
      last = positionBetween(prev, next)
      expect(last).toBeGreaterThan(prev)
      expect(last).toBeLessThan(next)
      prev = last
    }
  })
})

describe('initials', () => {
  it('takes the first letter of the first two words', () => {
    expect(initials('rian fe')).toBe('RF')
  })

  it('handles a single word and empty input', () => {
    expect(initials('Rian')).toBe('R')
    expect(initials()).toBe('')
  })
})

describe('formatDueDate', () => {
  it('returns null for empty or invalid dates', () => {
    expect(formatDueDate(null)).toBeNull()
    expect(formatDueDate('not-a-date')).toBeNull()
  })

  it('formats a valid ISO date', () => {
    expect(formatDueDate('2026-03-09T00:00:00Z')).toMatch(/Mar/)
  })
})

describe('isOverdue', () => {
  it('flags past dates and ignores today/future', () => {
    expect(isOverdue('2020-01-01T00:00:00Z')).toBe(true)
    expect(isOverdue(new Date().toISOString())).toBe(false)
    expect(isOverdue('2999-01-01T00:00:00Z')).toBe(false)
    expect(isOverdue(null)).toBe(false)
  })
})
