import * as Tabs from '@radix-ui/react-tabs';
import { useQuery } from '@tanstack/react-query';
import { Boxes, SearchX } from 'lucide-react';
import { useState } from 'react';
import { containerQueries } from '../api/queries';
import QueryState from '../components/common/QueryState';
import StatusChip from '../components/common/StatusChip';
import ContainerDetails from '../features/applications/components/ContainerDetails';
import { useHost } from '../hooks/useHost';
import { appLink } from '../routes/paths';
import { shortImage } from '../utils/format';
import type { ContainerSummary } from '../types/app.types';

const filters = [
    { key: 'all', label: 'All', match: () => true },
    { key: 'running', label: 'Running', match: (c: ContainerSummary) => c.state === 'running' },
    { key: 'stopped', label: 'Stopped', match: (c: ContainerSummary) => c.state !== 'running' },
    {
        key: 'degraded',
        label: 'Needs love',
        match: (c: ContainerSummary) => c.health === 'degraded',
    },
];

// The App filter's value for containers outside any compose project.
const standalone = '\u0000standalone';

function ContainerTable({
    containers,
    selected,
    onSelect,
    clearSearch,
}: {
    containers: ContainerSummary[];
    selected: string | null;
    onSelect: (id: string) => void;
    clearSearch?: () => void;
}) {
    const host = useHost();
    if (!containers.length) {
        return (
            <div className="sticker empty-state">
                <SearchX size={24} aria-hidden="true" />
                <p>No containers match this view.</p>
                {clearSearch && (
                    <button className="button button-white" type="button" onClick={clearSearch}>
                        Clear search
                    </button>
                )}
            </div>
        );
    }

    return (
        <div className="sticker container-table">
            <table>
                <thead>
                    <tr>
                        <th scope="col">Health</th>
                        <th scope="col">Name · app / service</th>
                        <th scope="col">Image</th>
                        <th scope="col">Ports</th>
                        <th scope="col">Status</th>
                    </tr>
                </thead>
                <tbody>
                    {containers.map((c) => (
                        <tr key={c.id} data-selected={c.id === selected}>
                            <td>
                                <StatusChip status={c.health} />
                            </td>
                            <td>
                                <button
                                    type="button"
                                    aria-pressed={c.id === selected}
                                    onClick={() => onSelect(c.id)}
                                >
                                    <code>{c.name}</code>
                                </button>
                                <span className="muted">
                                    {c.app ? (
                                        <>
                                            <a href={appLink(host, c.app)}>{c.app}</a> / {c.service}
                                        </>
                                    ) : (
                                        'standalone'
                                    )}
                                </span>
                            </td>
                            <td>
                                <code title={c.image}>{shortImage(c.image)}</code>
                            </td>
                            <td>
                                {c.ports.length ? (
                                    c.ports.map((port) => <code key={port}>{port}</code>)
                                ) : (
                                    <span className="muted">—</span>
                                )}
                            </td>
                            <td>{c.status}</td>
                        </tr>
                    ))}
                </tbody>
            </table>
        </div>
    );
}

export default function ContainersPage({
    query,
    onClearSearch,
}: {
    query: string;
    onClearSearch: () => void;
}) {
    const host = useHost();
    const [filter, setFilter] = useState('all');
    const [app, setApp] = useState('');
    const [selected, setSelected] = useState<string | null>(null);
    const {
        data: containers = [],
        isPending,
        error,
        refetch,
    } = useQuery(containerQueries.list(host));

    const apps = [...new Set(containers.map((c) => c.app).filter(Boolean))].sort();
    const q = query.toLowerCase();
    const matches = containers
        .filter((c) => !app || (app === standalone ? !c.app : c.app === app))
        .filter((c) =>
            [c.name, c.image, c.app, c.service].some((value) => value.toLowerCase().includes(q)),
        );
    const attention = containers.filter(({ health }) => health === 'degraded').length;
    // A removed container drops out of the list, which closes its drawer.
    const current = containers.find((c) => c.id === selected);

    return (
        <>
            <main className="main-panel" id="main">
                <div className="section-heading">
                    <span className="badge-icon">
                        <Boxes size={22} aria-hidden="true" />
                    </span>
                    <h1>
                        <span className="highlight pop-word">Containers</span>
                    </h1>
                    {attention > 0 && (
                        <span className="note">
                            {attention} {attention === 1 ? 'needs' : 'need'} love ♡
                        </span>
                    )}
                </div>
                {isPending || error ? (
                    <QueryState label="containers" error={error} onRetry={() => void refetch()} />
                ) : (
                    <Tabs.Root value={filter} onValueChange={setFilter} className="tab-stack">
                        <div className="container-filters">
                            <Tabs.List className="tab-list" aria-label="Filter containers by state">
                                {filters.map(({ key, label, match }) => (
                                    <Tabs.Trigger className="tab-button" key={key} value={key}>
                                        {label} · {matches.filter(match).length}
                                    </Tabs.Trigger>
                                ))}
                            </Tabs.List>
                            <label className="app-filter">
                                App
                                <select
                                    value={app}
                                    onChange={(event) => setApp(event.target.value)}
                                >
                                    <option value="">All apps</option>
                                    {apps.map((name) => (
                                        <option key={name} value={name}>
                                            {name}
                                        </option>
                                    ))}
                                    <option value={standalone}>Standalone</option>
                                </select>
                            </label>
                        </div>
                        {filters.map(({ key, match }) => (
                            <Tabs.Content key={key} value={key}>
                                <ContainerTable
                                    containers={matches.filter(match)}
                                    selected={selected}
                                    onSelect={setSelected}
                                    clearSearch={query ? onClearSearch : undefined}
                                />
                            </Tabs.Content>
                        ))}
                    </Tabs.Root>
                )}
            </main>
            {current && (
                <ContainerDetails
                    key={current.id}
                    container={current}
                    onClose={() => setSelected(null)}
                />
            )}
        </>
    );
}
