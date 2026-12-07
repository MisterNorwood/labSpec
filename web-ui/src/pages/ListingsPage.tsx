import { useEffect, useState } from 'react'
import { Search } from 'lucide-react'
import { fetchListings, type ListingsParams } from '../api/client'
import type { Condition, Listing } from '../api/types'
import { conditionLabel, formatMoney, formatRelativeTime, formatShipping } from '../utils/format'

interface Props {
  onSelectListing: (id: number) => void
}

export function ListingsPage({ onSelectListing }: Props) {
  const [items, setItems] = useState<Listing[]>([])
  const [loading, setLoading] = useState(true)
  const [q, setQ] = useState('')
  const [source, setSource] = useState('')
  const [condition, setCondition] = useState<Condition | ''>('')
  const [plOnly, setPlOnly] = useState(false)
  const [hideSecondhand, setHideSecondhand] = useState(false)
  const [sort, setSort] = useState<ListingsParams['sort']>('discount')

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    fetchListings({
      q,
      source,
      condition,
      pl_only: plOnly,
      hide_secondhand: hideSecondhand,
      sort,
    }).then((res) => {
      if (!cancelled) {
        setItems(res.items)
        setLoading(false)
      }
    })
    return () => {
      cancelled = true
    }
  }, [q, source, condition, plOnly, hideSecondhand, sort])

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <h1>Oferty</h1>
          <p className="muted">Znormalizowany katalog ogłoszeń ze wszystkich źródeł.</p>
        </div>
        <span className="mono muted small">{items.length} wyników</span>
      </div>

      <div className="toolbar wrap">
        <div className="search-box">
          <Search size={14} className="search-ico" />
          <input
            type="search"
            placeholder="Filtruj oferty…"
            value={q}
            onChange={(e) => setQ(e.target.value)}
          />
        </div>

        <select value={source} onChange={(e) => setSource(e.target.value)} aria-label="Źródło">
          <option value="">Wszystkie źródła</option>
          <option value="olx.pl">olx.pl</option>
          <option value="allegrolokalnie.pl">allegrolokalnie.pl</option>
          <option value="ceneo.pl">ceneo.pl</option>
          <option value="pepper.pl">pepper.pl</option>
        </select>

        <select
          value={condition}
          onChange={(e) => setCondition(e.target.value as Condition | '')}
          aria-label="Stan"
        >
          <option value="">Dowolny stan</option>
          <option value="new">Nowy</option>
          <option value="used">Używany</option>
          <option value="refurbished">Odnowiony</option>
        </select>

        <select
          value={sort}
          onChange={(e) => setSort(e.target.value as ListingsParams['sort'])}
          aria-label="Sortowanie"
        >
          <option value="discount">Sortuj: największy rabat</option>
          <option value="price">Sortuj: cena rosnąco</option>
          <option value="-price">Sortuj: cena malejąco</option>
          <option value="-posted">Sortuj: najnowsze</option>
        </select>

        <label className="chk-label">
          <input
            type="checkbox"
            checked={plOnly}
            onChange={(e) => setPlOnly(e.target.checked)}
          />
          Tylko PL
        </label>
        <label className="chk-label">
          <input
            type="checkbox"
            checked={hideSecondhand}
            onChange={(e) => setHideSecondhand(e.target.checked)}
          />
          Ukryj używane
        </label>
      </div>

      {loading ? (
        <div className="empty-box">Ładowanie ofert…</div>
      ) : items.length === 0 ? (
        <div className="empty-box">Brak ofert dla zadanych kryteriów.</div>
      ) : (
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>Tytuł / Model</th>
                <th>Stan</th>
                <th>Źródło</th>
                <th className="num">Cena</th>
                <th className="num">Rabat</th>
                <th className="num">Dodano</th>
              </tr>
            </thead>
            <tbody>
              {items.map((l) => (
                <tr
                  key={l.id}
                  className="clickable-row"
                  onClick={() => onSelectListing(l.id)}
                >
                  <td>
                    <div className="cell-title">{l.title}</div>
                    <div className="cell-sub">
                      {l.model_key && <span className="mono model-tag">{l.model_key}</span>}
                      {l.tags.map((t) => (
                        <span key={t} className="pill subtle">
                          {t}
                        </span>
                      ))}
                    </div>
                  </td>
                  <td>
                    <span className="pill subtle">{conditionLabel(l.condition)}</span>
                  </td>
                  <td>
                    <div className="cell-source">{l.source}</div>
                    <div className="muted small">{l.shop ?? l.location}</div>
                  </td>
                  <td className="num">
                    <div className="mono price-main">{formatMoney(l.price)}</div>
                    <div className="muted small">{formatShipping(l.shipping)}</div>
                  </td>
                  <td className="num">
                    {l.discount_pct ? (
                      <span className="discount-badge">-{l.discount_pct.toFixed(0)}%</span>
                    ) : (
                      <span className="muted">—</span>
                    )}
                  </td>
                  <td className="num muted small mono">{formatRelativeTime(l.posted_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}
