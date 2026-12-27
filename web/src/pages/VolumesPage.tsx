import { useQuery, useQueryClient } from '@tanstack/react-query';
import { HardDrive, Trash2 } from 'lucide-react';
import { createVolume, pruneVolumes, removeVolume } from '../api/mutations';
import { diskQuery, hostKey, volumeSizesQuery, volumesQuery } from '../api/queries';
import ConfirmDialog from '../components/common/ConfirmDialog';
import CreateDialog from '../features/resources/components/CreateDialog';
import PruneDialog from '../features/resources/components/PruneDialog';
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
                <>
                    <PruneDialog
                        kind="volume"
                        warning="No container uses these right now, but they can hold the data of an app that was taken down. Deleted volumes can’t be brought back."
                        items={list
                            .filter(({ usedBy }) => !usedBy.length)
                            .map(({ name, app, anonymous }) => ({
                                id: name,
                                label: app ? `${name} (${app})` : name,
                                size: sizes.data?.[name],
                                preselected: anonymous,
                            }))}
                        onPrune={async (names) => {
                            const result = await pruneVolumes(host, names);
                            await refresh();
                            return result;
                        }}
                    />
                    <CreateDialog
                        kind="volume"
                        onCreate={async (name) => {
                            await createVolume(host, name);
                            await refresh();
                        }}
                    />
                </>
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
                    <td>
                        <div className="table-actions">
                            <ConfirmDialog
                                trigger={
                                    <button
                                        className="round-button"
                                        type="button"
                                        aria-label={`Remove ${volume.name}`}
                                        title={
                                            volume.usedBy.length
                                                ? 'In use: remove its containers first'
                                                : 'Remove'
                                        }
                                        disabled={volume.usedBy.length > 0}
                                    >
                                        <Trash2 size={17} aria-hidden="true" />
                                    </button>
                                }
                                icon={Trash2}
                                action="Remove"
                                name={volume.name}
                                onConfirm={async () => {
                                    await removeVolume(host, volume.name);
                                    await refresh();
                                }}
                            >
                                <p>
                                    All data in it is deleted for good.
                                    {volume.app && ` It belongs to the app ${volume.app}.`}
                                </p>
                            </ConfirmDialog>
                        </div>
                    </td>
                </tr>
            ))}
        </ResourcePage>
    );
}
