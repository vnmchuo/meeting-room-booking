import type { Booking, Slot } from './api.ts'

const pad = (value: number) => String(value).padStart(2, '0')
export const zone = Intl.DateTimeFormat().resolvedOptions().timeZone
export const dateInput = (d: Date) =>
  String(d.getFullYear()).padStart(4, '0') + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate())
const clockInput = (d: Date) => pad(d.getHours()) + ':' + pad(d.getMinutes())
export const dateLabel = (iso: string) => new Date(iso).toLocaleDateString('en-US', {
  month: 'short', day: 'numeric', year: 'numeric',
})
export const timeLabel = (iso: string) => new Date(iso).toLocaleTimeString('en-US', {
  hour: 'numeric', minute: '2-digit',
})
export const when = (iso: string) => dateLabel(iso) + ' · ' + timeLabel(iso)
export function interval(slot: Slot) {
  const same = dateInput(new Date(slot.starts_at)) === dateInput(new Date(slot.ends_at))
  return when(slot.starts_at) + ' – ' + (same ? timeLabel(slot.ends_at) : when(slot.ends_at))
}

export function nextSlot(now = new Date()): Slot {
  const start = new Date(now)
  start.setMinutes(Math.floor(start.getMinutes() / 30) * 30 + 30, 0, 0)
  return { starts_at: start.toISOString(), ends_at: new Date(+start + 3600000).toISOString() }
}

export function localFields(slot: Slot) {
  const start = new Date(slot.starts_at)
  const end = new Date(slot.ends_at)
  return { date: dateInput(start), start: clockInput(start), end: clockInput(end) }
}
export type Fields = ReturnType<typeof localFields>

function instant(date: string, time: string) {
  const d = new Date(date + 'T' + time)
  // Date silently rolls nonexistent local times forward during a DST gap.
  if (!Number.isFinite(+d) || dateInput(d) !== date || clockInput(d) !== time) {
    throw new Error('Choose a valid date and time in ' + zone + '.')
  }
  return d
}

export function toSlot(fields: Fields, original?: Slot): Slot {
  const { date, start, end } = fields
  const previous = original && localFields(original)
  const sameStart = previous?.date === date && previous.start === start
  const from = sameStart ? original!.starts_at : instant(date, start).toISOString()
  const next = new Date(date + 'T12:00')
  if (end < start) next.setDate(next.getDate() + 1)
  // Keep the original offset and sub-minute precision on title-only edits.
  const to = sameStart && previous.end === end
    ? original!.ends_at : instant(dateInput(next), end).toISOString()
  const duration = Date.parse(to) - Date.parse(from)
  if (duration <= 0 || duration > 86400000) {
    throw new Error('Choose different times, up to 24 hours apart.')
  }
  return { starts_at: from, ends_at: to }
}

export function phase(b: Booking, now: number) {
  if (b.status === 'cancelled' || b.status === 'released') return 'past'
  if (Date.parse(b.ends_at) <= now) return 'past'
  return Date.parse(b.starts_at) <= now ? 'live' : 'upcoming'
}
