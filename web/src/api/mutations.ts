import { send } from './client'

export type ContainerAction = 'start' | 'stop' | 'restart' | 'kill' | 'pause' | 'unpause'

export function runContainerAction(id: string, action: ContainerAction) {
  return send('POST', `/api/containers/${encodeURIComponent(id)}/${action}`)
}

// force removes a running container; volumes also removes its anonymous volumes.
export function removeContainer(id: string, { force, volumes }: { force: boolean, volumes: boolean }) {
  const query = new URLSearchParams({ force: String(force), volumes: String(volumes) })
  return send('DELETE', `/api/containers/${encodeURIComponent(id)}?${query}`)
}
