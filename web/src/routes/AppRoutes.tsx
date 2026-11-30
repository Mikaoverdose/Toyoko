import { lazy, Suspense } from 'react'
import ApplicationsPage from '../pages/ApplicationsPage'
import NotFoundPage from '../pages/NotFoundPage'
import RepositoriesPage from '../pages/RepositoriesPage'
import SettingsPage from '../pages/SettingsPage'
import { applications, recentSyncs } from '../services/mockData'
import type { Theme } from '../config/themes'
import { appLink } from './paths'

const AppDetailPage = lazy(() => import('../pages/AppDetailPage'))

export default function AppRoutes({ route, search, onClearSearch, theme, onThemeChange }: {
  route: string
  search: string
  onClearSearch: () => void
  theme: Theme
  onThemeChange: (theme: Theme) => void
}) {
  const detail = applications.find(({ id }) => appLink(id) === route)

  if (detail) {
    return (
      <Suspense fallback={<main className="main-panel" id="main"><p role="status">Loading application…</p></main>}>
        <AppDetailPage key={detail.id} app={detail} activity={recentSyncs} />
      </Suspense>
    )
  }
  if (route === '#/repositories') return <RepositoriesPage />
  if (route === '#/settings') return <SettingsPage theme={theme} onThemeChange={onThemeChange} />
  if (route !== '#/') return <NotFoundPage />
  return <ApplicationsPage apps={applications} activity={recentSyncs} query={search.trim()} onClearSearch={onClearSearch} />
}
