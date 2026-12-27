import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Download, Layers, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { pruneImages, removeImage } from '../api/mutations';
import { diskQuery, hostKey, imagesQuery } from '../api/queries';
import ConfirmDialog from '../components/common/ConfirmDialog';
import UpdateChip from '../components/common/UpdateChip';
import PruneDialog from '../features/resources/components/PruneDialog';
import PullDialog from '../features/resources/components/PullDialog';
import ResourcePage from '../features/resources/components/ResourcePage';
import UsedBy from '../features/resources/components/UsedBy';
import { useHost } from '../hooks/useHost';
import type { Image } from '../types/host.types';
import { formatBytes, shortImage } from '../utils/format';

const imageName = ({ id, tags }: Image) => tags[0] ?? shortImage(id);

function ImageRow({ image, onChanged }: { image: Image; onChanged: () => Promise<unknown> }) {
    const host = useHost();
    const [force, setForce] = useState(false);
    const name = imageName(image);

    return (
        <tr>
            <td>
                {image.tags.length ? (
                    image.tags.map((tag) => <code key={tag}>{tag}</code>)
                ) : (
                    <>
                        <code>{shortImage(image.id)}</code>
                        <span className="muted">untagged</span>
                    </>
                )}
                {image.update && <UpdateChip />}
            </td>
            <td>
                <UsedBy names={image.usedBy} />
            </td>
            <td>{formatBytes(image.size)}</td>
            <td>{new Date(image.created * 1000).toLocaleDateString()}</td>
            <td>
                <div className="table-actions">
                    {image.tags.length > 0 && (
                        <PullDialog
                            image={name}
                            trigger={
                                <button
                                    className="round-button"
                                    type="button"
                                    aria-label={`Pull ${name} again`}
                                    title="Pull again"
                                >
                                    <Download size={17} aria-hidden="true" />
                                </button>
                            }
                        />
                    )}
                    <ConfirmDialog
                        trigger={
                            <button
                                className="round-button"
                                type="button"
                                aria-label={`Remove ${name}`}
                                title="Remove"
                                onClick={() => setForce(false)}
                            >
                                <Trash2 size={17} aria-hidden="true" />
                            </button>
                        }
                        icon={Trash2}
                        action="Remove"
                        name={name}
                        onConfirm={async () => {
                            await removeImage(host, image.id, { force });
                            await onChanged();
                        }}
                    >
                        {image.tags.length > 1 && <p>All its tags go: {image.tags.join(', ')}.</p>}
                        {image.usedBy.length > 0 ? (
                            <>
                                <p>
                                    Used by {image.usedBy.join(', ')}. Docker never removes the
                                    image of a running container.
                                </p>
                                <label className="check-option">
                                    <input
                                        type="checkbox"
                                        checked={force}
                                        onChange={(event) => setForce(event.target.checked)}
                                    />
                                    Remove it even if a stopped container needs it
                                </label>
                            </>
                        ) : (
                            <p>
                                If it was built on this host, only building it again brings it back.
                            </p>
                        )}
                    </ConfirmDialog>
                </div>
            </td>
        </tr>
    );
}

export default function ImagesPage({
    query,
    onClearSearch,
}: {
    query: string;
    onClearSearch: () => void;
}) {
    const host = useHost();
    const queryClient = useQueryClient();
    const images = useQuery(imagesQuery(host));
    const list = images.data ?? [];
    const q = query.toLowerCase();
    const shown = list.filter(({ id, tags, usedBy }) =>
        [id, ...tags, ...usedBy].some((value) => value.toLowerCase().includes(q)),
    );
    const refresh = () => {
        void queryClient.invalidateQueries({ queryKey: diskQuery(host).queryKey });
        return queryClient.invalidateQueries({ queryKey: hostKey(host) });
    };

    return (
        <ResourcePage
            icon={Layers}
            title="Images"
            query={images}
            columns={['Name', 'Used by', 'Size', 'Created']}
            onClearSearch={query ? onClearSearch : undefined}
            actions={
                <>
                    <PruneDialog
                        kind="image"
                        warning="No container uses these. Images from a registry can be pulled again; images built on this host can’t."
                        items={list
                            .filter(({ usedBy }) => !usedBy.length)
                            .map((image) => ({
                                id: image.id,
                                label:
                                    image.tags.join(', ') || `${shortImage(image.id)} (untagged)`,
                                size: image.size,
                                preselected: !image.tags.length,
                            }))}
                        onPrune={async (ids) => {
                            const result = await pruneImages(host, ids);
                            await refresh();
                            return result;
                        }}
                    />
                    <PullDialog
                        trigger={
                            <button className="button" type="button">
                                <Download size={17} aria-hidden="true" />
                                Pull image
                            </button>
                        }
                    />
                </>
            }
        >
            {shown.map((image) => (
                <ImageRow key={image.id} image={image} onChanged={refresh} />
            ))}
        </ResourcePage>
    );
}
