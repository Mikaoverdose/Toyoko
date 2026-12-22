import type { AppAction, ComposeFiles, Operation } from '../types/app.types'
import { send, sendJson } from './client'

export type ContainerAction = 'start' | 'stop' | 'restart' | 'kill' | 'pause' | 'unpause'

export function runContainerAction(id: string, action: ContainerAction) {
  return send('POST', `/api/containers/${encodeURIComponent(id)}/${action}`)
}

// force removes a running container; volumes also removes its anonymous volumes.
export function removeContainer(id: string, { force, volumes }: { force: boolean, volumes: boolean }) {
  const query = new URLSearchParams({ force: String(force), volumes: String(volumes) })
  return send('DELETE', `/api/containers/${encodeURIComponent(id)}?${query}`)
}

const appPath = (id: string) => `/api/apps/${encodeURIComponent(id)}`

export function createApp(app: { name: string, compose: string, env: string }) {
  return sendJson<{ id: string }>('POST', '/api/apps', app)
}

export function saveCompose(id: string, files: ComposeFiles) {
  return sendJson<void>('PUT', `${appPath(id)}/compose`, files)
}

export function adoptApp(id: string) {
  return send('POST', `${appPath(id)}/adopt`)
}

// Starts compose in the background; follow the operation for its output.
export function runAppAction(id: string, action: AppAction) {
  return sendJson<Operation>('POST', `${appPath(id)}/${action}`)
}

export function deleteApp(id: string, { volumes }: { volumes: boolean }) {
  return sendJson<Operation>('DELETE', `${appPath(id)}?${new URLSearchParams({ volumes: String(volumes) })}`)
}
