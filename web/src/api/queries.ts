import { queryOptions } from '@tanstack/react-query'
import type { Application, ContainerDetail } from '../types/app.types'
import { fetchJson } from './client'

// Status is polled until Docker events are streamed (Phase 5).
const statusInterval = 10_000

export const appQueries = {
  all: () => ['apps'] as const,
  list: () => queryOptions({
    queryKey: [...appQueries.all(), 'list'],
    queryFn: ({ signal }) => fetchJson<Application[]>('/api/apps', signal),
    refetchInterval: statusInterval,
  }),
  detail: (id: string) => queryOptions({
    queryKey: [...appQueries.all(), 'detail', id],
    queryFn: ({ signal }) => fetchJson<Application>(`/api/apps/${encodeURIComponent(id)}`, signal),
    refetchInterval: statusInterval,
  }),
}

export const containerQueries = {
  all: () => ['containers'] as const,
  detail: (id: string) => queryOptions({
    queryKey: [...containerQueries.all(), 'detail', id],
    queryFn: ({ signal }) => fetchJson<ContainerDetail>(`/api/containers/${encodeURIComponent(id)}`, signal),
    refetchInterval: statusInterval,
  }),
}

export const healthQuery = () => queryOptions({
  queryKey: ['health'],
  queryFn: ({ signal }) => fetchJson<{ docker: string }>('/api/health', signal),
  refetchInterval: statusInterval,
})
