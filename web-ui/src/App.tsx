import { useEffect, useState } from 'react'
import { Moon, Rss, Sun } from 'lucide-react'
import { getDataMode, subscribeDataMode, type DataMode } from './api/client'
import { ListingDrawer } from './components/ListingDrawer'
import { AlertsPage } from './pages/AlertsPage'
import { ListingsPage } from './pages/ListingsPage'
import { StatusPage } from './pages/StatusPage'
import { WatchesPage } from './pages/WatchesPage'

type Tab = 'alerts' | 'listings' | 'watches' | 'status' | 'models' | 'insights'

function initialTheme(): 'light' | 'dark' {
  const saved = localStorage.getItem('pricer-theme')
  if (saved === 'light' || saved === 'dark') return saved
  return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

export function App() {
  const [tab, setTab] = useState<Tab>('alerts')
  const [selectedListingId, setSelectedListingId] = useState<number | null>(null)
  const [theme, setTheme] = useState<'light' | 'dark'>(initialTheme)
  const [dataMode, setDataMode] = useState<DataMode>(getDataMode)

  useEffect(() => {
    document.documentElement.dataset.theme = theme
    localStorage.setItem('pricer-theme', theme)
  }, [theme])

  useEffect(() => subscribeDataMode(setDataMode), [])

  return (
    <div className="shell">
      <header className="topbar">
        <div className="topbar-inner">
          <button className="brand" onClick={() => setTab('alerts')}>
            <span className="brand-mark" />
            pricer
          </button>

          <nav className="nav" aria-label="Główna nawigacja">
            <button
              className={tab === 'alerts' ? 'nav-item active' : 'nav-item'}
              onClick={() => setTab('alerts')}
            >
              Alerty
            </button>
            <button
              className={tab === 'listings' ? 'nav-item active' : 'nav-item'}
              onClick={() => setTab('listings')}
            >
              Oferty
            </button>
            <button
              className={tab === 'watches' ? 'nav-item active' : 'nav-item'}
              onClick={() => setTab('watches')}
            >
              Obserwacje
            </button>
            <button
              className={tab === 'status' ? 'nav-item active' : 'nav-item'}
              onClick={() => setTab('status')}
            >
              Status
            </button>
            <button
              className={tab === 'models' ? 'nav-item active' : 'nav-item'}
              onClick={() => setTab('models')}
            >
              Modele <span className="wip-tag">WIP</span>
            </button>
            <button
              className={tab === 'insights' ? 'nav-item active' : 'nav-item'}
              onClick={() => setTab('insights')}
            >
              Wnioski <span className="wip-tag">WIP</span>
            </button>
          </nav>

          <div className="topbar-right">
            <span
              className={dataMode === 'live' ? 'mode-pill live' : 'mode-pill'}
              title={
                dataMode === 'live'
                  ? 'Połączono z backendem /api/v1'
                  : 'Tryb offline — dane testowe zgodne z 03-API.md'
              }
            >
              {dataMode === 'live' ? 'API: live' : 'API: mock'}
            </span>
            <a className="icon-btn" href="/feed.xml" title="Kanał RSS">
              <Rss size={15} />
            </a>
            <button
              className="icon-btn"
              onClick={() => setTheme((t) => (t === 'light' ? 'dark' : 'light'))}
              aria-label="Zmień motyw"
              title="Zmień motyw"
            >
              {theme === 'light' ? <Moon size={15} /> : <Sun size={15} />}
            </button>
          </div>
        </div>
      </header>

      <main className="main">
        {tab === 'alerts' && <AlertsPage onSelectListing={setSelectedListingId} />}
        {tab === 'listings' && <ListingsPage onSelectListing={setSelectedListingId} />}
        {tab === 'watches' && <WatchesPage />}
        {tab === 'status' && <StatusPage />}
        {(tab === 'models' || tab === 'insights') && (
          <div className="page">
            <div className="panel wip-panel">
              <h2>
                {tab === 'models' ? 'Katalog modeli i MSRP' : 'Wnioski i statystyki rynku'}
              </h2>
              <p className="muted">
                Ten widok jest do zaimplementowania w kolejnym etapie na podstawie{' '}
                <span className="mono">GET /api/v1/{tab}</span> (specyfikacja w{' '}
                <span className="mono">doc/03-API.md</span>).
              </p>
            </div>
          </div>
        )}
      </main>

      <ListingDrawer
        listingId={selectedListingId}
        onClose={() => setSelectedListingId(null)}
      />
    </div>
  )
}
