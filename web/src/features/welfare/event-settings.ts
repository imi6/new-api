import type { WelfareEvent } from './api'

export const MAX_EVENTS = 32
export const MAX_EVENT_DRAWS = 10000

function isEventDate(value: string) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) return false
  const date = new Date(`${value}T00:00:00Z`)
  return (
    Number.isFinite(date.getTime()) && date.toISOString().slice(0, 10) === value
  )
}

export function isValidWelfareEvents(events: WelfareEvent[]) {
  if (events.length > MAX_EVENTS) return false
  const ids = new Set<string>()
  const encoder = new TextEncoder()
  let total = 0
  for (const event of events) {
    if (
      !event.id.trim() ||
      encoder.encode(event.id).length > 64 ||
      ids.has(event.id) ||
      !event.title.trim() ||
      [...event.title].length > 80 ||
      !isEventDate(event.start_date) ||
      !isEventDate(event.end_date) ||
      event.end_date < event.start_date ||
      !Number.isInteger(event.daily_draws) ||
      event.daily_draws < 1
    ) {
      return false
    }
    ids.add(event.id)
    total += event.daily_draws
  }
  return total <= MAX_EVENT_DRAWS
}
