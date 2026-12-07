export interface Money {
  minor: number
  currency: string
}

export interface Seller {
  id: string
  name: string
  url?: string
  since?: string
  business: boolean
  active?: number
  closed?: number
  rating?: number // 0..1
  ratings?: number
}

export type Condition = 'new' | 'used' | 'refurbished' | 'damaged' | ''

export interface Listing {
  id: number
  source: string
  title: string
  url: string
  image_url?: string
  price: Money
  shipping?: Money | null
  condition: Condition
  location: string
  shop?: string
  posted_at?: string
  tags: string[]
  model_key?: string
  discount_pct?: number
  seller?: Seller
}

export interface PricePoint {
  price: Money
  seen_at: string
}

export interface ListingDetail extends Listing {
  history: PricePoint[]
}

export interface Watch {
  id: number
  name: string
  terms: string
  min_price?: Money | null
  max_price?: Money | null
  incl_shipping: boolean
  skip_tags: string[]
  only_models: string[]
  exclude_models: string[]
  min_discount: number
  max_parts_pct: number
  sources: string[]
  enabled: boolean
}

export type AlertKind = 'new' | 'drop'

export interface Alert {
  id: number
  watch_id: number
  kind: AlertKind
  price: Money
  prev_price?: Money | null
  created_at: string
  listing: Listing
}

export interface SourceStatus {
  name: string
  enabled: boolean
  reason?: string
  last_run?: string
  listings_24h?: number
  last_error?: string
}

export interface Paginated<T> {
  items: T[]
  total: number
  page: number
  per_page: number
}
