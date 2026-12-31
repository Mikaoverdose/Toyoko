import { queryOptions } from '@tanstack/react-query';
import type {
    Application,
    ComposeFiles,
    ContainerConfig,
    ContainerDetail,
    ContainerSummary,
    Operation,
} from '../types/app.types';
import type {
    Disk,
    DockerEvent,
    Host,
    HostInfo,
    Image,
    Network,
    ToyokoStatus,
    Volume,
} from '../types/host.types';
import type { Session } from '../types/session.types';
import { ApiError, fetchJson, hostPath } from './client';

// Everything about a host is refreshed by Docker events (useDockerEvents).
// Health is still polled: a dead daemon sends no events.
const healthInterval = 10_000;
const hostsInterval = 5_000;
const updatingInterval = 2_000;

// null when nobody is logged in.
export const sessionQuery = () =>
    queryOptions({
        queryKey: ['session'],
        queryFn: async ({ signal }) => {
            try {
                return await fetchJson<Session>('/api/session', signal);
            } catch (error) {
                if (error instanceof ApiError && error.status === 401) return null;
                throw error;
            }
        },
        staleTime: Infinity,
    });

export const hostsQuery = () =>
    queryOptions({
        queryKey: ['hosts'],
        queryFn: ({ signal }) => fetchJson<Host[]>('/api/hosts', signal),
        refetchInterval: hostsInterval,
    });

// The start of every key that Docker events refresh. The three queries below
// that don't start with it are too slow, or must not change while open.
export const hostKey = (host: string) => ['host', host] as const;

export const appQueries = {
    list: (host: string) =>
        queryOptions({
            queryKey: [...hostKey(host), 'apps', 'list'],
            queryFn: ({ signal }) => fetchJson<Application[]>(hostPath(host, 'apps'), signal),
        }),
    detail: (host: string, id: string) =>
        queryOptions({
            queryKey: [...hostKey(host), 'apps', 'detail', id],
            queryFn: ({ signal }) => fetchJson<Application>(hostPath(host, 'apps', id), signal),
        }),
};

// Docker events must not refetch it while it is edited. It holds secrets, so
// it is dropped as soon as the editor closes.
export const composeQuery = (host: string, id: string) =>
    queryOptions({
        queryKey: ['compose', host, id],
        queryFn: ({ signal }) =>
            fetchJson<ComposeFiles>(hostPath(host, 'apps', id, 'compose'), signal),
        gcTime: 0,
        staleTime: Infinity,
    });

// Docker reads every file to add these up, which can take a minute.
const sizesStale = 5 * 60_000;

export const volumeSizesQuery = (host: string) =>
    queryOptions({
        queryKey: ['volume-sizes', host],
        queryFn: ({ signal }) =>
            fetchJson<Record<string, number>>(hostPath(host, 'volumes', 'sizes'), signal),
        staleTime: sizesStale,
    });

export const diskQuery = (host: string) =>
    queryOptions({
        queryKey: ['disk', host],
        queryFn: ({ signal }) => fetchJson<Disk>(hostPath(host, 'host', 'disk'), signal),
        staleTime: sizesStale,
    });

// The newest operations of one app, or of all apps.
export const operationsQuery = (host: string, app = '') =>
    queryOptions({
        queryKey: [...hostKey(host), 'operations', app],
        queryFn: ({ signal }) =>
            fetchJson<Operation[]>(
                `${hostPath(host, 'operations')}?${new URLSearchParams({ app })}`,
                signal,
            ),
    });

export const containerQueries = {
    list: (host: string) =>
        queryOptions({
            queryKey: [...hostKey(host), 'containers', 'list'],
            queryFn: ({ signal }) =>
                fetchJson<ContainerSummary[]>(hostPath(host, 'containers'), signal),
        }),
    detail: (host: string, id: string) =>
        queryOptions({
            queryKey: [...hostKey(host), 'containers', 'detail', id],
            queryFn: ({ signal }) =>
                fetchJson<ContainerDetail>(hostPath(host, 'containers', id), signal),
        }),
};

// It holds secrets, so it is dropped as soon as its tab closes.
export const containerConfigQuery = (host: string, id: string) =>
    queryOptions({
        queryKey: [...hostKey(host), 'containers', 'config', id],
        queryFn: ({ signal }) =>
            fetchJson<ContainerConfig>(hostPath(host, 'containers', id, 'config'), signal),
        gcTime: 0,
    });

export const imagesQuery = (host: string) =>
    queryOptions({
        queryKey: [...hostKey(host), 'images'],
        queryFn: ({ signal }) => fetchJson<Image[]>(hostPath(host, 'images'), signal),
    });

export const volumesQuery = (host: string) =>
    queryOptions({
        queryKey: [...hostKey(host), 'volumes'],
        queryFn: ({ signal }) => fetchJson<Volume[]>(hostPath(host, 'volumes'), signal),
    });

export const networksQuery = (host: string) =>
    queryOptions({
        queryKey: [...hostKey(host), 'networks'],
        queryFn: ({ signal }) => fetchJson<Network[]>(hostPath(host, 'networks'), signal),
    });

export const recentEventsQuery = (host: string) =>
    queryOptions({
        queryKey: [...hostKey(host), 'events'],
        queryFn: ({ signal }) =>
            fetchJson<DockerEvent[]>(hostPath(host, 'events', 'recent'), signal),
    });

export const hostInfoQuery = (host: string) =>
    queryOptions({
        queryKey: [...hostKey(host), 'info'],
        queryFn: ({ signal }) => fetchJson<HostInfo>(hostPath(host, 'host'), signal),
    });

// An update stops the agent: until it is back this fails, and the last answer
// stays "updating". A new agent knows nothing until its first check is done.
export const toyokoQuery = (host: string) =>
    queryOptions({
        queryKey: [...hostKey(host), 'toyoko'],
        queryFn: ({ signal }) => fetchJson<ToyokoStatus>(hostPath(host, 'toyoko'), signal),
        refetchInterval: ({ state }) =>
            state.data?.state === 'updating'
                ? updatingInterval
                : state.data?.state === 'unknown' && healthInterval,
    });

export const healthQuery = (host: string) =>
    queryOptions({
        queryKey: [...hostKey(host), 'health'],
        queryFn: ({ signal }) => fetchJson<{ docker: string }>(hostPath(host, 'health'), signal),
        refetchInterval: healthInterval,
    });
