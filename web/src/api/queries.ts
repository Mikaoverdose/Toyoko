import { queryOptions } from '@tanstack/react-query'
import type { Application, ComposeFiles, ContainerDetail, ContainerSummary, Operation } from '../types/app.types'
import { fetchJson } from './client'

// Apps and containers are refreshed by Docker events (useDockerEvents).
// Health is still polled: a dead daemon sends no events.
const healthInterval = 10_000

export const appQueries = {
  all: () => ['apps'] as const,
  list: () => queryOptions({
    queryKey: [...appQueries.all(), 'list'],
    queryFn: ({ signal }) => fetchJson<Application[]>('/api/apps', signal),
  }),
  detail: (id: string) => queryOptions({
    queryKey: [...appQueries.all(), 'detail', id],
    queryFn: ({ signal }) => fetchJson<Application>(`/api/apps/${encodeURIComponent(id)}`, signal),
  }),
}

// Not under appQueries: Docker events must not refetch it while it is edited.
// It holds secrets, so it is dropped as soon as the editor closes.
export const composeQuery = (id: string) => queryOptions({
  queryKey: ['compose', id],
  queryFn: ({ signal }) => fetchJson<ComposeFiles>(`/api/apps/${encodeURIComponent(id)}/compose`, signal),
  gcTime: 0,
  staleTime: Infinity,
})

export const operationQueries = {
  all: () => ['operations'] as const,
  // The newest operations of one app, or of all apps.
  list: (app = '') => queryOptions({
    queryKey: [...operationQueries.all(), app],
    queryFn: ({ signal }) => fetchJson<Operation[]>(`/api/operations?${new URLSearchParams({ app })}`, signal),
  }),
}

export const containerQueries = {
  all: () => ['containers'] as const,
  list: () => queryOptions({
    queryKey: [...containerQueries.all(), 'list'],
    queryFn: ({ signal }) => fetchJson<ContainerSummary[]>('/api/containers', signal),
  }),
  detail: (id: string) => queryOptions({
    queryKey: [...containerQueries.all(), 'detail', id],
    queryFn: ({ signal }) => fetchJson<ContainerDetail>(`/api/containers/${encodeURIComponent(id)}`, signal),
  }),
}

export const healthQuery = () => queryOptions({
  queryKey: ['health'],
  queryFn: ({ signal }) => fetchJson<{ docker: string }>('/api/health', signal),
  refetchInterval: healthInterval,
})
