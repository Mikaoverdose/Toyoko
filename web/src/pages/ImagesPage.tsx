import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Download, Layers } from 'lucide-react';
import { pruneImages } from '../api/mutations';
import { diskQuery, hostKey, imagesQuery } from '../api/queries';
import UpdateChip from '../components/common/UpdateChip';
import PruneDialog from '../features/resources/components/PruneDialog';
import PullDialog from '../features/resources/components/PullDialog';
import ResourcePage from '../features/resources/components/ResourcePage';
import UsedBy from '../features/resources/components/UsedBy';
import { useHost } from '../hooks/useHost';
import type { Image } from '../types/host.types';
import { formatBytes, shortImage } from '../utils/format';

const imageName = ({ id, tags }: Image) => tags[0] ?? shortImage(id);

function ImageRow({ image }: { image: Image }) {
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

    return (
        <ResourcePage
            icon={Layers}
            title="Images"
            rowActions
            query={images}
            columns={['Name', 'Used by', 'Size', 'Created']}
            onClearSearch={query ? onClearSearch : undefined}
            actions={
                <>
                    <PruneDialog
                        images={list.filter(({ usedBy }) => !usedBy.length)}
                        onPrune={async (ids) => {
                            const result = await pruneImages(host, ids);
                            void queryClient.invalidateQueries({
                                queryKey: diskQuery(host).queryKey,
                            });
                            await queryClient.invalidateQueries({ queryKey: hostKey(host) });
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
                <ImageRow key={image.id} image={image} />
            ))}
        </ResourcePage>
    );
}
