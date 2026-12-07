import { useEffect, useState } from 'react'
import { ArrowDownRight, Search, Sparkles } from 'lucide-react'
import { fetchAlerts, fetchWatches } from '../api/client'
import type { Alert, AlertKind, Watch } from '../api/types'
import {
  formatMoney,
  formatRelativeTime,
  formatShipping,
  pctChange,
} from '../utils/format'

interface Props {
  onSelectListing: (id: number) => void
}

export function AlertsPage({ onSelectListing }: Props) {
  const [alerts, setAlerts] = useState<Alert[]>([])
  const [watches, setWatches] = useState<Watch[]>([])
  const [kind, setKind] = useState<AlertKind | ''>('')
  const [watchId, setWatchId] = useState<number | null>(null)
  const [query, setQuery] = useState('')
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    fetchWatches().then(setWatches)
  }, [])

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    fetchAlerts({ kind, watch_id: watchId, q: query }).then((res) => {
      if (!cancelled) {
        setAlerts(res.items)
        setLoading(false)
      }
    })
    return () => {
      cancelled = true
    }
  }, [kind, watchId, query])

  const watchName = (id: number) => watches.find((w) => w.id === id)?.name ?? `#${id}`

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <h1>Alerty cenowe</h1>
          <p className="muted">Nowe trafienia i spadki cen z aktywnych obserwacji.</p>
        </div>
        <div className="seg-group" role="group" aria-label="Filtr typu alertu">
          <button
            className={kind === '' ? 'seg active' : 'seg'}
            onClick={() => setKind('')}
          >
            Wszystkie
          </button>
          <button
            className={kind === 'drop' ? 'seg active' : 'seg'}
            onClick={() => setKind('drop')}
          >
            Spadki cen
          </button>
          <button
            className={kind === 'new' ? 'seg active' : 'seg'}
            onClick={() => setKind('new')}
          >
            Nowe
          </button>
        </div>
      </div>

      <div className="toolbar">
        <div className="search-box">
          <Search size={14} className="search-ico" />
          <input
            type="search"
            placeholder="Szukaj po tytule lub modelu (np. r640, thinkpad)…"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
        </div>
        <select
          aria-label="Obserwacja"
          value={watchId ?? ''}
          onChange={(e) => setWatchId(e.target.value ? Number(e.target.value) : null)}
        >
          <option value="">Wszystkie obserwacje</option>
          {watches.map((w) => (
            <option key={w.id} value={w.id}>
              {w.name}
            </option>
          ))}
        </select>
      </div>

      {loading ? (
        <div className="empty-box">Ładowanie alertów…</div>
      ) : alerts.length === 0 ? (
        <div className="empty-box">Brak alertów pasujących do wybranych filtrów.</div>
      ) : (
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>Typ</th>
                <th>Oferta</th>
                <th>Źródło / Lokalizacja</th>
                <th className="num">Cena</th>
                <th className="num">Rabat</th>
                <th className="num">Czas</th>
              </tr>
            </thead>
            <tbody>
              {alerts.map((a) => {
                const delta = pctChange(a.price, a.prev_price)
                return (
                  <tr
                    key={a.id}
                    className="clickable-row"
                    onClick={() => onSelectListing(a.listing.id)}
                  >
                    <td>
                      {a.kind === 'drop' ? (
                        <span className="kind-badge drop">
                          <ArrowDownRight size={12} />
                          drop
                        </span>
                      ) : (
                        <span className="kind-badge new">
                          <Sparkles size={12} />
                          new
                        </span>
                      )}
                    </td>
                    <td>
                      <div className="cell-title">{a.listing.title}</div>
                      <div className="cell-sub">
                        <span>{watchName(a.watch_id)}</span>
                        {a.listing.model_key && (
                          <span className="mono model-tag">{a.listing.model_key}</span>
                        )}
                      </div>
                    </td>
                    <td>
                      <div className="cell-source">{a.listing.source}</div>
                      <div className="muted small">{a.listing.location}</div>
                    </td>
                    <td className="num">
                      <div className="mono price-main">{formatMoney(a.price)}</div>
                      {a.prev_price ? (
                        <div className="mono small prev-price">
                          {formatMoney(a.prev_price)} ({delta}%)
                        </div>
                      ) : (
                        <div className="muted small">{formatShipping(a.listing.shipping)}</div>
                      )}
                    </td>
                    <td className="num">
                      {a.listing.discount_pct ? (
                        <span className="discount-badge">
                          -{a.listing.discount_pct.toFixed(0)}%
                        </span>
                      ) : (
                        <span className="muted">—</span>
                      )}
                    </td>
                    <td className="num muted small mono">
                      {formatRelativeTime(a.created_at)}
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}
