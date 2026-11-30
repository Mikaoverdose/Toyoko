import { Search } from 'lucide-react'
import Doodle from '../common/Doodle'
import ThemePicker from '../common/ThemePicker'
import NewAppDialog from '../../features/applications/components/NewAppDialog'
import type { Theme } from '../../config/themes'

export default function Header({ search, onSearch, theme, onThemeChange }: {
  search: string
  onSearch: (search: string) => void
  theme: Theme
  onThemeChange: (theme: Theme) => void
}) {
  return (
    <header className="topbar">
      <a className="brand" href="#/" aria-label="Toyoko home" onClick={() => onSearch('')}>
        <span className="badge-icon"><Doodle motif="cat" className="brand-cat" /></span>
        <span>Toyoko</span>
      </a>
      <form className="desk-search" role="search" onSubmit={(event) => {
        event.preventDefault()
        window.location.hash = '#/'
      }}>
        <label htmlFor="desk-search" className="sr-only">Search apps and containers</label>
        <input id="desk-search" type="search" placeholder="Search apps, containers…" value={search} onChange={(event) => onSearch(event.target.value)} />
        <button type="submit" aria-label="Search"><Search size={19} aria-hidden="true" /></button>
      </form>
      <div className="topbar-controls">
        <ThemePicker theme={theme} onChange={onThemeChange} />
        <NewAppDialog />
      </div>
    </header>
  )
}
