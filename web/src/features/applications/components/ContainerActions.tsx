import { useMutation, useQueryClient } from '@tanstack/react-query';
import { OctagonX, Play, RotateCw, Square } from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';
import { runContainerAction } from '../../../api/mutations';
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
}: {
    id: string;
    name: string;
    state: string;
}) {
    const host = useHost();
    const queryClient = useQueryClient();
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
                <button className="button button-white" type="button">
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
            </div>
            {mutation.isError && (
                <p role="alert" className="muted">
                    {labels[mutation.variables].label} failed: {mutation.error.message}
                </p>
            )}
        </>
    );
}
