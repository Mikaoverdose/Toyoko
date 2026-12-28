import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { hostsQuery, sessionQuery } from '../../api/queries';
import type { Theme } from '../../config/themes';
import { useCurrentHost } from '../../hooks/useCurrentHost';
import { useDockerEvents } from '../../hooks/useDockerEvents';
import { useHashRoute } from '../../hooks/useHashRoute';
import { HostContext } from '../../hooks/useHost';
import HostsPage from '../../pages/HostsPage';
import NotFoundPage from '../../pages/NotFoundPage';
import OfflinePage from '../../pages/OfflinePage';
import SettingsPage from '../../pages/SettingsPage';
import AppRoutes from '../../routes/AppRoutes';
import { parseRoute } from '../../routes/paths';
import type { Route } from '../../routes/paths';
import type { Host } from '../../types/host.types';
import QueryState from '../common/QueryState';
import Header from './Header';
import Sidebar from './Sidebar';

// Everything behind the login.
export default function Workspace({
    theme,
    onThemeChange,
}: {
    theme: Theme;
    onThemeChange: (theme: Theme) => void;
}) {
    const route = parseRoute(useHashRoute());
    const { data: session } = useQuery(sessionQuery());
    const { data: hosts, error, refetch } = useQuery(hostsQuery());
    const { current, isGlobal } = useCurrentHost(route, hosts);
    const [search, setSearch] = useState('');
    const clearSearch = () => setSearch('');
    // App detail and Containers show the container drawer in a wider rail.
    const wideRail = route.app !== null || route.page === 'containers';

    return (
        <HostContext value={current?.id ?? ''}>
            <a
                className="skip-link"
                href="#main"
                onClick={(event) => {
                    event.preventDefault();
                    const main = document.getElementById('main');
                    if (main) {
                        main.tabIndex = -1;
                        main.focus();
                    }
                }}
            >
                Skip to content
            </a>
            <div className="desk-shell">
                <Header
                    search={search}
                    onSearch={setSearch}
                    theme={theme}
                    onThemeChange={onThemeChange}
                    hosts={hosts ?? []}
                    current={current}
                    route={route}
                />
                {session?.defaultPassword && (
                    <p className="sticker login-warning" role="status">
                        The password is still <code>admin</code>, so anyone who can open this page
                        controls your machines. <a href="#/settings">Change it in Settings</a>
                    </p>
                )}
                <div className={`workspace ${wideRail ? 'detail-workspace' : ''}`}>
                    <Sidebar route={route} onNavigate={clearSearch} />
                    {isGlobal ? (
                        route.page === 'hosts' ? (
                            <HostsPage />
                        ) : (
                            <SettingsPage theme={theme} onThemeChange={onThemeChange} />
                        )
                    ) : !hosts ? (
                        <main className="main-panel" id="main">
                            <QueryState
                                label="hosts"
                                error={error}
                                onRetry={() => void refetch()}
                            />
                        </main>
                    ) : current ? (
                        <HostPages
                            key={current.id}
                            host={current}
                            route={route}
                            search={search}
                            onClearSearch={clearSearch}
                        />
                    ) : (
                        <NotFoundPage />
                    )}
                </div>
            </div>
        </HostContext>
    );
}

// Mounted anew for each host, so nothing of one shows up on another.
function HostPages({
    host,
    route,
    search,
    onClearSearch,
}: {
    host: Host;
    route: Route;
    search: string;
    onClearSearch: () => void;
}) {
    // Once open, the pages stay while the host is away: a short network problem
    // must not throw away a half-written compose file.
    const [opened, setOpened] = useState(host.online);
    if (host.online && !opened) setOpened(true);

    if (!opened) return <OfflinePage host={host} />;
    return (
        <>
            {!host.online && (
                <p className="sticker offline-banner" role="status">
                    {host.name} is offline. This page may be out of date.
                </p>
            )}
            <LivePages route={route} search={search} onClearSearch={onClearSearch} host={host.id} />
        </>
    );
}

function LivePages({
    host,
    route,
    search,
    onClearSearch,
}: {
    host: string;
    route: Route;
    search: string;
    onClearSearch: () => void;
}) {
    useDockerEvents(host);
    return <AppRoutes route={route} search={search} onClearSearch={onClearSearch} />;
}
