import type { Condition, Money } from '../api/types'

export function formatMoney(m: Money | null | undefined): string {
  if (!m) return '—'
  const major = m.minor / 100
  const hasDecimals = m.minor % 100 !== 0
  const formatted = new Intl.NumberFormat('pl-PL', {
    minimumFractionDigits: hasDecimals ? 2 : 0,
    maximumFractionDigits: 2,
  }).format(major)

  if (m.currency === 'PLN') return `${formatted} zł`
  return `${formatted} ${m.currency}`
}

export function formatShipping(ship: Money | null | undefined): string {
  if (ship === undefined || ship === null) return 'wysyłka ?'
  if (ship.minor === 0) return 'darmowa wysyłka'
  return `+ ${formatMoney(ship)} dostawa`
}

export function formatRelativeTime(iso?: string): string {
  if (!iso) return '—'
  const diffSec = Math.max(0, Math.floor((Date.now() - new Date(iso).getTime()) / 1000))
  if (diffSec < 60) return `${diffSec}s temu`
  const min = Math.floor(diffSec / 60)
  if (min < 60) return `${min} min temu`
  const hrs = Math.floor(min / 60)
  if (hrs < 24) return `${hrs} godz. temu`
  const days = Math.floor(hrs / 24)
  return `${days} d temu`
}

export function conditionLabel(c: Condition): string {
  switch (c) {
    case 'new':
      return 'nowy'
    case 'used':
      return 'używany'
    case 'refurbished':
      return 'odnowiony'
    case 'damaged':
      return 'uszkodzony'
    default:
      return 'brak info'
  }
}

export function pctChange(curr: Money, prev?: Money | null): number | null {
  if (!prev || prev.minor <= 0) return null
  return Math.round(((curr.minor - prev.minor) / prev.minor) * 100)
}
