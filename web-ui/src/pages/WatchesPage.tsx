import { useEffect, useState, type FormEvent } from 'react'
import { Play, Plus } from 'lucide-react'
import { createWatch, fetchWatches, runWatchNow, toggleWatch } from '../api/client'
import type { Watch } from '../api/types'
import { formatMoney } from '../utils/format'

export function WatchesPage() {
  const [watches, setWatches] = useState<Watch[]>([])
  const [loading, setLoading] = useState(true)
  const [showForm, setShowForm] = useState(false)
  const [runningId, setRunningId] = useState<number | null>(null)

  const [name, setName] = useState('')
  const [terms, setTerms] = useState('')
  const [maxPrice, setMaxPrice] = useState('')
  const [minDiscount, setMinDiscount] = useState('10')

  useEffect(() => {
    fetchWatches().then((list) => {
      setWatches(list)
      setLoading(false)
    })
  }, [])

  async function handleToggle(id: number) {
    setWatches((prev) => prev.map((w) => (w.id === id ? { ...w, enabled: !w.enabled } : w)))
    await toggleWatch(id)
  }

  async function handleRun(id: number) {
    setRunningId(id)
    await runWatchNow(id)
    setTimeout(() => setRunningId(null), 900)
  }

  async function handleCreate(e: FormEvent) {
    e.preventDefault()
    if (!name.trim() || !terms.trim()) return
    const created = await createWatch({
      name: name.trim(),
      terms: terms.trim(),
      max_price_pln: maxPrice ? Number(maxPrice) : undefined,
      min_discount: minDiscount ? Number(minDiscount) : 0,
    })
    setWatches((prev) => [created, ...prev])
    setName('')
    setTerms('')
    setMaxPrice('')
    setShowForm(false)
  }

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <h1>Obserwacje (Watches)</h1>
          <p className="muted">Reguły wyszukiwania i progów okazji dla schedulera.</p>
        </div>
        <button className="btn-primary" onClick={() => setShowForm((v) => !v)}>
          <Plus size={14} />
          Nowa obserwacja
        </button>
      </div>

      {showForm && (
        <form className="panel form-grid" onSubmit={handleCreate}>
          <label>
            Nazwa
            <input
              required
              placeholder="np. Mini PC Lenovo M720q"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          <label>
            Słowa kluczowe (terms)
            <input
              required
              placeholder="m720q m920q tiny"
              value={terms}
              onChange={(e) => setTerms(e.target.value)}
            />
          </label>
          <label>
            Maks. cena (PLN)
            <input
              type="number"
              min={0}
              placeholder="np. 800"
              value={maxPrice}
              onChange={(e) => setMaxPrice(e.target.value)}
            />
          </label>
          <label>
            Min. rabat (%)
            <input
              type="number"
              min={0}
              max={95}
              value={minDiscount}
              onChange={(e) => setMinDiscount(e.target.value)}
            />
          </label>
          <div className="form-actions">
            <button type="button" className="btn-ghost" onClick={() => setShowForm(false)}>
              Anuluj
            </button>
            <button type="submit" className="btn-primary">
              Zapisz obserwację
            </button>
          </div>
        </form>
      )}

      {loading ? (
        <div className="empty-box">Ładowanie obserwacji…</div>
      ) : (
        <div className="watch-list">
          {watches.map((w) => (
            <div key={w.id} className={w.enabled ? 'panel watch-card' : 'panel watch-card off'}>
              <div className="watch-main">
                <div className="watch-title-row">
                  <h3>{w.name}</h3>
                  <span className="mono muted small">min. -{w.min_discount}%</span>
                </div>
                <div className="mono small watch-terms">{w.terms}</div>
                <div className="watch-meta">
                  <span>
                    Zakres: {w.min_price ? formatMoney(w.min_price) : '0 zł'} –{' '}
                    {w.max_price ? formatMoney(w.max_price) : '∞'}
                  </span>
                  <span>·</span>
                  <span>
                    Źródła: {w.sources.length > 0 ? w.sources.join(', ') : 'wszystkie'}
                  </span>
                </div>
              </div>

              <div className="watch-actions">
                <button
                  className="btn-ghost"
                  onClick={() => handleRun(w.id)}
                  disabled={runningId === w.id}
                >
                  <Play size={13} />
                  {runningId === w.id ? 'Uruchomiono…' : 'Skanuj teraz'}
                </button>
                <button
                  className={w.enabled ? 'switch on' : 'switch'}
                  onClick={() => handleToggle(w.id)}
                  role="switch"
                  aria-checked={w.enabled}
                  aria-label={`Przełącz ${w.name}`}
                >
                  <span className="switch-thumb" />
                </button>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}
