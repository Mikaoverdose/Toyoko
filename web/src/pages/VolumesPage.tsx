import { useQuery, useQueryClient } from '@tanstack/react-query';
import { HardDrive } from 'lucide-react';
import { createVolume } from '../api/mutations';
import { diskQuery, hostKey, volumeSizesQuery, volumesQuery } from '../api/queries';
import CreateDialog from '../features/resources/components/CreateDialog';
import ResourcePage from '../features/resources/components/ResourcePage';
import UsedBy from '../features/resources/components/UsedBy';
import { useHost } from '../hooks/useHost';
import { appLink } from '../routes/paths';
import { formatBytes } from '../utils/format';

export default function VolumesPage({
    query,
    onClearSearch,
}: {
    query: string;
    onClearSearch: () => void;
}) {
    const host = useHost();
    const queryClient = useQueryClient();
    const volumes = useQuery(volumesQuery(host));
    const sizes = useQuery(volumeSizesQuery(host));
    const list = volumes.data ?? [];
    const q = query.toLowerCase();
    const shown = list.filter(({ name, app, usedBy }) =>
        [name, app, ...usedBy].some((value) => value.toLowerCase().includes(q)),
    );
    const refresh = () => {
        void queryClient.invalidateQueries({ queryKey: diskQuery(host).queryKey });
        return queryClient.invalidateQueries({ queryKey: hostKey(host) });
    };

    const size = (name: string) => {
        if (sizes.isPending) return <span className="muted">counting…</span>;
        const bytes = sizes.data?.[name];
        return bytes === undefined ? <span className="muted">—</span> : formatBytes(bytes);
    };

    return (
        <ResourcePage
            icon={HardDrive}
            title="Volumes"
            query={volumes}
            columns={['Name', 'Used by', 'Size', 'Created']}
            onClearSearch={query ? onClearSearch : undefined}
            actions={
                <CreateDialog
                    kind="volume"
                    onCreate={async (name) => {
                        await createVolume(host, name);
                        await refresh();
                    }}
                />
            }
        >
            {shown.map((volume) => (
                <tr key={volume.name}>
                    <td>
                        <code>{volume.name}</code>
                        <span className="muted">
                            {volume.app ? (
                                <a href={appLink(host, volume.app)}>{volume.app}</a>
                            ) : volume.anonymous ? (
                                'anonymous'
                            ) : (
                                volume.driver !== 'local' && volume.driver
                            )}
                        </span>
                    </td>
                    <td>
                        <UsedBy names={volume.usedBy} />
                    </td>
                    <td>{size(volume.name)}</td>
                    <td>{volume.created ? new Date(volume.created).toLocaleDateString() : '—'}</td>
                </tr>
            ))}
        </ResourcePage>
    );
}
