import { useState } from 'react'
import Mascot from './components/common/Mascot'
import Header from './components/layout/Header'
import Sidebar from './components/layout/Sidebar'
import { useHashRoute } from './hooks/useHashRoute'
import { useTheme } from './hooks/useTheme'
import AppRoutes from './routes/AppRoutes'
import { appLink } from './routes/paths'
import { applications } from './services/mockData'

export default function App() {
  const route = useHashRoute()
  const [theme, changeTheme] = useTheme()
  const [search, setSearch] = useState('')
  const isDetail = applications.some(({ id }) => appLink(id) === route)
  const clearSearch = () => setSearch('')

  return (
    <div className="desk" data-theme={theme}>
      <a className="skip-link" href="#main" onClick={(event) => {
        event.preventDefault()
        const main = document.getElementById('main')
        if (main) {
          main.tabIndex = -1
          main.focus()
        }
      }}>Skip to content</a>
      <div className="desk-shell">
        <Header search={search} onSearch={setSearch} theme={theme} onThemeChange={changeTheme} />
        <div className={`workspace ${isDetail ? 'detail-workspace' : ''}`}>
          <Sidebar page={route.startsWith('#/apps/') ? '#/' : route} onNavigate={clearSearch} />
          <AppRoutes route={route} search={search} onClearSearch={clearSearch} theme={theme} onThemeChange={changeTheme} />
        </div>
      </div>
      <Mascot />
    </div>
  )
}
