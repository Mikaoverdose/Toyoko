import { useEffect } from 'react';
import { hostLink } from '../routes/paths';
import type { HostPage, Route } from '../routes/paths';
import type { Host } from '../types/host.types';

const storageKey = 'toyoko-host';
// Pages that are about no particular host.
const globalPages = ['hosts', 'settings'];

function lastHost() {
    try {
        return localStorage.getItem(storageKey);
    } catch {
        return null;
    }
}

// The host the URL names. Without one it is the host used last, and pages
// that need a host are sent to their address on that one.
export function useCurrentHost(route: Route, hosts: Host[] | undefined) {
    const last = lastHost();
    const fallback =
        hosts?.find(({ id }) => id === last) ?? hosts?.find(({ online }) => online) ?? hosts?.[0];
    const current = route.host === null ? fallback : hosts?.find(({ id }) => id === route.host);
    const id = current?.id;
    const isGlobal = route.host === null && globalPages.includes(route.page);
    const target =
        route.host !== null || isGlobal || !hosts
            ? null
            : id
              ? hostLink(id, route.page as HostPage)
              : '#/hosts';

    useEffect(() => {
        if (target) window.location.replace(target);
    }, [target]);

    useEffect(() => {
        if (!id) return;
        try {
            localStorage.setItem(storageKey, id);
        } catch {
            // Only means that the next visit starts at another host.
        }
    }, [id]);

    return { current, isGlobal };
}
