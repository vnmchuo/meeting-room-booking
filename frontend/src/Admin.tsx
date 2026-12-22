import { useEffect, useState } from 'react'
import { Icon } from './Art'
import { type Client, type Report, type Room, message } from './api'
import { Confirm, Empty, ErrorBox, Modal, useAction } from './shared'
import { dateLabel } from './time'

function RoomForm({ room, api, close, done }: {
  room?: Room; api: Client; close: () => void; done: (text: string) => void
}) {
  const { busy, error, run } = useAction()
  return <Modal title={room ? 'Edit room' : 'Add room'} close={() => !busy && close()}>
    <form className="stack" onSubmit={e => {
      e.preventDefault()
      const data = new FormData(e.currentTarget)
      run(async () => {
        const name = String(data.get('name')).trim()
        if (!name) throw new Error('Enter a room name.')
        await api.request(room ? '/rooms/' + room.id : '/rooms', room ? 'PUT' : 'POST',
          { name, capacity: Number(data.get('capacity')) }, 'That name is already in use or reserved by a retired room.')
        done(room ? 'Room updated.' : 'Room added.')
      })
    }}>
      <label>Room name<input name="name" autoFocus required maxLength={100} defaultValue={room?.name}/></label>
      <label>Capacity<input name="capacity" type="number" required min="1" max="10000" defaultValue={room?.capacity}/></label>
      <ErrorBox error={error}/>
      <div className="actions">
        <button disabled={busy} type="button" onClick={close}>Cancel</button>
        <button className="primary" disabled={busy}>{busy ? 'Saving…' : 'Save room'}</button>
      </div>
    </form>
  </Modal>
}

export function Rooms({ api, rooms, saved }: { api: Client; rooms: Room[]; saved: (text: string) => void }) {
  const [editing, edit] = useState<Room | 'new'>()
  const [retiring, retire] = useState<Room>()
  function done(text: string) {
    edit(undefined)
    retire(undefined)
    saved(text)
  }
  return <>
    <div className="section-title between">
      <h2>Active rooms <span className="count">{rooms.length}</span></h2>
      <button className="primary" onClick={() => edit('new')}><Icon name="plus"/>Add room</button>
    </div>
    {!rooms.length ? <Empty>Add your first room to start taking bookings.</Empty> :
      <div className="panel">{rooms.map(r => <article className="row" key={r.id}>
        <div className="tile"><Icon name="rooms"/></div>
        <div className="grow"><h3>{r.name}</h3><small>Capacity · {r.capacity}</small></div>
        <div className="inline">
          <button onClick={() => edit(r)}>Edit</button>
          <button className="negative" onClick={() => retire(r)}>Retire</button>
        </div>
      </article>)}</div>}
    {editing && <RoomForm room={editing === 'new' ? undefined : editing} api={api} close={() => edit(undefined)} done={done}/>}
    {retiring && <Confirm title="Retire room?" danger label="Retire room" close={() => retire(undefined)}
      detail={retiring.name + ' will leave search results. History stays available and the name remains reserved.'}
      action={async () => {
        await api.request('/rooms/' + retiring.id, 'DELETE', undefined, 'This room still has active or future bookings.')
        done('Room retired.')
      }}/>}
  </>
}

export function Reports({ api, refresh }: { api: Client; refresh: number }) {
  const [offset, setOffset] = useState(0)
  const [attempt, retry] = useState(0)
  const [report, setReport] = useState<Report>()
  const [error, setError] = useState('')
  useEffect(() => {
    let active = true
    setError('')
    setReport(undefined)
    api.request<Report>('/admin/reports/rooms?limit=21&offset=' + offset).then(
      data => { if (active) setReport(data) },
      e => { if (active) setError(message(e)) },
    )
    return () => { active = false }
  }, [api, refresh, offset, attempt])
  if (error) return <ErrorBox error={error} retry={() => retry(attempt + 1)}/>
  if (!report) return <Empty>Loading report…</Empty>
  return <>
    <div className="section-title">
      <h2>Last 30 days</h2>
      <small>{dateLabel(report.from)} – {dateLabel(report.to)}</small>
    </div>
    <div className="panel">
      {!report.rooms.length && <Empty>No rooms to report.</Empty>}
      {report.rooms.slice(0, 20).map(r => <article className="row usage" key={r.room_id}>
        <h3>{r.name}</h3>
        <div>
          <strong>{Number(r.utilization_percent.toFixed(3))}%</strong> utilized
          <progress aria-label={r.name + ' utilization'} value={r.utilization_percent} max="100"/>
        </div>
        <span>{r.no_shows} no-show{r.no_shows === 1 ? '' : 's'}</span>
      </article>)}
    </div>
    {(offset > 0 || report.rooms.length > 20) && <div className="actions">
      <button disabled={!offset} onClick={() => setOffset(offset - 20)}>Previous</button>
      <button disabled={report.rooms.length <= 20} onClick={() => setOffset(offset + 20)}>Next</button>
    </div>}
    <p>Includes retired rooms. Utilization estimates the share of 720 hours reserved by checked-in meetings.
      No-shows count automatically released bookings.</p>
  </>
}
