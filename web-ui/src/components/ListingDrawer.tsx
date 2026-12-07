import { useEffect, useState } from 'react'
import { ExternalLink, ShieldAlert, ShieldCheck, X } from 'lucide-react'
import { fetchListingDetail } from '../api/client'
import type { ListingDetail } from '../api/types'
import {
  conditionLabel,
  formatMoney,
  formatRelativeTime,
  formatShipping,
} from '../utils/format'
import { PriceChart } from './PriceChart'

interface Props {
  listingId: number | null
  onClose: () => void
}

export function ListingDrawer({ listingId, onClose }: Props) {
  const [detail, setDetail] = useState<ListingDetail | null>(null)
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    if (listingId === null) {
      setDetail(null)
      return
    }
    let cancelled = false
    setLoading(true)
    fetchListingDetail(listingId).then((res) => {
      if (!cancelled) {
        setDetail(res)
        setLoading(false)
      }
    })
    return () => {
      cancelled = true
    }
  }, [listingId])

  useEffect(() => {
    if (listingId === null) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [listingId, onClose])

  if (listingId === null) return null

  return (
    <div className="drawer-backdrop" onClick={onClose}>
      <aside
        className="drawer"
        onClick={(e) => e.stopPropagation()}
        aria-label="Szczegóły oferty"
      >
        <div className="drawer-head">
          <span className="mono muted">#{listingId}</span>
          <button className="icon-btn" onClick={onClose} aria-label="Zamknij">
            <X size={16} />
          </button>
        </div>

        {loading && <div className="drawer-body muted">Ładowanie szczegółów…</div>}

        {!loading && detail && (
          <div className="drawer-body">
            <div className="drawer-source-row">
              <span className="pill">{detail.source}</span>
              {detail.shop && <span className="pill subtle">{detail.shop}</span>}
              <span className="pill subtle">{conditionLabel(detail.condition)}</span>
              {detail.model_key && <span className="mono model-tag">{detail.model_key}</span>}
            </div>

            <h2 className="drawer-title">{detail.title}</h2>

            <div className="drawer-price-box">
              <div>
                <div className="drawer-price mono">{formatMoney(detail.price)}</div>
                <div className="muted small">{formatShipping(detail.shipping)}</div>
              </div>
              {detail.discount_pct !== undefined && detail.discount_pct > 0 && (
                <div className="discount-badge large">
                  -{detail.discount_pct.toFixed(1)}% vs rynek
                </div>
              )}
            </div>

            <dl className="kv-list">
              <dt>Lokalizacja</dt>
              <dd>{detail.location || '—'}</dd>
              <dt>Dodano</dt>
              <dd>{formatRelativeTime(detail.posted_at)}</dd>
              <dt>Tagi</dt>
              <dd>
                {detail.tags.length > 0 ? (
                  <span className="tag-row">
                    {detail.tags.map((t) => (
                      <span key={t} className="pill subtle">
                        {t}
                      </span>
                    ))}
                  </span>
                ) : (
                  'brak'
                )}
              </dd>
            </dl>

            <section className="drawer-section">
              <h3>Historia ceny</h3>
              <PriceChart points={detail.history} />
            </section>

            {detail.seller && (
              <section className="drawer-section">
                <h3>Sprzedawca</h3>
                <div className="seller-card">
                  <div className="seller-head">
                    <strong>{detail.seller.name}</strong>
                    <span className="pill subtle">
                      {detail.seller.business ? 'Firma' : 'Prywatny'}
                    </span>
                  </div>
                  <div className="seller-stats">
                    <span>
                      {(detail.seller.rating ?? 1) >= 0.9 ? (
                        <ShieldCheck size={14} className="inline-icon ok" />
                      ) : (
                        <ShieldAlert size={14} className="inline-icon warn" />
                      )}{' '}
                      {detail.seller.rating !== undefined
                        ? `${Math.round(detail.seller.rating * 100)}% (${detail.seller.ratings ?? 0} ocen)`
                        : 'brak ocen'}
                    </span>
                    <span className="mono">
                      aktywne: {detail.seller.active ?? '?'} · zakończone:{' '}
                      {detail.seller.closed ?? '?'}
                    </span>
                  </div>
                </div>
              </section>
            )}

            <div className="drawer-actions">
              <a
                href={detail.url}
                target="_blank"
                rel="noreferrer"
                className="btn-primary"
              >
                Otwórz w {detail.source}
                <ExternalLink size={14} />
              </a>
            </div>
          </div>
        )}
      </aside>
    </div>
  )
}
