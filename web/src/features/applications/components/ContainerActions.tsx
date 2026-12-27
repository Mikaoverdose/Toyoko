import * as Dialog from '@radix-ui/react-dialog';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { OctagonX, Pause, Play, RotateCw, Square, Trash2 } from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import { useState } from 'react';
import { removeContainer, runContainerAction } from '../../../api/mutations';
import type { ContainerAction } from '../../../api/mutations';
import { hostKey } from '../../../api/queries';
import StickerDialog from '../../../components/common/StickerDialog';
import { useHost } from '../../../hooks/useHost';

type Step = ContainerAction | 'remove';

const labels: Record<Step, { label: string; icon: LucideIcon }> = {
    start: { label: 'Start', icon: Play },
    stop: { label: 'Stop', icon: Square },
    restart: { label: 'Restart', icon: RotateCw },
    pause: { label: 'Pause', icon: Pause },
    unpause: { label: 'Unpause', icon: Play },
    kill: { label: 'Kill', icon: OctagonX },
    remove: { label: 'Remove', icon: Trash2 },
};

// Which actions make sense for Docker's state. Remove is always offered.
function actionsFor(state: string): ContainerAction[] {
    switch (state) {
        case 'running':
            return ['stop', 'restart', 'pause', 'kill'];
        case 'paused':
            return ['unpause', 'kill'];
        case 'restarting':
            return ['stop', 'kill'];
        default:
            return ['start'];
    }
}

// Steps that interrupt a running service ask first.
const confirmText: Partial<Record<Step, string>> = {
    stop: 'It stops serving until started again.',
    kill: 'It gets SIGKILL with no chance to shut down cleanly.',
};

export default function ContainerActions({
    id,
    name,
    state,
    onRemoved,
}: {
    id: string;
    name: string;
    state: string;
    onRemoved: () => void;
}) {
    const host = useHost();
    const queryClient = useQueryClient();
    const [confirming, setConfirming] = useState<Step | null>(null);
    const [removeVolumes, setRemoveVolumes] = useState(false);
    const running = state === 'running' || state === 'paused' || state === 'restarting';

    const mutation = useMutation({
        mutationFn: (step: Step) =>
            step === 'remove'
                ? removeContainer(host, id, { force: running, volumes: removeVolumes })
                : runContainerAction(host, id, step),
        onSuccess: (_data, step) => {
            setConfirming(null);
            if (step === 'remove') onRemoved();
        },
        // Docker events refresh these too; invalidating here covers a dropped socket.
        onSettled: () => queryClient.invalidateQueries({ queryKey: hostKey(host) }),
    });

    const run = (step: Step) => {
        if (confirmText[step] || step === 'remove') {
            mutation.reset();
            setRemoveVolumes(false);
            setConfirming(step);
        } else {
            mutation.mutate(step);
        }
    };

    const button = (step: Step) => {
        const { label, icon: Icon } = labels[step];
        return (
            <button
                key={step}
                className="button button-white"
                type="button"
                disabled={mutation.isPending}
                onClick={() => run(step)}
            >
                <Icon size={16} aria-hidden="true" />
                {mutation.isPending && mutation.variables === step ? `${label}…` : label}
            </button>
        );
    };

    const confirmLabel = confirming ? labels[confirming] : null;

    return (
        <>
            <div className="detail-actions" role="group" aria-label="Container actions">
                {actionsFor(state).map(button)}
                {button('remove')}
            </div>
            {mutation.isError && !confirming && (
                <p role="alert" className="muted">
                    {labels[mutation.variables].label} failed: {mutation.error.message}
                </p>
            )}
            {confirming && confirmLabel && (
                <StickerDialog
                    trigger={<span hidden />}
                    icon={confirmLabel.icon}
                    title={
                        <>
                            {confirmLabel.label} <code>{name}</code>?
                        </>
                    }
                    description={`Confirm ${confirmLabel.label.toLowerCase()} for container ${name}.`}
                    compact
                    open
                    onOpenChange={(open) => {
                        if (!open) setConfirming(null);
                    }}
                >
                    {confirming === 'remove' ? (
                        <>
                            <p>
                                The container is deleted.
                                {running ? ' It is running, so it will be stopped first.' : ''}
                            </p>
                            <label className="check-option">
                                <input
                                    type="checkbox"
                                    checked={removeVolumes}
                                    onChange={(event) => setRemoveVolumes(event.target.checked)}
                                />
                                Also remove its anonymous volumes
                            </label>
                        </>
                    ) : (
                        <p>{confirmText[confirming]}</p>
                    )}
                    {mutation.isError && (
                        <p role="alert" className="muted">
                            Failed: {mutation.error.message}
                        </p>
                    )}
                    <footer className="dialog-actions">
                        <Dialog.Close className="button button-white">Cancel</Dialog.Close>
                        <button
                            className="button"
                            type="button"
                            disabled={mutation.isPending}
                            onClick={() => mutation.mutate(confirming)}
                        >
                            <confirmLabel.icon size={17} aria-hidden="true" />
                            {mutation.isPending ? `${confirmLabel.label}…` : confirmLabel.label}
                        </button>
                    </footer>
                </StickerDialog>
            )}
        </>
    );
}
