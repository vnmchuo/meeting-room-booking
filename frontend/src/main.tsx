import { useEffect, useState, type FormEvent } from 'react'
import { createRoot } from 'react-dom/client'
import { Brand, Icon, RoomArt, type IconName } from './Art'
import { Rooms, Reports } from './Admin'
import { Bookings } from './Bookings'
import { client, message, type Client, type Booking, type Notice, type Room, type User } from './api'
import { Empty, ErrorBox, useAction } from './shared'
import { when, zone } from './time'
import './styles.css'

type Session = { api: Client; user: User }

function Login({ start, expired, end }: {
  start: (s: Session) => void; expired: boolean; end: (api: Client) => void
}) {
  const { busy, error, run } = useAction()
  const [show, setShow] = useState(false)

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const data = new FormData(e.currentTarget)
    run(async () => {
      const password = String(data.get('password'))
      if (new TextEncoder().encode(password).length > 72) throw new Error('Password exceeds 72 bytes.')
      const { token } = await client().request<{ token: string }>('/login', 'POST', {
        email: String(data.get('email')).trim(), password,
      })
      const api = client(token, () => end(api))
      const user = await api.request<User>('/me')
      start({ user, api })
    })
  }
  return <main className="login">
    <div className="welcome">
      <Brand/>
      <form className="stack" onSubmit={submit}>
        <div><h1>Welcome back</h1><p>Sign in to book and manage meeting rooms.</p></div>
        <label>Email address<input type="email" autoComplete="username" name="email" placeholder="you@company.com"
          required maxLength={254}/></label>
        <div className="password-field">
          <label htmlFor="password">Password</label>
          <div className="password">
            <input id="password" type={show ? 'text' : 'password'} name="password" required autoComplete="current-password"
              placeholder="Enter your password"/>
            <button type="button" className="link" onClick={() => setShow(!show)}>{show ? 'Hide' : 'Show'}</button>
          </div>
        </div>
        <ErrorBox error={error || (expired ? 'Session expired. Sign in again.' : '')}/>
        <button className="primary" disabled={busy}>{busy ? 'Signing in…' : 'Sign in'}<Icon name="arrow"/></button>
      </form>
      <small className="inline"><Icon name="globe" size={16}/>Local time · {zone}</small>
    </div>
    <div className="splash"><RoomArt id={1}/></div>
  </main>
}

const events = {
  created: 'Booking confirmed', updated: 'Booking updated', cancelled: 'Booking cancelled',
  checked_in: 'Checked in', released: 'Room released', reminder: 'Meeting reminder',
}

function Inbox({ notices }: { notices: Notice[] }) {
  const [limit, setLimit] = useState(20)
  if (!notices.length) return <Empty>Booking updates and reminders will appear here.</Empty>
  return <>
    <div className="panel">{notices.slice(0, limit).map(item => <article key={item.id} className="row">
      <div className="tile"><Icon name={item.event === 'reminder' ? 'clock' : 'bell'}/></div>
      <div className="grow">
        <h3>{events[item.event]}</h3>
        <small>Booking #{item.booking_id} · {when(item.starts_at)}</small>
      </div>
      <small>Received {when(item.created_at)}</small>
    </article>)}</div>
    {notices.length > limit && <button className="more" onClick={() => setLimit(limit + 20)}>Show more</button>}
  </>
}

function useList<T>(api: Client, path: string, refresh: number) {
  const [items, setItems] = useState<T[]>()
  const [error, setError] = useState('')
  useEffect(() => {
    let active = true
    setError('')
    api.list<T>(path).then(
      value => { if (active) setItems(value) },
      e => { if (active) setError(message(e)) },
    )
    return () => { active = false }
  }, [api, path, refresh])
  return { items, error }
}

const pages = {
  search: 'Find a room', calendar: 'My bookings', bell: 'Notifications',
  rooms: 'Manage rooms', chart: 'Utilization',
} satisfies Partial<Record<IconName, string>>
type Page = keyof typeof pages

