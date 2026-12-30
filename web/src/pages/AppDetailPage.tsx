import * as Tabs from '@radix-ui/react-tabs';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Box, GitBranch, History, Package, RefreshCw } from 'lucide-react';
import { Suspense, useCallback, useState } from 'react';
import { ApiError } from '../api/client';
import { appQueries, operationsQuery } from '../api/queries';
import PanelBoundary from '../components/common/PanelBoundary';
import QueryState from '../components/common/QueryState';
import StatusChip from '../components/common/StatusChip';
import UpdateChip from '../components/common/UpdateChip';
import StickerDialog from '../components/common/StickerDialog';
import ActivityList from '../features/applications/components/ActivityList';
import AppActions from '../features/applications/components/AppActions';
import ContainerDetails from '../features/applications/components/ContainerDetails';
import OperationOutput from '../features/applications/components/OperationOutput';
import SyncDialog from '../features/applications/components/SyncDialog';
import { resourceGraph } from '../features/applications/resourceGraph';
import { useHost } from '../hooks/useHost';
import { hostLink } from '../routes/paths';
import { containerCounts, plural, shortImage, source } from '../utils/format';
import type { Application } from '../types/app.types';
import NotFoundPage from './NotFoundPage';

const views = ['Tree', 'Network', 'List'] as const;

export default function AppDetailPage({ id }: { id: string }) {
    const host = useHost();
    const queryClient = useQueryClient();
    const {
        data: app,
        error,
        refetch,
        isFetching,
    } = useQuery({
        ...appQueries.detail(host, id),
        // The list holds the same data, so show that while this app loads.
        placeholderData: () =>
            queryClient
                .getQueryData(appQueries.list(host).queryKey)
                ?.find((listed) => listed.id === id),
    });

    if (error instanceof ApiError && error.status === 404) return <NotFoundPage />;
    if (!app) {
        return (
            <main className="main-panel" id="main">
                <QueryState label="application" error={error} onRetry={() => void refetch()} />
            </main>
        );
    }
    return <AppDetail app={app} refreshing={isFetching} onRefresh={() => void refetch()} />;
}

