import { lazy, Suspense } from 'react';
import ApplicationsPage from '../pages/ApplicationsPage';
import ContainersPage from '../pages/ContainersPage';
import DashboardPage from '../pages/DashboardPage';
import ImagesPage from '../pages/ImagesPage';
import NetworksPage from '../pages/NetworksPage';
import NotFoundPage from '../pages/NotFoundPage';
import RepositoriesPage from '../pages/RepositoriesPage';
import VolumesPage from '../pages/VolumesPage';
import type { Route } from './paths';

const AppDetailPage = lazy(() => import('../pages/AppDetailPage'));

// The pages about one host.
export default function AppRoutes({
    route,
    search,
    onClearSearch,
}: {
    route: Route;
    search: string;
    onClearSearch: () => void;
}) {
    if (route.app !== null) {
        return (
            <Suspense
                fallback={
                    <main className="main-panel" id="main">
                        <p role="status">Loading application…</p>
                    </main>
                }
            >
                <AppDetailPage key={route.app} id={route.app} />
            </Suspense>
        );
    }
    const list = { query: search.trim(), onClearSearch };
    switch (route.page) {
        case '':
            return <ApplicationsPage {...list} />;
        case 'dashboard':
            return <DashboardPage />;
        case 'containers':
            return <ContainersPage {...list} />;
        case 'images':
            return <ImagesPage {...list} />;
        case 'volumes':
            return <VolumesPage {...list} />;
        case 'networks':
            return <NetworksPage {...list} />;
        case 'repositories':
            return <RepositoriesPage />;
        default:
            return <NotFoundPage />;
    }
}
