import { useEffect, useState } from 'react'
import { fetchSources } from '../api/client'
import type { SourceStatus } from '../api/types'
import { formatRelativeTime } from '../utils/format'

export function StatusPage() {
  const [sources, setSources] = useState<SourceStatus[]>([])
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    fetchSources().then((res) => {
      setSources(res)
      setLoading(false)
    })
  }, [])

  return (
    <div className="page">
      <div className="page-head">
        <div>
          <h1>Status źródeł</h1>
          <p className="muted">Kondycja scraperów i adapterów API.</p>
        </div>
      </div>

      {loading ? (
        <div className="empty-box">Sprawdzanie statusu…</div>
      ) : (
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>Źródło</th>
                <th>Stan</th>
                <th className="num">Oferty (24h)</th>
                <th className="num">Ostatni skan</th>
                <th>Uwagi</th>
              </tr>
            </thead>
            <tbody>
              {sources.map((s) => (
                <tr key={s.name} className={s.enabled ? '' : 'row-muted'}>
                  <td className="mono">{s.name}</td>
                  <td>
                    <span className={s.enabled ? 'dot-pill ok' : 'dot-pill off'}>
                      {s.enabled ? 'aktywne' : 'wyłączone'}
                    </span>
                  </td>
                  <td className="num mono">{s.listings_24h ?? '—'}</td>
                  <td className="num mono muted small">{formatRelativeTime(s.last_run)}</td>
                  <td className="muted small">{s.last_error || s.reason || 'OK'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}
