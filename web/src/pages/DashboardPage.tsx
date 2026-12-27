import { useQuery } from '@tanstack/react-query';
import { ArrowUpCircle, Box, CircleCheck, Gauge, HardDrive, Layers, Network } from 'lucide-react';
import {
    appQueries,
    containerQueries,
    diskQuery,
    hostInfoQuery,
    recentEventsQuery,
} from '../api/queries';
import QueryState from '../components/common/QueryState';
import StatusChip from '../components/common/StatusChip';
import { useHost } from '../hooks/useHost';
import { appLink, hostLink } from '../routes/paths';
import type { Disk, DockerEvent } from '../types/host.types';
import { formatBytes, formatWhen, plural, shortImage } from '../utils/format';

const eventIcons = { container: Box, image: Layers, volume: HardDrive, network: Network };

const diskRows: { key: keyof Disk; label: string }[] = [
    { key: 'images', label: 'Images' },
    { key: 'containers', label: 'Containers' },
    { key: 'volumes', label: 'Volumes' },
    { key: 'buildCache', label: 'Build cache' },
];

// Volumes have only an ID, and images sometimes a hash for a name.
function eventName({ name, id }: DockerEvent) {
    return shortImage(name || id);
}

export default function DashboardPage() {
    const host = useHost();
    const info = useQuery(hostInfoQuery(host));
    const disk = useQuery(diskQuery(host));
    const containers = useQuery(containerQueries.list(host));
    const apps = useQuery(appQueries.list(host));
    const events = useQuery(recentEventsQuery(host));

    const list = containers.data ?? [];
    const running = list.filter(({ state }) => state === 'running').length;
    // A container that ran to its end is stopped, not in trouble.
    const troubled = list.filter(
        ({ state, health }) =>
            state === 'restarting' ||
            state === 'dead' ||
            (state === 'running' && health === 'degraded'),
    );
    const outdated = (apps.data ?? []).filter(({ update }) => update);

    return (
        <main className="main-panel" id="main">
            <div className="section-heading">
                <span className="badge-icon">
                    <Gauge size={22} aria-hidden="true" />
                </span>
                <h1>
                    <span className="highlight pop-word">Dashboard</span>
                </h1>
            </div>
            <div className="app-grid host-grid">
                <section className="sticker widget" aria-labelledby="machine-heading">
                    <h2 id="machine-heading">
                        <span className="highlight">Host</span>
                    </h2>
                    {info.data ? (
                        <dl className="facts">
                            <div>
                                <dt>Name</dt>
                                <dd>
                                    <code>{info.data.name}</code>
                                </dd>
                            </div>
                            <div>
                                <dt>Docker</dt>
                                <dd>
                                    <code>{info.data.dockerVersion}</code>
                                </dd>
                            </div>
                            <div>
                                <dt>System</dt>
                                <dd>
                                    {info.data.os} ({info.data.arch})
                                </dd>
                            </div>
                            <div>
                                <dt>Kernel</dt>
                                <dd>
                                    <code>{info.data.kernel}</code>
                                </dd>
                            </div>
                            <div>
                                <dt>CPU</dt>
                                <dd>
                                    <strong>{plural(info.data.cpus, 'core')}</strong>
                                </dd>
                            </div>
                            <div>
                                <dt>Memory</dt>
                                <dd>
                                    <strong>{formatBytes(info.data.memory)}</strong>
                                </dd>
                            </div>
                        </dl>
                    ) : (
                        <QueryState
                            label="host"
                            error={info.error}
                            onRetry={() => void info.refetch()}
                        />
                    )}
                </section>

                <section className="sticker widget" aria-labelledby="containers-heading">
                    <h2 id="containers-heading">
                        <span className="highlight">Containers</span>
                    </h2>
                    {containers.data ? (
                        <>
                            <dl className="facts">
                                <div>
                                    <dt>Running</dt>
                                    <dd>
                                        <strong>{running}</strong>
                                    </dd>
                                </div>
                                <div>
                                    <dt>Stopped</dt>
                                    <dd>
                                        <strong>{list.length - running}</strong>
                                    </dd>
                                </div>
                            </dl>
                            {troubled.length ? (
                                <ul className="activity-list">
                                    {troubled.map((c) => (
                                        <li key={c.id}>
                                            <a
                                                href={
                                                    c.app
                                                        ? appLink(host, c.app)
                                                        : hostLink(host, 'containers')
                                                }
                                            >
                                                {c.name}
                                            </a>
                                            <StatusChip status={c.health} />
                                        </li>
                                    ))}
                                </ul>
                            ) : (
                                <p className="muted">
                                    <CircleCheck
                                        size={14}
                                        className="inline-icon"
                                        aria-hidden="true"
                                    />{' '}
                                    None is unhealthy or restarting.
                                </p>
                            )}
                        </>
                    ) : (
                        <QueryState
                            label="containers"
                            error={containers.error}
                            onRetry={() => void containers.refetch()}
                        />
                    )}
                </section>

                <section className="sticker widget" aria-labelledby="disk-heading">
                    <h2 id="disk-heading">
                        <span className="highlight">Disk use</span>
                    </h2>
                    {disk.data ? (
                        <ul className="activity-list">
                            {diskRows.map(({ key, label }) => (
                                <li key={key}>
                                    <span>
                                        {label}{' '}
                                        <span className="muted">{disk.data[key].count}</span>
                                    </span>
                                    <span className="activity-when">
                                        <strong>{formatBytes(disk.data[key].size)}</strong>{' '}
                                        <span className="muted">
                                            {formatBytes(disk.data[key].reclaimable)} unused
                                        </span>
                                    </span>
                                </li>
                            ))}
                        </ul>
                    ) : disk.error ? (
                        <QueryState
                            label="disk use"
                            error={disk.error}
                            onRetry={() => void disk.refetch()}
                        />
                    ) : (
                        <p className="muted" role="status">
                            Docker is adding it up. This can take a minute.
                        </p>
                    )}
                </section>

                <section className="sticker widget" aria-labelledby="updates-heading">
                    <h2 id="updates-heading">
                        <span className="highlight">Image updates</span>
                    </h2>
                    {apps.data ? (
                        outdated.length ? (
                            <ul className="activity-list">
                                {outdated.map(({ id, name, services }) => (
                                    <li key={id}>
                                        <ArrowUpCircle
                                            size={16}
                                            className="text-outofsync"
                                            aria-hidden="true"
                                        />
                                        <a href={appLink(host, id)}>{name}</a>
                                        <span className="muted">
                                            {services
                                                .filter(({ update }) => update)
                                                .map((service) => service.name)
                                                .join(', ')}
                                        </span>
                                    </li>
                                ))}
                            </ul>
                        ) : (
                            <p className="muted">No newer images found for your apps.</p>
                        )
                    ) : (
                        <QueryState
                            label="apps"
                            error={apps.error}
                            onRetry={() => void apps.refetch()}
                        />
                    )}
                </section>

                <section className="sticker widget" aria-labelledby="events-heading">
                    <h2 id="events-heading">
                        <span className="highlight">Recent events</span>
                    </h2>
                    {events.data ? (
                        events.data.length ? (
                            <ul className="activity-list">
                                {events.data.slice(0, 8).map((event) => {
                                    const Icon = eventIcons[event.type];
                                    return (
                                        <li key={`${event.time}-${event.id}-${event.action}`}>
                                            <Icon size={16} role="img" aria-label={event.type} />
                                            <span>
                                                <code>{eventName(event)}</code>{' '}
                                                <span className="muted">{event.action}</span>
                                            </span>
                                            <time
                                                className="activity-when muted"
                                                dateTime={new Date(event.time * 1000).toISOString()}
                                            >
                                                {formatWhen(
                                                    new Date(event.time * 1000).toISOString(),
                                                )}
                                            </time>
                                        </li>
                                    );
                                })}
                            </ul>
                        ) : (
                            <p className="muted">Nothing happened in the last day.</p>
                        )
                    ) : (
                        <QueryState
                            label="events"
                            error={events.error}
                            onRetry={() => void events.refetch()}
                        />
                    )}
                </section>
            </div>
        </main>
    );
}
