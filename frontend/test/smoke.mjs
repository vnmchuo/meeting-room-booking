// Invoked by the Compose and Render smoke scripts against isolated services.
import assert from 'node:assert/strict'
import { setTimeout as delay } from 'node:timers/promises'
import { client } from '../src/api.ts'

const origin = process.argv[2]
assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/)
const http = globalThis.fetch
globalThis.fetch = (path, init) => http(new URL(path, origin), init)

for (let attempt = 0; attempt < 60; attempt++) {
  const response = await fetch('/api/me').catch(() => null)
  if (response?.status === 401) break
  if (attempt === 59) throw new Error('API did not become ready')
  await delay(1000)
}
const html = await (await fetch('/')).text()
assert.match(html, /Roomline/)
assert.equal(await (await fetch('/dashboard/today')).text(), html)
for (const extension of ['js', 'css']) {
  const asset = html.match(new RegExp(`"(/assets/[^"]+\\.${extension})"`))
  assert.ok(asset)
  const response = await fetch(asset[1])
  assert.equal(response.status, 200)
  assert.match(response.headers.get('content-type'), extension === 'js' ? /javascript/ : /text\/css/)
}

async function login(email, password, admin) {
  const { token } = await client().request('/login', 'POST', { email, password })
  const api = client(token)
  assert.equal((await api.request('/me')).admin, admin)
  return api
}
await assert.rejects(login('admin@example.com', process.env.SEED_PASSWORD, true), /Incorrect/)
const member = await login('alex@example.com', process.env.SEED_PASSWORD, false)
const admin = await login('admin@example.com', process.env.SEED_ADMIN_PASSWORD, true)
await assert.rejects(member.request('/admin/reports/rooms'), /permission/)
const room = await admin.request('/rooms', 'POST', { name: 'Smoke', capacity: 12 })
const roomPath = '/rooms/' + room.id
await admin.request(roomPath, 'PUT', { name: 'Studio', capacity: 15 })
const instant = ms => new Date(Date.now() + ms).toISOString()
const slot = { starts_at: instant(3600000), ends_at: instant(7200000) }
const query = new URLSearchParams({ ...slot, capacity: '15' })
const available = () => member.list('/rooms/available', query)
assert.equal((await available())[0].name, 'Studio')
const details = { ...slot, room_id: room.id, title: 'Weekly' }
const series = await member.request('/bookings', 'POST', {
  ...details, recurrence: { frequency: 'weekly', count: 2 },
})
assert.equal(series.length, 2)
assert.equal((await available()).length, 0)
await assert.rejects(member.request('/bookings', 'POST', details, 'overlap'), /overlap/)
await member.request('/bookings/' + series[0].id, 'PUT', { ...details, title: 'Sync' })
await member.request('/bookings/' + series[0].id, 'DELETE')
await admin.request('/bookings/' + series[1].id, 'DELETE')
assert.equal((await member.list('/bookings')).filter(b => b.status === 'cancelled').length, 2)
assert.equal((await available()).length, 1)
await admin.request(roomPath, 'DELETE')

const [active] = await member.list('/rooms')
const [meeting] = await member.request('/bookings', 'POST', {
  room_id: active.id, title: 'Quick sync', starts_at: instant(4000), ends_at: instant(64000),
})
await delay(4500)
const checked = await member.request('/bookings/' + meeting.id + '/check-in', 'POST')
assert.equal(checked.status, 'checked_in')
assert.ok((await member.list('/notifications')).some(n => n.booking_id === meeting.id && n.event === 'checked_in'))
assert.ok((await admin.request('/admin/reports/rooms')).rooms.some(r => r.room_id === room.id))
console.log('Frontend proxy and booking API smoke checks passed.')
