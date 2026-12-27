import { useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';
import { hostPath } from '../api/client';
import { hostKey } from '../api/queries';
import { openStream } from '../api/socket';

// A compose up or down sends a burst of events; refetch once per burst.
const burstDelay = 300;
const maxRetryDelay = 30_000;

// Keeps a host's queries fresh from its Docker events, so the UI does not
// poll. Mount once: each mount opens one socket.
export function useDockerEvents(host: string) {
    const queryClient = useQueryClient();

    useEffect(() => {
        let stream: ReturnType<typeof openStream>;
        let burstTimer: ReturnType<typeof setTimeout> | undefined;
        let retryTimer: ReturnType<typeof setTimeout> | undefined;
        let retryDelay = 1_000;

        const refresh = () => {
            void queryClient.invalidateQueries({ queryKey: hostKey(host) });
        };

        const connect = () => {
            stream = openStream(hostPath(host, 'events'), {
                onOpen: () => {
                    retryDelay = 1_000;
                    // Events may have been missed while disconnected.
                    refresh();
                },
                onMessage: () => {
                    clearTimeout(burstTimer);
                    burstTimer = setTimeout(refresh, burstDelay);
                },
                onEnd: () => {
                    retryTimer = setTimeout(connect, retryDelay);
                    retryDelay = Math.min(retryDelay * 2, maxRetryDelay);
                },
            });
        };

        connect();
        return () => {
            clearTimeout(burstTimer);
            clearTimeout(retryTimer);
            stream.close();
        };
    }, [host, queryClient]);
}
