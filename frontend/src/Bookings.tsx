import { useEffect, useState, type FormEvent } from 'react'
import { Icon, RoomArt } from './Art'
import { type Booking, type Client, type Room, type Slot, type User, message } from './api'
import { Confirm, Empty, ErrorBox, Modal, useAction } from './shared'
import { interval, localFields, nextSlot, phase, toSlot, zone, type Fields } from './time'

type Editor = { booking?: Booking; room: Room; slot: Slot }
type Props = {
  api: Client
  user: User
  rooms: Room[]
  bookings: Booking[]
  now: number
  saved: (message: string) => void
  refresh: number
  viewAll?: () => void
}

function Times({ fields, set }: { fields: Fields; set: (value: Fields) => void }) {
  return <>
    <label>Date<input type="date" required max="9998-12-31" value={fields.date}
      onChange={e => set({ ...fields, date: e.target.value })}/></label>
    <label>Start time<input type="time" required value={fields.start}
      onChange={e => set({ ...fields, start: e.target.value })}/></label>
    <label>End time {fields.end && fields.end < fields.start && '(+1 day)'}
      <input type="time" required value={fields.end}
        onChange={e => set({ ...fields, end: e.target.value })}/></label>
  </>
}

function BookingForm({ editor, rooms, api, done, close }: {
  editor: Editor; rooms: Room[]; api: Client; done: (text: string) => void; close: () => void
}) {
  const { room, booking, slot } = editor
  const [fields, set] = useState(() => localFields(slot))
  const [repeat, setRepeat] = useState('')
  const { busy, error, run } = useAction()

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const data = new FormData(e.currentTarget)
    run(async () => {
      const title = String(data.get('title')).trim()
      if (!title) throw new Error('Enter a meeting title.')
      const window = toSlot(fields, slot)
      if (Date.parse(window.starts_at) <= Date.now()) throw new Error('Choose a future start time.')
      const details = { title, room_id: Number(data.get('room')), ...window }
      const conflict = 'This room is unavailable for one or more dates. Choose another time or room.'
      if (booking) {
        await api.request('/bookings/' + booking.id, 'PUT', details, conflict)
        done('Booking updated.')
      } else {
        const recurrence = repeat ? { frequency: repeat, count: Number(data.get('count')) } : undefined
        const created = await api.request<Booking[]>('/bookings', 'POST', { ...details, recurrence }, conflict)
        done(created.length === 1 ? 'Booking confirmed.' : created.length + ' bookings confirmed.')
      }
    })
  }
  const options = rooms.some(r => r.id === room.id) ? rooms : [room, ...rooms]
  return <Modal title={booking ? 'Edit booking' : 'Book a room'} close={() => !busy && close()}>
    <form onSubmit={submit} className="stack">
      <label>Meeting title<input name="title" placeholder="e.g. Design review" required autoFocus
        maxLength={150} defaultValue={booking?.title}/></label>
      <label>Room<select name="room" defaultValue={room.id}>
        {options.map(r => <option key={r.id} value={r.id}>{r.name} · {r.capacity} seats</option>)}
      </select></label>
      <div className="times"><Times fields={fields} set={set}/></div>
      <small>Local time · {zone}</small>
      {booking ? booking.series_id && <p>Only this occurrence will change.</p> :
        <div className="repeat">
          <label>Repeat<select value={repeat} onChange={e => setRepeat(e.target.value)}>
            <option value="">Does not repeat</option>
            <option value="daily">Daily</option><option value="weekly">Weekly</option>
          </select></label>
          {repeat && <label>Occurrences<input name="count" type="number" min="2" max="52" defaultValue="2" required/></label>}
        </div>}
      {repeat && <small>Includes the first meeting. Local time may shift with daylight saving.
        If any date conflicts, the entire series is declined.</small>}
      <ErrorBox error={error}/>
      <div className="actions">
        <button type="button" disabled={busy} onClick={close}>Cancel</button>
        <button className="primary" disabled={busy}>{busy ? 'Saving…' : booking ? 'Save changes' : 'Confirm booking'}</button>
      </div>
    </form>
  </Modal>
}

