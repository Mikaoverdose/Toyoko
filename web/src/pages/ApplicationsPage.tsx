import * as Tabs from '@radix-ui/react-tabs';
import { useQuery } from '@tanstack/react-query';
import { LayoutGrid, SearchX } from 'lucide-react';
import { useEffect, useState } from 'react';
import { appQueries, healthQuery, operationsQuery } from '../api/queries';
import Doodle from '../components/common/Doodle';
import QueryState from '../components/common/QueryState';
import StatusChip from '../components/common/StatusChip';
import UpdateChip from '../components/common/UpdateChip';
import ActivityList from '../features/applications/components/ActivityList';
import { preloadResourceGraph } from '../features/applications/resourceGraph';
import { useHost } from '../hooks/useHost';
import { appLink, hostLink } from '../routes/paths';
import { containerCounts, operationLabels, plural, source } from '../utils/format';
import type { Application } from '../types/app.types';

const filters = [
    { key: 'all', label: 'All', match: () => true },
    { key: 'healthy', label: 'Healthy', match: (app: Application) => app.health === 'healthy' },
    {
        key: 'degraded',
        label: 'Needs love',
        match: (app: Application) => app.health === 'degraded',
    },
    {
        key: 'outofsync',
        label: 'Out of sync',
        match: (app: Application) => app.revision !== app.target,
    },
];

function AppCards({ apps, clearSearch }: { apps: Application[]; clearSearch?: () => void }) {
    const host = useHost();
    if (!apps.length) {
        return (
            <div className="sticker empty-state">
                <SearchX size={24} aria-hidden="true" />
                <p>No applications match this view.</p>
                {clearSearch && (
                    <button className="button button-white" type="button" onClick={clearSearch}>
                        Clear search
                    </button>
                )}
            </div>
        );
    }

    return (
        <div className="app-grid">
            {apps.map((app) => {
                const { up, completed, total } = containerCounts(app);
                const drifted = app.revision !== app.target;
                return (
                    <article key={app.id} className="sticker lift app-card">
                        <header className="card-heading">
                            <h2>
                                <a className="card-link" href={appLink(host, app.id)}>
                                    {app.name}
                                </a>
                            </h2>
                            <span className="chip">{plural(app.services.length, 'service')}</span>
                        </header>
                        <div className="chips">
                            <StatusChip status={app.health} />
                            {app.update && <UpdateChip />}
                            {app.revision && (
                                <StatusChip status={drifted ? 'outofsync' : 'synced'} />
                            )}
                            {app.operation && (
                                <span className="chip status-progressing">
                                    {operationLabels[app.operation.action]}…
                                </span>
                            )}
                            {!app.managed && <span className="chip">read-only</span>}
                        </div>
                        <dl className="facts">
                            <div>
                                <dt>Source</dt>
                                <dd>
                                    <code>{source(app)}</code>
                                </dd>
                            </div>
                            <div>
                                <dt>Revision</dt>
                                <dd>
                                    <code>
                                        {app.revision || '—'}
                                        {drifted && (
                                            <>
                                                {' '}
                                                →{' '}
                                                <span className="text-outofsync">{app.target}</span>
                                            </>
                                        )}
                                    </code>
                                </dd>
                            </div>
                            <div>
                                <dt>Containers</dt>
                                <dd>
                                    <strong>{total ? `${up} of ${total} up` : 'none yet'}</strong>
                                    {completed > 0 && `, ${completed} completed`}
                                </dd>
                            </div>
                            <div>
                                <dt>Last sync</dt>
                                <dd>{app.lastSync || 'unknown'}</dd>
                            </div>
                        </dl>
                    </article>
                );
            })}
        </div>
    );
}

export default function ApplicationsPage({
    query,
    onClearSearch,
}: {
    query: string;
    onClearSearch: () => void;
}) {
    const host = useHost();
    const [filter, setFilter] = useState('all');
    const { data: apps = [], isPending, error, refetch } = useQuery(appQueries.list(host));
    useEffect(() => {
        // Not before the list is here: on a slow connection it would wait longer.
        if (!isPending) preloadResourceGraph();
    }, [isPending]);
    const health = useQuery(healthQuery(host));
    const operations = useQuery(operationsQuery(host));
    const matches = apps.filter((app) =>
        [
            app.name,
            app.path,
            ...app.services.flatMap((service) => service.containers.map(({ name }) => name)),
        ].some((value) => value.toLowerCase().includes(query.toLowerCase())),
    );
    const attention = apps.filter(({ health }) => health === 'degraded').length;
    const { up, total } = apps.map(containerCounts).reduce(
        (counts, app) => ({
            up: counts.up + app.up,
            total: counts.total + app.total,
        }),
        { up: 0, total: 0 },
    );

    return (
        <>
            <main className="main-panel" id="main">
                <div className="section-heading">
                    <span className="badge-icon">
                        <LayoutGrid size={22} aria-hidden="true" />
                    </span>
                    <h1>
                        <span className="highlight pop-word">Applications</span>
                    </h1>
                    {attention > 0 && (
                        <span className="note">
                            {attention} {attention === 1 ? 'needs' : 'need'} love ♡
                        </span>
                    )}
                </div>
                {isPending || error ? (
                    <QueryState label="applications" error={error} onRetry={() => void refetch()} />
                ) : (
                    <Tabs.Root value={filter} onValueChange={setFilter} className="tab-stack">
                        <Tabs.List className="tab-list" aria-label="Filter apps">
                            {filters.map(({ key, label, match }) => (
                                <Tabs.Trigger className="tab-button" key={key} value={key}>
                                    {label} · {matches.filter(match).length}
                                </Tabs.Trigger>
                            ))}
                        </Tabs.List>
                        {filters.map(({ key, match }) => (
                            <Tabs.Content key={key} value={key}>
                                <AppCards
                                    apps={matches.filter(match)}
                                    clearSearch={query ? onClearSearch : undefined}
                                />
                            </Tabs.Content>
                        ))}
                    </Tabs.Root>
                )}
            </main>
            <aside className="widget-rail" aria-label="Dashboard widgets">
                <section className="sticker widget host-widget" aria-labelledby="host-heading">
                    <Doodle motif="cat" className="host-cat" />
                    <h2 id="host-heading">
                        <span className="highlight">Docker host</span>
                    </h2>
                    <div className="chips">
                        {health.data ? (
                            <span className="connection">
                                <span aria-hidden="true" />
                                Connected
                            </span>
                        ) : health.error ? (
                            <StatusChip status="degraded" />
                        ) : (
                            <StatusChip status="unknown" />
                        )}
                        <a className="chip" href={hostLink(host, 'dashboard')}>
                            Dashboard
                        </a>
                    </div>
                    <dl className="facts">
                        <div>
                            <dt>Docker API</dt>
                            <dd>
                                <code>{health.data?.docker ?? '—'}</code>
                            </dd>
                        </div>
                        <div>
                            <dt>Containers</dt>
                            <dd>
                                <strong>
                                    {up} of {total} up
                                </strong>
                            </dd>
                        </div>
                    </dl>
                </section>
                <section className="sticker widget" aria-labelledby="recent-heading">
                    <h2 id="recent-heading">
                        <span className="highlight">Recent activity</span>
                    </h2>
                    <ActivityList operations={(operations.data ?? []).slice(0, 6)} />
                </section>
                <div className="rail-art" aria-hidden="true">
                    <Doodle motif="controller" className="rail-controller" />
                    <Doodle motif="disk" className="rail-disk" />
                    <Doodle motif="sparkle" className="rail-sparkle" />
                </div>
            </aside>
        </>
    );
}
