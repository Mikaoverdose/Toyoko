import type { AppAction, ComposeFiles, Operation } from '../types/app.types';
import type { NewHostToken, Pruned, ToyokoStatus } from '../types/host.types';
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

// Asks the image registry for a newer Toyoko.
export function checkToyoko(host: string) {
    return sendJson<ToyokoStatus>('POST', hostPath(host, 'toyoko', 'check'));
}

// Starts the update; follow toyokoQuery to see how it goes.
export function updateToyoko(host: string) {
    return sendJson<ToyokoStatus>('POST', hostPath(host, 'toyoko', 'update'));
}

export type ContainerAction = 'start' | 'stop' | 'restart' | 'kill' | 'unpause';

export function runContainerAction(host: string, id: string, action: ContainerAction) {
    return sendJson<void>('POST', hostPath(host, 'containers', id, action));
}

// force deletes a running container; volumes also deletes its anonymous volumes.
export function deleteContainer(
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

// Starts compose in the background; follow the operation for its output.
export function runAppAction(host: string, id: string, action: AppAction) {
    return sendJson<Operation>('POST', hostPath(host, 'apps', id, action));
}

// Deletes the images that no container uses; the others stay.
export function pruneImages(host: string, ids: string[]) {
    return sendJson<Pruned>('POST', hostPath(host, 'images', 'prune'), { ids });
}

export function createVolume(host: string, name: string) {
    return sendJson<void>('POST', hostPath(host, 'volumes'), { name });
}

export function createNetwork(host: string, network: { name: string; internal: boolean }) {
    return sendJson<void>('POST', hostPath(host, 'networks'), network);
}
