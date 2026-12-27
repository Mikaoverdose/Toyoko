import { useQuery } from '@tanstack/react-query';
import { Server } from 'lucide-react';
import { hostsQuery } from '../api/queries';
import QueryState from '../components/common/QueryState';
import AddHostDialog from '../features/hosts/components/AddHostDialog';
import HostCard from '../features/hosts/components/HostCard';

export default function HostsPage() {
    const { data: hosts, error, refetch } = useQuery(hostsQuery());

    return (
        <main className="main-panel" id="main">
            <div className="detail-title">
                <div className="section-heading">
                    <span className="badge-icon">
                        <Server size={22} aria-hidden="true" />
                    </span>
                    <h1>
                        <span className="highlight pop-word">Hosts</span>
                    </h1>
                </div>
                <AddHostDialog />
            </div>
            {!hosts ? (
                <QueryState label="hosts" error={error} onRetry={() => void refetch()} />
            ) : hosts.length === 0 ? (
                <div className="sticker empty-state">
                    <Server size={24} aria-hidden="true" />
                    <p>No hosts yet. Add the machine whose containers you want to manage.</p>
                </div>
            ) : (
                <div className="app-grid host-grid">
                    {hosts.map((host) => (
                        <HostCard key={host.id} host={host} />
                    ))}
                </div>
            )}
        </main>
    );
}
