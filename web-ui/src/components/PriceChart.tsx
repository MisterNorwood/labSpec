import { useState } from 'react'
import type { PricePoint } from '../api/types'
import { formatMoney } from '../utils/format'

interface Props {
  points: PricePoint[]
}

export function PriceChart({ points }: Props) {
  const [hoverIdx, setHoverIdx] = useState<number | null>(null)

  if (points.length === 0) {
    return <p className="muted-note">Brak historii zmian ceny.</p>
  }

  const sorted = [...points].sort(
    (a, b) => new Date(a.seen_at).getTime() - new Date(b.seen_at).getTime()
  )

  const W = 440
  const H = 132
  const padX = 10
  const padY = 18

  const values = sorted.map((p) => p.price.minor)
  const minVal = Math.min(...values)
  const maxVal = Math.max(...values)
  const span = maxVal - minVal || 1

  const coords = sorted.map((p, i) => {
    const x =
      sorted.length === 1
        ? W / 2
        : padX + (i / (sorted.length - 1)) * (W - padX * 2)
    const y =
      sorted.length === 1
        ? H / 2
        : H - padY - ((p.price.minor - minVal) / span) * (H - padY * 2)
    return { x, y, point: p }
  })

  const polyline = coords.map((c) => `${c.x.toFixed(1)},${c.y.toFixed(1)}`).join(' ')
  const active = hoverIdx !== null ? coords[hoverIdx] : coords[coords.length - 1]

  return (
    <div className="chart-wrap">
      <div className="chart-meta">
        <span className="mono">
          {formatMoney(active.point.price)}
        </span>
        <span className="chart-date">
          {new Date(active.point.seen_at).toLocaleDateString('pl-PL', {
            day: '2-digit',
            month: 'short',
            hour: '2-digit',
            minute: '2-digit',
          })}
        </span>
      </div>
      <svg
        viewBox={`0 0 ${W} ${H}`}
        className="price-svg"
        onMouseLeave={() => setHoverIdx(null)}
        role="img"
        aria-label="Wykres historii ceny"
      >
        <line x1={padX} y1={padY} x2={W - padX} y2={padY} className="chart-grid" />
        <line x1={padX} y1={H - padY} x2={W - padX} y2={H - padY} className="chart-grid" />

        {coords.length > 1 && <polyline points={polyline} className="chart-line" />}

        {coords.map((c, i) => (
          <g key={c.point.seen_at + i}>
            <circle
              cx={c.x}
              cy={c.y}
              r={hoverIdx === i ? 5 : 3.5}
              className={hoverIdx === i ? 'chart-dot active' : 'chart-dot'}
            />
            <rect
              x={c.x - 16}
              y={0}
              width={32}
              height={H}
              fill="transparent"
              onMouseEnter={() => setHoverIdx(i)}
            />
          </g>
        ))}
      </svg>
      <div className="chart-bounds">
        <span>min: {formatMoney({ minor: minVal, currency: sorted[0].price.currency })}</span>
        <span>max: {formatMoney({ minor: maxVal, currency: sorted[0].price.currency })}</span>
      </div>
    </div>
  )
}
