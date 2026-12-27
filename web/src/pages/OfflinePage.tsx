import { ServerOff } from 'lucide-react';
import type { Host } from '../types/host.types';
import { formatWhen } from '../utils/format';

export default function OfflinePage({ host }: { host: Host }) {
    return (
        <main className="main-panel" id="main">
            <div className="sticker empty-state">
                <ServerOff size={24} aria-hidden="true" />
                <h1>{host.name} is offline</h1>
                <p>
                    {host.lastSeen
                        ? `Its agent was last connected ${formatWhen(host.lastSeen)}.`
                        : 'Its agent has never connected.'}{' '}
                    Containers there keep running. This page opens as soon as the agent is back.
                </p>
                <a className="button" href="#/hosts">
                    See hosts
                </a>
            </div>
        </main>
    );
}
