import * as Dialog from '@radix-ui/react-dialog';
import { useMutation } from '@tanstack/react-query';
import { Trash2 } from 'lucide-react';
import { useState } from 'react';
import StickerDialog from '../../../components/common/StickerDialog';
import type { Image, Pruned } from '../../../types/host.types';
import { formatBytes, plural, shortImage } from '../../../utils/format';

// Deletes the ticked unused images, and only those: what comes out of use
// while the dialog is open is not touched.
export default function PruneDialog({
    images,
    onPrune,
}: {
    images: Image[];
    onPrune: (ids: string[]) => Promise<Pruned>;
}) {
    const [selected, setSelected] = useState<ReadonlySet<string>>(new Set());
    const mutation = useMutation({ mutationFn: onPrune });
    const chosen = images.filter(({ id }) => selected.has(id));
    const size = chosen.reduce((sum, image) => sum + image.size, 0);
    const all = chosen.length === images.length;

    function toggle(id: string) {
        const next = new Set(selected);
        if (!next.delete(id)) next.add(id);
        setSelected(next);
    }

    return (
        <StickerDialog
            trigger={
                <button
                    className="button button-white"
                    type="button"
                    disabled={!images.length && !mutation.data}
                >
                    <Trash2 size={16} aria-hidden="true" />
                    Delete unused
                </button>
            }
            icon={Trash2}
            title={
                <>
                    Delete <span className="highlight">unused images</span>
                </>
            }
            description="Choose which unused images to delete."
            onOpenChange={(open) => {
                if (!open) return;
                mutation.reset();
                setSelected(new Set());
            }}
        >
            {mutation.data ? (
                <>
                    <p role="status">
                        Deleted {plural(mutation.data.deleted, 'image')}.
                        {mutation.data.kept.length > 0 &&
                            ` Docker kept ${plural(mutation.data.kept.length, 'image')} that something still uses.`}
                    </p>
                    <footer className="dialog-actions">
                        <Dialog.Close className="button">Done</Dialog.Close>
                    </footer>
                </>
            ) : (
                <>
                    <p>
                        No container uses these. Images from a registry can be pulled again; images
                        built on this host are gone for good.
                    </p>
                    <label className="check-option">
                        <input
                            type="checkbox"
                            checked={all}
                            onChange={() =>
                                setSelected(new Set(all ? [] : images.map(({ id }) => id)))
                            }
                        />
                        <strong>All {plural(images.length, 'unused image')}</strong>
                    </label>
                    <ul className="prune-list">
                        {images.map((image) => (
                            <li key={image.id}>
                                <label className="check-option">
                                    <input
                                        type="checkbox"
                                        checked={selected.has(image.id)}
                                        onChange={() => toggle(image.id)}
                                    />
                                    <code>
                                        {image.tags.join(', ') ||
                                            `${shortImage(image.id)} (untagged)`}
                                    </code>
                                    <span className="muted">{formatBytes(image.size)}</span>
                                </label>
                            </li>
                        ))}
                    </ul>
                    {mutation.isError && (
                        <p className="error-text" role="alert">
                            Failed: {mutation.error.message}
                        </p>
                    )}
                    <footer className="dialog-actions">
                        <span className="muted">Frees up to {formatBytes(size)}</span>
                        <Dialog.Close className="button button-white">Cancel</Dialog.Close>
                        <button
                            className="button"
                            type="button"
                            disabled={!chosen.length || mutation.isPending}
                            onClick={() => mutation.mutate(chosen.map(({ id }) => id))}
                        >
                            <Trash2 size={17} aria-hidden="true" />
                            {mutation.isPending
                                ? 'Deleting…'
                                : `Delete ${plural(chosen.length, 'image')}`}
                        </button>
                    </footer>
                </>
            )}
        </StickerDialog>
    );
}
