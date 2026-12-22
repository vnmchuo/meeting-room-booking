export type User = { id: number; email: string; admin: boolean }
export type Room = { id: number; name: string; capacity: number; active: boolean }
export type Slot = { starts_at: string; ends_at: string }
export type Booking = Slot & {
  id: number
  user_id: number
  title: string
  room_id: number
  status: 'confirmed' | 'cancelled' | 'checked_in' | 'released'
  series_id?: string
}
export type Notice = {
  id: number
  event: 'created' | 'updated' | 'cancelled' | 'checked_in' | 'released' | 'reminder'
  booking_id: number
  created_at: string
  starts_at: string
}
export type Usage = { room_id: number; name: string; utilization_percent: number; no_shows: number }
export type Report = { from: string; to: string; rooms: Usage[] }

export function message(error: unknown) {
  return error instanceof Error ? error.message : 'Something went wrong. Please try again.'
}

export function client(token = '', expired?: () => void) {
  async function request<T>(path: string, method = 'GET', body?: object, conflict?: string): Promise<T> {
    const headers = new Headers()
    if (token) headers.set('Authorization', 'Bearer ' + token)
    if (body) headers.set('Content-Type', 'application/json')
    const uncertain = method !== 'GET' && path !== '/login'
      ? ' Check ' + (path.startsWith('/rooms') ? 'rooms' : 'bookings') + ' before retrying.'
      : ''
    let response: Response
    try {
      response = await fetch('/api' + path, {
        method, headers, body: JSON.stringify(body), signal: AbortSignal.timeout(22000),
      })
    } catch {
      throw new Error('Could not reach the booking service.' + uncertain)
    }
    if (response.status === 401) {
      if (token) expired?.()
      throw new Error(token ? 'Session expired. Please sign in again.' : 'Incorrect email or password.')
    }
    if (response.status === 429) throw new Error('Too many sign-in attempts. Try again in 30 seconds.')
    if (response.status === 403) throw new Error('You do not have permission to do that.')
    if (response.status === 404) throw new Error('This item is no longer available. Refresh and try again.')
    if (response.status === 409) throw new Error(conflict || 'The reservation has changed. Refresh and try again.')
    if (response.status === 400) throw new Error('Check your entries and try again.')
    if (!response.ok) throw new Error('The service could not complete the request.' + uncertain)
    const result = await response.json().catch(() => null)
    if (!result || typeof result !== 'object' || !('data' in result)) throw new Error('Unexpected response.' + uncertain)
    return result.data
  }

  // The API has no date or status filters. Fetch all pages so the nearest
  // meeting isn't hidden behind a long future series in descending history.
  async function list<T>(path: string, query = new URLSearchParams()): Promise<T[]> {
    const items: T[] = []
    const params = new URLSearchParams(query)
    params.set('limit', '100')
    for (let offset = 0; offset <= 1000000; offset += 100) {
      params.set('offset', String(offset))
      const page = await request<T[] | null>(path + '?' + params)
      if (!page) return items
      items.push(...page)
      if (page.length < 100) return items
    }
    throw new Error('Too many results to display.')
  }

  return { request, list }
}

export type Client = ReturnType<typeof client>
