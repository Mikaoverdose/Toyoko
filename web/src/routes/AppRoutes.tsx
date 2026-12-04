import { lazy, Suspense } from 'react'
import ApplicationsPage from '../pages/ApplicationsPage'
import ContainersPage from '../pages/ContainersPage'
import NotFoundPage from '../pages/NotFoundPage'
import RepositoriesPage from '../pages/RepositoriesPage'
import SettingsPage from '../pages/SettingsPage'
import type { Theme } from '../config/themes'
import { appIdFromRoute } from './paths'

const AppDetailPage = lazy(() => import('../pages/AppDetailPage'))

export default function AppRoutes({ route, search, onClearSearch, theme, onThemeChange }: {
  route: string
  search: string
  onClearSearch: () => void
  theme: Theme
  onThemeChange: (theme: Theme) => void
}) {
  const appId = appIdFromRoute(route)

  if (appId) {
    return (
      <Suspense fallback={<main className="main-panel" id="main"><p role="status">Loading application…</p></main>}>
        <AppDetailPage key={appId} id={appId} />
      </Suspense>
    )
  }
  if (route === '#/containers') return <ContainersPage query={search.trim()} onClearSearch={onClearSearch} />
  if (route === '#/repositories') return <RepositoriesPage />
  if (route === '#/settings') return <SettingsPage theme={theme} onThemeChange={onThemeChange} />
  if (route !== '#/') return <NotFoundPage />
  return <ApplicationsPage query={search.trim()} onClearSearch={onClearSearch} />
}
