import {
  MOCK_ALERTS,
  MOCK_HISTORIES,
  MOCK_LISTINGS,
  MOCK_SOURCES,
  MOCK_WATCHES,
} from './mock'
import type {
  Alert,
  AlertKind,
  Condition,
  Listing,
  ListingDetail,
  Paginated,
  SourceStatus,
  Watch,
} from './types'

export type DataMode = 'mock' | 'live'

let currentMode: DataMode = 'mock'
const listeners = new Set<(m: DataMode) => void>()

export function getDataMode(): DataMode {
  return currentMode
}

export function subscribeDataMode(fn: (m: DataMode) => void): () => void {
  listeners.add(fn)
  return () => listeners.delete(fn)
}

function setMode(m: DataMode) {
  if (currentMode !== m) {
    currentMode = m
    listeners.forEach((fn) => fn(m))
  }
}

// Mutable in-memory mock state so toggles / creating watches feel real
let mockWatches = [...MOCK_WATCHES]

async function tryFetch<T>(path: string, init?: RequestInit): Promise<T | null> {
  try {
    const res = await fetch(`/api/v1${path}`, {
      headers: { 'Content-Type': 'application/json' },
      ...init,
    })
    if (!res.ok) return null
    const ct = res.headers.get('content-type') ?? ''
    if (!ct.includes('application/json')) return null
    const data = (await res.json()) as T
    setMode('live')
    return data
  } catch {
    setMode('mock')
    return null
  }
}

export interface AlertsParams {
  kind?: AlertKind | ''
  watch_id?: number | null
  q?: string
}

export async function fetchAlerts(params: AlertsParams = {}): Promise<Paginated<Alert>> {
  const qs = new URLSearchParams()
  if (params.kind) qs.set('kind', params.kind)
  if (params.watch_id) qs.set('watch_id', String(params.watch_id))

  const live = await tryFetch<Paginated<Alert>>(`/alerts?${qs.toString()}`)
  if (live) return live

  let items = [...MOCK_ALERTS]
  if (params.kind) items = items.filter((a) => a.kind === params.kind)
  if (params.watch_id) items = items.filter((a) => a.watch_id === params.watch_id)
  if (params.q?.trim()) {
    const needle = params.q.toLowerCase()
    items = items.filter(
      (a) =>
        a.listing.title.toLowerCase().includes(needle) ||
        (a.listing.model_key ?? '').toLowerCase().includes(needle)
    )
  }
  return { items, total: items.length, page: 1, per_page: 50 }
}

export interface ListingsParams {
  q?: string
  source?: string
  condition?: Condition | ''
  pl_only?: boolean
  hide_secondhand?: boolean
  sort?: 'discount' | 'price' | '-price' | '-posted'
}

export async function fetchListings(params: ListingsParams = {}): Promise<Paginated<Listing>> {
  const qs = new URLSearchParams()
  if (params.q) qs.set('q', params.q)
  if (params.source) qs.set('source', params.source)
  if (params.condition) qs.set('condition', params.condition)
  if (params.pl_only) qs.set('pl_only', '1')
  if (params.hide_secondhand) qs.set('hide_secondhand', '1')
  if (params.sort) qs.set('sort', params.sort)

  const live = await tryFetch<Paginated<Listing>>(`/listings?${qs.toString()}`)
  if (live) return live

  let items = [...MOCK_LISTINGS]
  if (params.q?.trim()) {
    const needle = params.q.toLowerCase()
    items = items.filter(
      (l) =>
        l.title.toLowerCase().includes(needle) ||
        (l.model_key ?? '').toLowerCase().includes(needle) ||
        l.location.toLowerCase().includes(needle)
    )
  }
  if (params.source) items = items.filter((l) => l.source === params.source)
  if (params.condition) items = items.filter((l) => l.condition === params.condition)
  if (params.hide_secondhand) items = items.filter((l) => l.condition === 'new')
  if (params.pl_only) items = items.filter((l) => !l.location.includes('DE'))

  switch (params.sort) {
    case 'price':
      items.sort((a, b) => a.price.minor - b.price.minor)
      break
    case '-price':
      items.sort((a, b) => b.price.minor - a.price.minor)
      break
    case '-posted':
      items.sort(
        (a, b) =>
          new Date(b.posted_at ?? 0).getTime() - new Date(a.posted_at ?? 0).getTime()
      )
      break
    case 'discount':
    default:
      items.sort((a, b) => (b.discount_pct ?? 0) - (a.discount_pct ?? 0))
      break
  }

  return { items, total: items.length, page: 1, per_page: 50 }
}

export async function fetchListingDetail(id: number): Promise<ListingDetail | null> {
  const live = await tryFetch<ListingDetail>(`/listings/${id}`)
  if (live) return live

  const found = MOCK_LISTINGS.find((l) => l.id === id)
  if (!found) return null
  const history = MOCK_HISTORIES[id] ?? [
    { price: found.price, seen_at: found.posted_at ?? new Date().toISOString() },
  ]
  return { ...found, history }
}

export async function fetchWatches(): Promise<Watch[]> {
  const live = await tryFetch<Paginated<Watch>>('/watches')
  if (live) return live.items
  return [...mockWatches]
}

export async function toggleWatch(id: number): Promise<Watch | null> {
  const live = await tryFetch<Watch>(`/watches/${id}/toggle`, { method: 'POST' })
  if (live) return live

  mockWatches = mockWatches.map((w) => (w.id === id ? { ...w, enabled: !w.enabled } : w))
  return mockWatches.find((w) => w.id === id) ?? null
}

export async function runWatchNow(id: number): Promise<boolean> {
  const live = await tryFetch<unknown>(`/watches/${id}/run`, { method: 'POST' })
  if (live !== null) return true
  return true
}

export async function createWatch(input: {
  name: string
  terms: string
  max_price_pln?: number
  min_discount?: number
}): Promise<Watch> {
  const payload = {
    name: input.name,
    terms: input.terms,
    min_price: null,
    max_price: input.max_price_pln ? { minor: input.max_price_pln * 100, currency: 'PLN' } : null,
    incl_shipping: true,
    skip_tags: ['accessory', 'broken', 'suspect'],
    only_models: [],
    exclude_models: [],
    min_discount: input.min_discount ?? 10,
    max_parts_pct: 0,
    sources: [],
    enabled: true,
  }

  const live = await tryFetch<Watch>('/watches', {
    method: 'POST',
    body: JSON.stringify(payload),
  })
  if (live) return live

  const created: Watch = {
    id: Math.max(0, ...mockWatches.map((w) => w.id)) + 1,
    ...payload,
  }
  mockWatches = [created, ...mockWatches]
  return created
}

export async function fetchSources(): Promise<SourceStatus[]> {
  const live = await tryFetch<Paginated<SourceStatus>>('/sources')
  if (live) return live.items
  return [...MOCK_SOURCES]
}