function Finder({ api, refresh, book }: {
  api: Client; refresh: number; book: (editor: Editor) => void
}) {
  const [search, setSearch] = useState(() => ({ slot: nextSlot(), capacity: '' }))
  const [fields, set] = useState(() => localFields(search.slot))
  const [capacity, setCapacity] = useState('')
  const [result, setResult] = useState<Room[]>()
  const [error, setError] = useState('')
  const [invalid, setInvalid] = useState('')
  useEffect(() => {
    let active = true
    const params = new URLSearchParams(search.slot)
    if (search.capacity) params.set('capacity', search.capacity)
    setResult(undefined)
    setError('')
    api.list<Room>('/rooms/available', params).then(
      rooms => { if (active) setResult(rooms) },
      e => { if (active) setError(message(e)) },
    )
    return () => { active = false }
  }, [api, search, refresh])

  function submit(e: FormEvent) {
    e.preventDefault()
    try {
      setSearch({ slot: toSlot(fields), capacity })
      setInvalid('')
    } catch (err) { setInvalid(message(err)) }
  }

  return <>
    <form className="panel finder" onSubmit={submit}>
      <Times fields={fields} set={set}/>
      <label>Min. seats<input type="number" min="1" max="10000" placeholder="Any"
        value={capacity} onChange={e => setCapacity(e.target.value)}/></label>
      <button className="primary"><Icon name="search"/>Search</button>
    </form>
    <ErrorBox error={invalid}/>
    <section>
      <div className="section-title">
        <h2>Available rooms {result && <span className="count">{result.length}</span>}</h2>
        <small>{interval(search.slot)}{search.capacity && ' · ' + search.capacity + '+ seats'}</small>
      </div>
      <ErrorBox error={error} retry={() => setSearch({ ...search })}/>
      {!result && !error && <Empty>Checking availability…</Empty>}
      {result?.length === 0 && <Empty>No matching rooms. Try a different time or fewer seats.</Empty>}
      <div className="cards">
        {result?.map(room => <article className="panel card" key={room.id}>
          <div className="picture">
            <RoomArt id={room.id}/>
            <span className="badge green">Available</span>
          </div>
          <div className="between">
            <div><h3>{room.name}</h3>
              <small className="inline"><Icon name="people" size={16}/>{room.capacity} {room.capacity === 1 ? 'seat' : 'seats'}</small>
            </div>
            <button className="soft" onClick={() => book({ room, slot: search.slot })}>
              Book room<Icon name="arrow" size={16}/>
            </button>
          </div>
        </article>)}
      </div>
    </section>
  </>
}

const statuses = { checked_in: 'Checked in', confirmed: 'Confirmed', cancelled: 'Cancelled', released: 'Released' }
export function Bookings({ api, refresh, rooms, bookings, now, user, saved, viewAll }: Props) {
  const [editor, edit] = useState<Editor>()
  const [confirm, ask] = useState<{ booking: Booking; cancel: boolean }>()
  const [history, setHistory] = useState(false)
  const [limit, setLimit] = useState(20)
  const past = history && !viewAll
  const rows = bookings.filter(b => (phase(b, now) === 'past') === past)
  if (!past) rows.sort((a, b) => Date.parse(a.starts_at) - Date.parse(b.starts_at))
  const names = new Map(rooms.map(room => [room.id, room]))

  function done(text: string) {
    edit(undefined)
    ask(undefined)
    saved(text)
  }
  return <>
    {viewAll && <Finder api={api} refresh={refresh} book={edit}/>}
    <section>
      {viewAll ? <div className="between section-title">
        <h2>Upcoming bookings</h2>
        <button className="link" onClick={viewAll}>View all<Icon name="arrow" size={16}/></button>
      </div> : <div className="tabs">
        {['Upcoming', 'History'].map((name, i) => <button key={name} aria-pressed={past === Boolean(i)}
          onClick={() => { setHistory(Boolean(i)); setLimit(20) }}>{name}</button>)}
      </div>}
      {!rows.length && <Empty>{past ? 'No past bookings yet.' : 'No upcoming bookings.'}</Empty>}
      {!!rows.length && <div className="panel">
        {rows.slice(0, viewAll ? 3 : limit).map(b => {
          const room = names.get(b.room_id)
          const changeable = b.status === 'confirmed' && phase(b, now) === 'upcoming'
          const live = b.status === 'confirmed' && phase(b, now) === 'live'
          const date = new Date(b.starts_at)
          return <article className="row" key={b.id}>
            <div className="date-block" aria-hidden="true">
              {date.toLocaleString('en-US', { month: 'short' })}<strong>{date.getDate()}</strong>
            </div>
            <div className="grow">
              <h3>{b.title} {b.series_id && <span title="Recurring booking" aria-label="Recurring"><Icon name="repeat" size={16}/></span>}</h3>
              <small>{room?.name ?? 'Room #' + b.room_id} · {interval(b)}</small>
              <small>Booking #{b.id}{user.admin && (b.user_id === user.id ? ' · You' : ' · User #' + b.user_id)}</small>
            </div>
            <span className={'badge ' + (past ? '' : 'green')}>{statuses[b.status]}</span>
            {changeable && <div className="inline">
              <button disabled={!room} onClick={() => room && edit({ room, slot: b, booking: b })}>Edit</button>
              <button className="negative" onClick={() => ask({ booking: b, cancel: true })}>Cancel</button>
            </div>}
            {live && <button className="primary" onClick={() => ask({ booking: b, cancel: false })}>Check in</button>}
          </article>
        })}
      </div>}
      {!viewAll && rows.length > limit && <button className="more" onClick={() => setLimit(limit + 20)}>Show more</button>}
    </section>
    {editor && <BookingForm editor={editor} rooms={rooms} api={api} close={() => edit(undefined)} done={done}/>}
    {confirm && <Confirm title={confirm.cancel ? 'Cancel booking?' : 'Check in?'}
      detail={confirm.booking.title + ' · ' + interval(confirm.booking) +
        (confirm.cancel && confirm.booking.series_id ? '. Only this occurrence will be cancelled.' : '')}
      label={confirm.cancel ? 'Cancel booking' : 'Check in'} danger={confirm.cancel} close={() => ask(undefined)}
      action={async () => {
        const path = '/bookings/' + confirm.booking.id
        if (confirm.cancel) await api.request(path, 'DELETE')
        else await api.request(path + '/check-in', 'POST', undefined, 'Check-in is closed. Refresh your bookings.')
        done(confirm.cancel ? 'Booking cancelled.' : 'Checked in.')
      }}/>}
  </>
}
