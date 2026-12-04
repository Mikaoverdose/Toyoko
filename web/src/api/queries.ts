import { queryOptions } from '@tanstack/react-query'
import type { Application, ContainerDetail, ContainerSummary } from '../types/app.types'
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
