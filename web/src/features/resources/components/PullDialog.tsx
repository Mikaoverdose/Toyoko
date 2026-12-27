import { useQueryClient } from '@tanstack/react-query';
import * as Dialog from '@radix-ui/react-dialog';
import { Download, Square } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import type { ReactElement } from 'react';
import { hostPath } from '../../../api/client';
import { hostKey } from '../../../api/queries';
import { openStream } from '../../../api/socket';
import StickerDialog from '../../../components/common/StickerDialog';
import { useHost } from '../../../hooks/useHost';
import type { PullProgress } from '../../../types/host.types';
import { formatBytes, plural } from '../../../utils/format';

type Pull = {
    layers: Record<string, PullProgress>;
    // Docker's last word about the whole image.
    message: string;
    // undefined while it runs, null when done, else why it failed.
    ended?: string | null;
};

const start: Pull = { layers: {}, message: '' };

function addStep(pull: Pull, step: PullProgress): Pull {
    // The first message has the tag in place of a layer.
    if (!step.layer || step.status.startsWith('Pulling from'))
        return { ...pull, message: step.status };
    const before = pull.layers[step.layer];
    return {
        ...pull,
        layers: {
            ...pull.layers,
            // Unpacking counts from zero again; the bar shows the download.
            [step.layer]:
                step.status === 'Downloading' || !before
                    ? step
                    : { ...before, status: step.status, current: before.total },
        },
    };
}

// Pulls an image and shows how far it is. Leaving the page stops the pull.
export default function PullDialog({
    trigger,
    image = '',
}: {
    trigger: ReactElement;
    image?: string;
}) {
    const host = useHost();
    const queryClient = useQueryClient();
    const [open, setOpen] = useState(false);
    const [ref, setRef] = useState(image);
    const [pull, setPull] = useState<Pull | null>(null);
    const stream = useRef<ReturnType<typeof openStream>>(null);
    const running = pull !== null && pull.ended === undefined;

    useEffect(() => () => stream.current?.close(), []);

    function run() {
        setPull(start);
        stream.current = openStream(
            `${hostPath(host, 'images', 'pull')}?${new URLSearchParams({ ref: ref.trim() })}`,
            {
                onMessage: ({ data }) =>
                    setPull((current) =>
                        addStep(current ?? start, JSON.parse(data) as PullProgress),
                    ),
                onEnd: (ended) => {
                    setPull((current) => ({ ...(current ?? start), ended }));
                    void queryClient.invalidateQueries({ queryKey: hostKey(host) });
                },
            },
        );
    }

    function stop() {
        stream.current?.close();
        setPull(null);
    }

    const layers = Object.values(pull?.layers ?? {});
    const total = layers.reduce((sum, layer) => sum + layer.total, 0);
    const current = layers.reduce((sum, layer) => sum + layer.current, 0);

    return (
        <StickerDialog
            trigger={trigger}
            icon={Download}
            title={<span className="highlight">Pull image</span>}
            description="Download an image from a registry."
            compact
            open={open}
            onOpenChange={(next) => {
                // A click beside the dialog must not throw away a long download.
                if (running) return;
                if (next) {
                    setRef(image);
                    setPull(null);
                }
                setOpen(next);
            }}
        >
            <form
                className="dialog-form"
                onSubmit={(event) => {
                    event.preventDefault();
                    run();
                }}
            >
                <label>
                    Image
                    <input
                        value={ref}
                        placeholder="nginx:alpine"
                        required
                        autoFocus
                        disabled={running}
                        autoCapitalize="off"
                        autoComplete="off"
                        spellCheck={false}
                        onChange={(event) => setRef(event.target.value)}
                    />
                </label>
                {running && (
                    <div role="status">
                        <progress
                            className="pull-progress"
                            aria-label="Download"
                            max={total || 1}
                            value={total ? current : undefined}
                        />
                        <p className="muted">
                            {total
                                ? `${formatBytes(current)} of ${formatBytes(total)} · ${plural(layers.length, 'layer')}`
                                : pull.message || 'Asking the registry…'}
                        </p>
                    </div>
                )}
                {pull?.ended === null && <p role="status">{pull.message || 'Done.'}</p>}
                {pull?.ended && (
                    <p className="error-text" role="alert">
                        Pull failed: {pull.ended}
                    </p>
                )}
                <footer className="dialog-actions">
                    {running ? (
                        <button className="button button-white" type="button" onClick={stop}>
                            <Square size={16} aria-hidden="true" />
                            Stop
                        </button>
                    ) : (
                        <Dialog.Close className="button button-white">
                            {pull?.ended === null ? 'Done' : 'Cancel'}
                        </Dialog.Close>
                    )}
                    {pull?.ended !== null && (
                        <button className="button" type="submit" disabled={running}>
                            <Download size={17} aria-hidden="true" />
                            {running ? 'Pulling…' : 'Pull'}
                        </button>
                    )}
                </footer>
            </form>
        </StickerDialog>
    );
}
