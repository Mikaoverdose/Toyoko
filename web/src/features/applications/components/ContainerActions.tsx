import { useMutation, useQueryClient } from '@tanstack/react-query';
import { OctagonX, Play, RotateCw, Square, Trash2 } from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import { useState } from 'react';
import type { ReactNode } from 'react';
import { deleteContainer, runContainerAction } from '../../../api/mutations';
import type { ContainerAction } from '../../../api/mutations';
import { hostKey } from '../../../api/queries';
import ConfirmDialog from '../../../components/common/ConfirmDialog';
import { useHost } from '../../../hooks/useHost';

const labels = {
    start: { label: 'Start', icon: Play },
    restart: { label: 'Restart', icon: RotateCw },
    unpause: { label: 'Unpause', icon: Play },
} satisfies Partial<Record<ContainerAction, { label: string; icon: LucideIcon }>>;

type SafeAction = keyof typeof labels;

// The action that makes sense for Docker's state and needs no confirmation.
function actionFor(state: string): SafeAction | null {
    switch (state) {
        case 'running':
            return 'restart';
        case 'paused':
            return 'unpause';
        case 'restarting':
            return null;
        default:
            return 'start';
    }
}

export default function ContainerActions({
    id,
    name,
    state,
    onDeleted,
}: {
    id: string;
    name: string;
    state: string;
    onDeleted: () => void;
}) {
    const host = useHost();
    const queryClient = useQueryClient();
    const [deleteVolumes, setDeleteVolumes] = useState(false);
    // Docker events refresh these too; invalidating here covers a dropped socket.
    const refresh = () => queryClient.invalidateQueries({ queryKey: hostKey(host) });
    const mutation = useMutation({
        mutationFn: (action: SafeAction) => runContainerAction(host, id, action),
        onSettled: refresh,
    });
    const action = actionFor(state);
    const shown = action && labels[action];
    const active = state === 'running' || state === 'paused' || state === 'restarting';

    const confirmed = (
        label: string,
        Icon: LucideIcon,
        onConfirm: () => Promise<unknown>,
        text: ReactNode,
    ) => (
        <ConfirmDialog
            trigger={
                <button
                    className="button button-white"
                    type="button"
                    // A choice made before cancelling must not come back.
                    onClick={() => setDeleteVolumes(false)}
                >
                    <Icon size={16} aria-hidden="true" />
                    {label}
                </button>
            }
            icon={Icon}
            action={label}
            name={name}
            onConfirm={onConfirm}
        >
            {text}
        </ConfirmDialog>
    );

    return (
        <>
            <div className="detail-actions" role="group" aria-label="Container actions">
                {action && shown && (
                    <button
                        className="button button-white"
                        type="button"
                        disabled={mutation.isPending}
                        onClick={() => mutation.mutate(action)}
                    >
                        <shown.icon size={16} aria-hidden="true" />
                        {mutation.isPending ? `${labels[mutation.variables].label}…` : shown.label}
                    </button>
                )}
                {active &&
                    state !== 'paused' &&
                    confirmed(
                        'Stop',
                        Square,
                        () => runContainerAction(host, id, 'stop').finally(refresh),
                        <p>It stays down until you start it again.</p>,
                    )}
                {active &&
                    confirmed(
                        'Kill',
                        OctagonX,
                        () => runContainerAction(host, id, 'kill').finally(refresh),
                        <p>
                            It ends at once, with no chance to save its work. Try Stop first if it
                            still responds.
                        </p>,
                    )}
                {confirmed(
                    'Delete',
                    Trash2,
                    async () => {
                        await deleteContainer(host, id, {
                            force: active,
                            volumes: deleteVolumes,
                        }).finally(refresh);
                        onDeleted();
                    },
                    <>
                        <p>
                            {active && 'It is still running and will be killed first. '}
                            Everything it saved outside its volumes is lost. This can’t be undone.
                        </p>
                        <label className="check-option">
                            <input
                                type="checkbox"
                                checked={deleteVolumes}
                                onChange={(event) => setDeleteVolumes(event.target.checked)}
                            />
                            Also delete its unnamed volumes
                        </label>
                    </>,
                )}
            </div>
            {mutation.isError && (
                <p role="alert" className="muted">
                    {labels[mutation.variables].label} failed: {mutation.error.message}
                </p>
            )}
        </>
    );
}
