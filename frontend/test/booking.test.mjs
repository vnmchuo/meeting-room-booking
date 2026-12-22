import assert from 'node:assert/strict'
import test from 'node:test'
import { nextSlot, localFields, toSlot, phase, interval } from '../src/time.ts'
import { client } from '../src/api.ts'

process.env.TZ = 'Asia/Jakarta'

test('rounds to a future half-hour and displays the local day across midnight', () => {
  const slot = nextSlot(new Date('2030-01-01T23:00:00+07:00'))
  const fields = { date: '2030-01-01', start: '23:30', end: '00:30' }
  assert.deepEqual(localFields(slot), fields)
  assert.equal(slot.ends_at, '2030-01-01T17:30:00.000Z')
  assert.deepEqual(toSlot(fields), slot)
  assert.match(interval(slot), /Jan 2, 2030/)
})

test('unchanged edits keep timestamps including microseconds', () => {
  const slot = { starts_at: '2030-04-10T23:00:13.111222Z', ends_at: '2030-04-11T01:00:00Z' }
  assert.deepEqual(toSlot(localFields(slot), slot), slot)
})

test('rejects invalid dates and zero duration', () => {
  assert.throws(() => toSlot({ date: '2030-02-30', start: '10:00', end: '11:00' }))
  assert.throws(() => toSlot({ date: '2030-02-01', start: '10:00', end: '10:00' }))
})

test('rejects nonexistent DST times and overnight windows longer than 24 hours', () => {
  process.env.TZ = 'America/New_York'
  try {
    assert.throws(() => toSlot({ date: '2026-03-08', start: '02:30', end: '04:00' }))
    assert.throws(() => toSlot({ date: '2026-10-31', start: '12:00', end: '11:30' }))
  } finally {
    process.env.TZ = 'Asia/Jakarta'
  }
})

test('check-in display uses a half-open window and honours terminal states', () => {
  const slot = nextSlot()
  const start = Date.parse(slot.starts_at)
  assert.equal(phase({ ...slot, status: 'confirmed' }, start - 1), 'upcoming')
  assert.equal(phase({ ...slot, status: 'confirmed' }, start), 'live')
  assert.equal(phase({ ...slot, status: 'checked_in' }, Date.parse(slot.ends_at)), 'past')
  for (const status of ['released', 'cancelled']) assert.equal(phase({ ...slot, status }, start - 1), 'past')
})

test('availability retains offset, capacity and bearer identity on every page', async t => {
  const query = new URLSearchParams({ starts_at: '2030-01-01T10:00:00+07:00', capacity: '3' })
  const fetch = t.mock.method(globalThis, 'fetch', async (path, options) => {
    const url = new URL(path, 'http://localhost')
    assert.equal(url.pathname, '/api/rooms/available')
    for (const [key, value] of query) assert.equal(url.searchParams.get(key), value)
    assert.equal(options.headers.get('authorization'), 'Bearer example')
    assert.equal(url.searchParams.get('limit'), '100')
    return Response.json({ data: url.searchParams.get('offset') === '0' ? Array(100).fill({}) : [{ id: 101 }] })
  })
  const rooms = await client('example').list('/rooms/available', query)
  assert.equal(rooms[100].id, 101)
  assert.equal(fetch.mock.callCount(), 2)
})

test('a conflict surfaces the caller message without a write retry', async t => {
  const fetch = t.mock.method(globalThis, 'fetch', async () => new Response('', { status: 409 }))
  await assert.rejects(client().request('/bookings', 'POST', { title: 'Sync' }, 'Slot taken'), /Slot taken/)
  assert.equal(fetch.mock.callCount(), 1)
})

test('401 separates invalid credentials from expired authenticated sessions', async t => {
  const expire = t.mock.fn()
  t.mock.method(globalThis, 'fetch', async () => new Response('', { status: 401 }))
  await assert.rejects(client('', expire).request('/login', 'POST', {}), /Incorrect/)
  assert.equal(expire.mock.callCount(), 0)
  await assert.rejects(client('example', expire).request('/me'), /expired/)
  assert.equal(expire.mock.callCount(), 1)
})

test('disconnected writes advise checking history before retry', async t => {
  t.mock.method(globalThis, 'fetch', async () => { throw new Error('offline') })
  await assert.rejects(client().request('/bookings/1', 'DELETE'), /Check bookings before retrying/)
})

test('login throttling gives a retry delay without retrying credentials', async t => {
  const fetch = t.mock.method(globalThis, 'fetch', async () => new Response('', { status: 429 }))
  await assert.rejects(client().request('/login', 'POST', {}), /30 seconds/)
  assert.equal(fetch.mock.callCount(), 1)
})
