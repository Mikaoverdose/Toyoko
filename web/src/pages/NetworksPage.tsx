import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Network as NetworkIcon } from 'lucide-react';
import { useState } from 'react';
import { createNetwork } from '../api/mutations';
import { hostKey, networksQuery } from '../api/queries';
import CreateDialog from '../features/resources/components/CreateDialog';
import ResourcePage from '../features/resources/components/ResourcePage';
import UsedBy from '../features/resources/components/UsedBy';
import { useHost } from '../hooks/useHost';
import { appLink } from '../routes/paths';

export default function NetworksPage({
    query,
    onClearSearch,
}: {
    query: string;
    onClearSearch: () => void;
}) {
    const host = useHost();
    const queryClient = useQueryClient();
    const networks = useQuery(networksQuery(host));
    const [internal, setInternal] = useState(false);
    const q = query.toLowerCase();
    const shown = (networks.data ?? []).filter(({ name, app, containers }) =>
        [name, app, ...containers].some((value) => value.toLowerCase().includes(q)),
    );
    const refresh = () => queryClient.invalidateQueries({ queryKey: hostKey(host) });

    return (
        <ResourcePage
            icon={NetworkIcon}
            title="Networks"
            query={networks}
            columns={['Name', 'Containers', 'Driver', 'Subnet']}
            onClearSearch={query ? onClearSearch : undefined}
            actions={
                <CreateDialog
                    kind="network"
                    onCreate={async (name) => {
                        await createNetwork(host, { name, internal });
                        await refresh();
                    }}
                >
                    <label className="check-option">
                        <input
                            type="checkbox"
                            checked={internal}
                            onChange={(event) => setInternal(event.target.checked)}
                        />
                        Internal: no way out to the internet
                    </label>
                </CreateDialog>
            }
        >
            {shown.map((network) => (
                <tr key={network.id}>
                    <td>
                        <code>{network.name}</code>
                        <span className="muted">
                            {network.app ? (
                                <a href={appLink(host, network.app)}>{network.app}</a>
                            ) : (
                                network.builtin && 'part of Docker'
                            )}
                        </span>
                    </td>
                    <td>
                        <UsedBy names={network.containers} />
                    </td>
                    <td>
                        {network.driver}
                        {network.internal && <span className="muted"> · internal</span>}
                    </td>
                    <td>
                        {network.subnets.length ? (
                            network.subnets.map((subnet) => <code key={subnet}>{subnet}</code>)
                        ) : (
                            <span className="muted">—</span>
                        )}
                    </td>
                </tr>
            ))}
        </ResourcePage>
    );
}