function AppDetail({
    app,
    refreshing,
    onRefresh,
}: {
    app: Application;
    refreshing: boolean;
    onRefresh: () => void;
}) {
    const host = useHost();
    const [ResourceGraph] = useState(resourceGraph);
    const [view, setView] = useState<string>('Tree');
    const [selected, setSelected] = useState<string | null>(
        () =>
            app.services
                .flatMap(({ containers }) => containers)
                .find(({ health }) => health === 'degraded')?.name ?? null,
    );
    const { data: operations = [] } = useQuery(operationsQuery(host, app.id));
    const [historyOpen, setHistoryOpen] = useState(false);
    // The operation whose output is shown: the one picked, else the latest if it
    // still runs or failed. null after closing it.
    const [picked, setPicked] = useState<{ id: number | null; latest?: number }>();
    const latest = app.operation ?? operations[0];
    const latestId = latest && latest.status !== 'succeeded' ? latest.id : null;
    const shownId =
        picked && (picked.id !== null || picked.latest === latest?.id) ? picked.id : latestId;
    const service = app.services.find(({ containers }) =>
        containers.some(({ name }) => name === selected),
    );
    const container = service?.containers.find(({ name }) => name === selected);
    const { total } = containerCounts(app);
    const drifted = app.revision !== app.target;
    const changed = app.plan?.changes.filter(({ kind }) => kind === 'changed').length ?? 0;

    const selectContainer = useCallback((name: string) => {
        setSelected(name);
        if (!window.matchMedia('(max-width: 1000px)').matches) return;
        window.requestAnimationFrame(() => {
            document.getElementById('container-details')?.focus();
        });
    }, []);

    function closeDetails() {
        setSelected(null);
        document.querySelector<HTMLElement>('#resource-views [aria-selected=true]')?.focus();
    }

    return (
        <>
            <main className="main-panel detail-main" id="main">
                <nav className="breadcrumb" aria-label="Breadcrumb">
                    <a href={hostLink(host)}>Applications</a>
                    <span aria-hidden="true">/</span>
                    <span aria-current="page">{app.name}</span>
                </nav>
                <div className="detail-title">
                    <div className="section-heading">
                        <span className="badge-icon">
                            <Package size={22} aria-hidden="true" />
                        </span>
                        <h1>
                            <span className="highlight pop-word">{app.name}</span>
                        </h1>
                        <StatusChip status={app.health} />
                        {app.update && <UpdateChip />}
                        {app.revision && <StatusChip status={drifted ? 'outofsync' : 'synced'} />}
                        {changed > 0 && (
                            <span className="note">{plural(changed, 'service')} changed!</span>
                        )}
                    </div>
                    <div className="detail-actions">
                        <button
                            className="button button-white"
                            type="button"
                            onClick={onRefresh}
                            disabled={refreshing}
                        >
                            <RefreshCw size={16} aria-hidden="true" />
                            Refresh
                        </button>
                        <StickerDialog
                            trigger={
                                <button className="button button-white" type="button">
                                    History
                                </button>
                            }
                            icon={History}
                            title={<span className="highlight">History</span>}
                            description={`Recorded operations of ${app.name}.`}
                            compact
                            open={historyOpen}
                            onOpenChange={setHistoryOpen}
                        >
                            <ActivityList
                                operations={operations}
                                onSelect={(id) => {
                                    setPicked({ id });
                                    setHistoryOpen(false);
                                }}
                            />
                        </StickerDialog>
                        <SyncDialog app={app} />
                    </div>
                </div>
                <div className="chips">
                    <span className="chip">
                        <GitBranch size={14} aria-hidden="true" />
                        <code>{source(app)}</code>
                    </span>
                    {app.revision && (
                        <span className="chip">
                            live <code>{app.revision}</code>
                        </span>
                    )}
                    {drifted && (
                        <span className="chip status-outofsync">
                            target <code>{app.target}</code>
                            {app.plan && <> · {app.plan.message}</>}
                        </span>
                    )}
                    {app.revision && (
                        <span className="chip">
                            synced {app.lastSync.toLowerCase()} · {app.method}
                        </span>
                    )}
                </div>
                <AppActions app={app} onStarted={({ id }) => setPicked({ id })} />
                {shownId !== null && (
                    <OperationOutput
                        key={shownId}
                        id={shownId}
                        onClose={() => setPicked({ id: null, latest: latest?.id })}
                    />
                )}
                {app.services.length === 0 ? (
                    <div className="sticker empty-state">
                        <Package size={24} aria-hidden="true" />
                        <p>
                            {app.operation
                                ? 'Containers show up here once they are created.'
                                : 'Nothing is deployed. Press Deploy to start it.'}
                        </p>
                    </div>
                ) : (
                    <Tabs.Root className="tab-stack" value={view} onValueChange={setView}>
                        <div className="map-toolbar">
                            <Tabs.List
                                className="tab-list"
                                aria-label="Resource views"
                                id="resource-views"
                            >
                                {views.map((name) => (
                                    <Tabs.Trigger className="tab-button" value={name} key={name}>
                                        {name}
                                    </Tabs.Trigger>
                                ))}
                            </Tabs.List>
                            <span className="muted">
                                {plural(app.services.length, 'service')} ·{' '}
                                {plural(total, 'container')}
                            </span>
                        </div>
                        {(['Tree', 'Network'] as const).map((name) => (
                            <Tabs.Content key={name} value={name}>
                                {view === name && (
                                    <PanelBoundary message="The resource map could not load. Open the List tab to view your containers.">
                                        <Suspense
                                            fallback={
                                                <p className="sticker empty-state" role="status">
                                                    Loading the resource map…
                                                </p>
                                            }
                                        >
                                            <ResourceGraph
                                                app={app}
                                                network={name === 'Network'}
                                                selected={selected}
                                                onSelect={selectContainer}
                                            />
                                        </Suspense>
                                    </PanelBoundary>
                                )}
                            </Tabs.Content>
                        ))}
                        <Tabs.Content value="List">
                            {view === 'List' && (
                                <div className="sticker resource-list">
                                    {app.services.map(({ name, image, containers, update }) => (
                                        <section key={name}>
                                            <header>
                                                <h2>{name}</h2>
                                                <code className="muted">{shortImage(image)}</code>
                                                {update && <UpdateChip />}
                                            </header>
                                            {containers.length > 0 && (
                                                <ul>
                                                    {containers.map((item) => (
                                                        <li key={item.name}>
                                                            <button
                                                                type="button"
                                                                aria-pressed={
                                                                    item.name === selected
                                                                }
                                                                onClick={() =>
                                                                    selectContainer(item.name)
                                                                }
                                                            >
                                                                <Box
                                                                    size={16}
                                                                    className="resource-icon"
                                                                    aria-hidden="true"
                                                                />
                                                                <code>{item.name}</code>
                                                                <StatusChip status={item.health} />
                                                            </button>
                                                        </li>
                                                    ))}
                                                </ul>
                                            )}
                                        </section>
                                    ))}
                                </div>
                            )}
                        </Tabs.Content>
                    </Tabs.Root>
                )}
            </main>
            {container && (
                <ContainerDetails key={container.id} container={container} onClose={closeDetails} />
            )}
        </>
    );
}
