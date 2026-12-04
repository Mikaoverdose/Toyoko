import { useState } from 'react'
import Mascot from './components/common/Mascot'
import Header from './components/layout/Header'
import Sidebar from './components/layout/Sidebar'
import { useDockerEvents } from './hooks/useDockerEvents'
import { useHashRoute } from './hooks/useHashRoute'
import { useTheme } from './hooks/useTheme'
import AppRoutes from './routes/AppRoutes'
import { appIdFromRoute } from './routes/paths'

export default function App() {
  const route = useHashRoute()
  const [theme, changeTheme] = useTheme()
  useDockerEvents()
  const [search, setSearch] = useState('')
  // App detail and Containers show the container drawer in a wider rail.
  const wideRail = appIdFromRoute(route) !== null || route === '#/containers'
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
        <div className={`workspace ${wideRail ? 'detail-workspace' : ''}`}>
          <Sidebar page={route.startsWith('#/apps/') ? '#/' : route} onNavigate={clearSearch} />
          <AppRoutes route={route} search={search} onClearSearch={clearSearch} theme={theme} onThemeChange={changeTheme} />
        </div>
      </div>
      <Mascot />
    </div>
  )
}
