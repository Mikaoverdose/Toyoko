import { useEffect, useSyncExternalStore } from 'react';

function subscribeToRoute(onRoute: () => void) {
    window.addEventListener('hashchange', onRoute);
    return () => window.removeEventListener('hashchange', onRoute);
}

function readRoute() {
    return window.location.hash || '#/';
}

export function useHashRoute() {
    const route = useSyncExternalStore(subscribeToRoute, readRoute);

    useEffect(() => {
        window.scrollTo({ top: 0, behavior: 'instant' });
    }, [route]);

    return route;
}
