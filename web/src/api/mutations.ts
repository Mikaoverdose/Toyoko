import type { AppAction, ComposeFiles, Operation } from '../types/app.types';
import type { NewHostToken, Pruned } from '../types/host.types';
import { hostPath, sendJson } from './client';

export function login(credentials: { username: string; password: string }) {
    return sendJson<void>('POST', '/api/login', credentials);
}

export function logout() {
    return sendJson<void>('POST', '/api/logout');
}

export function changeUsername(change: { current: string; username: string }) {
    return sendJson<void>('PUT', '/api/username', change);
}

export function changePassword(passwords: { current: string; new: string }) {
    return sendJson<void>('PUT', '/api/password', passwords);
}

export function addHost(name: string) {
    return sendJson<NewHostToken>('POST', '/api/hosts', { name });
}

export function removeHost(host: string) {
    return sendJson<void>('DELETE', `/api/hosts/${encodeURIComponent(host)}`);
}

// The old token stops working at once.
export function renewHostToken(host: string) {
    return sendJson<NewHostToken>('POST', `/api/hosts/${encodeURIComponent(host)}/token`);
}

export type ContainerAction = 'start' | 'stop' | 'restart' | 'kill' | 'pause' | 'unpause';

export function runContainerAction(host: string, id: string, action: ContainerAction) {
    return sendJson<void>('POST', hostPath(host, 'containers', id, action));
}

// force removes a running container; volumes also removes its anonymous volumes.
export function removeContainer(
    host: string,
    id: string,
    { force, volumes }: { force: boolean; volumes: boolean },
) {
    const query = new URLSearchParams({ force: String(force), volumes: String(volumes) });
    return sendJson<void>('DELETE', `${hostPath(host, 'containers', id)}?${query}`);
}

export function createApp(host: string, app: { name: string; compose: string; env: string }) {
    return sendJson<{ id: string }>('POST', hostPath(host, 'apps'), app);
}

export function saveCompose(host: string, id: string, files: ComposeFiles) {
    return sendJson<void>('PUT', hostPath(host, 'apps', id, 'compose'), files);
}

export function adoptApp(host: string, id: string) {
    return sendJson<void>('POST', hostPath(host, 'apps', id, 'adopt'));
}

// Starts compose in the background; follow the operation for its output.
export function runAppAction(host: string, id: string, action: AppAction) {
    return sendJson<Operation>('POST', hostPath(host, 'apps', id, action));
}

export function deleteApp(host: string, id: string, { volumes }: { volumes: boolean }) {
    return sendJson<Operation>(
        'DELETE',
        `${hostPath(host, 'apps', id)}?${new URLSearchParams({ volumes: String(volumes) })}`,
    );
}

// force also removes an image that a stopped container uses.
export function removeImage(host: string, id: string, { force }: { force: boolean }) {
    return sendJson<void>(
        'DELETE',
        `${hostPath(host, 'images', id)}?${new URLSearchParams({ force: String(force) })}`,
    );
}

export function pruneImages(host: string, ids: string[]) {
    return sendJson<Pruned>('POST', hostPath(host, 'images', 'prune'), { ids });
}

export function createVolume(host: string, name: string) {
    return sendJson<void>('POST', hostPath(host, 'volumes'), { name });
}

export function removeVolume(host: string, name: string) {
    return sendJson<void>('DELETE', hostPath(host, 'volumes', name));
}

export function pruneVolumes(host: string, names: string[]) {
    return sendJson<Pruned>('POST', hostPath(host, 'volumes', 'prune'), { names });
}

export function createNetwork(host: string, network: { name: string; internal: boolean }) {
    return sendJson<void>('POST', hostPath(host, 'networks'), network);
}

export function removeNetwork(host: string, id: string) {
    return sendJson<void>('DELETE', hostPath(host, 'networks', id));
}
