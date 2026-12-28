import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Play, RotateCw } from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import { runContainerAction } from '../../../api/mutations';
import type { ContainerAction } from '../../../api/mutations';
import { hostKey } from '../../../api/queries';
import { useHost } from '../../../hooks/useHost';

const labels: Record<ContainerAction, { label: string; icon: LucideIcon }> = {
    start: { label: 'Start', icon: Play },
    restart: { label: 'Restart', icon: RotateCw },
    unpause: { label: 'Unpause', icon: Play },
};

// The action that makes sense for Docker's state, if any.
function actionFor(state: string): ContainerAction | null {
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

export default function ContainerActions({ id, state }: { id: string; state: string }) {
    const host = useHost();
    const queryClient = useQueryClient();
    const mutation = useMutation({
        mutationFn: (action: ContainerAction) => runContainerAction(host, id, action),
        // Docker events refresh these too; invalidating here covers a dropped socket.
        onSettled: () => queryClient.invalidateQueries({ queryKey: hostKey(host) }),
    });
    const action = actionFor(state);
    const shown = action && labels[action];

    return (
        <>
            {action && shown && (
                <div className="detail-actions" role="group" aria-label="Container actions">
                    <button
                        className="button button-white"
                        type="button"
                        disabled={mutation.isPending}
                        onClick={() => mutation.mutate(action)}
                    >
                        <shown.icon size={16} aria-hidden="true" />
                        {mutation.isPending ? `${labels[mutation.variables].label}…` : shown.label}
                    </button>
                </div>
            )}
            {mutation.isError && (
                <p role="alert" className="muted">
                    {labels[mutation.variables].label} failed: {mutation.error.message}
                </p>
            )}
        </>
    );
}