function Dashboard({ session, logout }: { session: Session; logout: () => void }) {
  const { user, api } = session
  const [page, setPage] = useState<Page>('search')
  const [mobile, setMobile] = useState(false)
  const [refresh, setRefresh] = useState(0)
  const [tick, setTick] = useState(0)
  const [now, setNow] = useState(Date.now)
  const [success, setSuccess] = useState('')
  const [seen, setSeen] = useState(0)

  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 5000)
    const poll = () => {
      if (!document.hidden) {
        setTick(value => value + 1)
        setNow(Date.now())
      }
    }
    const updates = setInterval(poll, 30000)
    document.addEventListener('visibilitychange', poll)
    return () => {
      clearInterval(timer)
      clearInterval(updates)
      document.removeEventListener('visibilitychange', poll)
    }
  }, [])
  useEffect(() => {
    if (!success) return
    const timer = setTimeout(() => setSuccess(''), 4500)
    return () => clearTimeout(timer)
  }, [success])

  const rooms = useList<Room>(api, '/rooms', refresh + tick)
  const bookings = useList<Booking>(api, '/bookings', refresh + tick)
  const inbox = useList<Notice>(api, '/notifications', refresh + tick)
  const latest = inbox.items?.[0]?.id ?? 0
  useEffect(() => { if (page === 'bell') setSeen(latest) }, [page, latest])

  function navigate(next: Page) {
    setPage(next)
    setMobile(false)
    window.scrollTo(0, 0)
  }
  function reload() { setRefresh(value => value + 1) }
  function saved(text: string) {
    setSuccess(text)
    reload()
  }

  const titles = user.admin ? { ...pages, calendar: 'All bookings' } : pages
  function content() {
    if (page === 'chart' && user.admin) return <Reports api={api} refresh={refresh}/>
    if (page === 'bell') return <>
      <ErrorBox error={inbox.error} retry={reload}/>
      {inbox.items ? <Inbox notices={inbox.items}/> : !inbox.error && <Empty>Loading notifications…</Empty>}
    </>
    if (!rooms.items) return rooms.error
      ? <ErrorBox error={rooms.error} retry={reload}/> : <Empty>Loading rooms…</Empty>
    if (page === 'rooms' && user.admin) return <>
      <ErrorBox error={rooms.error} retry={reload}/>
      <Rooms api={api} rooms={rooms.items} saved={saved}/>
    </>
    return <>
      <ErrorBox error={rooms.error || bookings.error} retry={reload}/>
      {bookings.items ? <Bookings key={page} api={api} user={user} rooms={rooms.items} bookings={bookings.items}
        now={now} refresh={refresh} saved={saved} viewAll={page === 'search' ? () => navigate('calendar') : undefined}/>
        : !bookings.error && <Empty>Loading bookings…</Empty>}
    </>
  }

  function link(key: Page) {
    return <button aria-current={key === page ? 'page' : undefined} onClick={() => navigate(key)}>
      <Icon name={key}/>{titles[key]}
      {key === 'bell' && latest > seen && <span className="dot" aria-label="New notifications"/>}
    </button>
  }
  return <div className="shell">
    <aside>
      <div className="between">
        <Brand/>
        <button className="icon mobile" aria-label="Navigation" aria-expanded={mobile}
          onClick={() => setMobile(!mobile)}><Icon name={mobile ? 'close' : 'menu'}/></button>
      </div>
      <div className={'navigation' + (mobile ? ' open' : '')}>
        <nav aria-label="Main">
          <div className="eyebrow">Workspace</div>
          {link('search')}{link('calendar')}{link('bell')}
          {user.admin && <><div className="eyebrow">Administration</div>{link('rooms')}{link('chart')}</>}
        </nav>
        <div className="profile">
          <div className="avatar">{user.email[0].toUpperCase()}</div>
          <div className="grow"><strong title={user.email}>{user.email}</strong><small>{user.admin ? 'Admin' : 'Member'}</small></div>
          <button className="icon" aria-label="Sign out" title="Sign out" onClick={logout}><Icon name="logout"/></button>
        </div>
      </div>
    </aside>
    <main className="content">
      <header className="between">
        <h1>{titles[page]}</h1>
        <div className="inline">
          <small className="inline"><Icon name="globe" size={16}/>{zone}</small>
          <button className="icon" aria-label="Refresh" title="Refresh" onClick={reload}><Icon name="refresh"/></button>
        </div>
      </header>
      {success && <div className="success" role="status"><Icon name="check"/>{success}</div>}
      {content()}
    </main>
  </div>
}

function App() {
  const [session, setSession] = useState<Session>()
  const [expired, setExpired] = useState(false)
  // Ignore late 401 responses from an earlier signed-out session.
  if (!session) return <Login expired={expired} start={setSession}
    end={api => {
      setSession(current => current?.api === api ? undefined : current)
      setExpired(true)
    }}/>
  return <Dashboard session={session} logout={() => { setSession(undefined); setExpired(false) }}/>
}

createRoot(document.getElementById('root')!).render(<App/>)
