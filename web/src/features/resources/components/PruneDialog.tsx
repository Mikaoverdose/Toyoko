import * as Dialog from '@radix-ui/react-dialog';
import { useMutation } from '@tanstack/react-query';
import { Eraser } from 'lucide-react';
import { useState } from 'react';
import StickerDialog from '../../../components/common/StickerDialog';
import type { Pruned } from '../../../types/host.types';
import { formatBytes, plural } from '../../../utils/format';

export type PruneItem = {
    id: string;
    label: string;
    // Unknown while Docker still adds it up.
    size: number | undefined;
    // Ticked from the start, because nobody named it.
    preselected: boolean;
};

// Deletes the ticked unused items, and only those: what comes out of use
// while the dialog is open is not touched.
export default function PruneDialog({
    kind,
    items,
    warning,
    onPrune,
}: {
    kind: 'image' | 'volume';
    items: PruneItem[];
    warning: string;
    onPrune: (ids: string[]) => Promise<Pruned>;
}) {
    const [selected, setSelected] = useState<ReadonlySet<string>>(new Set());
    const mutation = useMutation({ mutationFn: onPrune });
    const chosen = items.filter(({ id }) => selected.has(id));
    const size = chosen.reduce((sum, item) => sum + (item.size ?? 0), 0);
    const all = chosen.length === items.length;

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
                    disabled={!items.length && !mutation.data}
                >
                    <Eraser size={16} aria-hidden="true" />
                    Clean up
                </button>
            }
            icon={Eraser}
            title={
                <>
                    Unused <span className="highlight">{kind}s</span>
                </>
            }
            description={`Choose which unused ${kind}s to delete.`}
            onOpenChange={(open) => {
                if (!open) return;
                mutation.reset();
                setSelected(
                    new Set(items.filter(({ preselected }) => preselected).map(({ id }) => id)),
                );
            }}
        >
            {mutation.data ? (
                <>
                    <p role="status">
                        Deleted {plural(mutation.data.deleted, kind)}
                        {mutation.data.reclaimed >= 0 && (
                            <>
                                , which freed{' '}
                                <strong>{formatBytes(mutation.data.reclaimed)}</strong>
                            </>
                        )}
                        .
                        {mutation.data.kept.length > 0 &&
                            ` Kept ${plural(mutation.data.kept.length, kind)} that came into use.`}
                    </p>
                    <footer className="dialog-actions">
                        <Dialog.Close className="button">Done</Dialog.Close>
                    </footer>
                </>
            ) : (
                <>
                    <p>{warning}</p>
                    <label className="check-option">
                        <input
                            type="checkbox"
                            checked={all}
                            onChange={() =>
                                setSelected(new Set(all ? [] : items.map(({ id }) => id)))
                            }
                        />
                        <strong>All {plural(items.length, `unused ${kind}`)}</strong>
                    </label>
                    <ul className="prune-list">
                        {items.map((item) => (
                            <li key={item.id}>
                                <label className="check-option">
                                    <input
                                        type="checkbox"
                                        checked={selected.has(item.id)}
                                        onChange={() => toggle(item.id)}
                                    />
                                    <code>{item.label}</code>
                                    <span className="muted">
                                        {item.size === undefined ? '…' : formatBytes(item.size)}
                                    </span>
                                </label>
                            </li>
                        ))}
                    </ul>
                    {mutation.isError && <p role="alert">Failed: {mutation.error.message}</p>}
                    <footer className="dialog-actions">
                        <span className="muted">Frees up to {formatBytes(size)}</span>
                        <Dialog.Close className="button button-white">Cancel</Dialog.Close>
                        <button
                            className="button"
                            type="button"
                            disabled={!chosen.length || mutation.isPending}
                            onClick={() => mutation.mutate(chosen.map(({ id }) => id))}
                        >
                            <Eraser size={17} aria-hidden="true" />
                            {mutation.isPending
                                ? 'Deleting…'
                                : `Delete ${plural(chosen.length, kind)}`}
                        </button>
                    </footer>
                </>
            )}
        </StickerDialog>
    );
}
