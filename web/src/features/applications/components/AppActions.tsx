import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ArrowUpCircle, Download, Rocket, RotateCw } from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import { runAppAction } from '../../../api/mutations';
import { hostKey } from '../../../api/queries';
import { useHost } from '../../../hooks/useHost';
import type { AppAction, Application, Operation } from '../../../types/app.types';
import { operationLabels } from '../../../utils/format';
import EditComposeDialog from './EditComposeDialog';

const icons: Record<AppAction, LucideIcon> = {
    up: Rocket,
    restart: RotateCw,
    pull: Download,
    update: ArrowUpCircle,
};

export default function AppActions({
    app,
    onStarted,
}: {
    app: Application;
    onStarted: (operation: Operation) => void;
}) {
    const host = useHost();
    const queryClient = useQueryClient();
    const mutation = useMutation({
        mutationFn: (action: AppAction) => runAppAction(host, app.id, action),
        onSuccess: onStarted,
        onSettled: () => queryClient.invalidateQueries({ queryKey: hostKey(host) }),
    });
    const busy = mutation.isPending || app.operation !== null;

    // Apps started outside Toyoko are read-only.
    if (!app.managed) return null;

    const button = (action: AppAction, primary = false) => {
        const Icon = icons[action];
        return (
            <button
                key={action}
                className={`button ${primary ? '' : 'button-white'}`}
                type="button"
                disabled={busy}
                onClick={() => mutation.mutate(action)}
            >
                <Icon size={16} aria-hidden="true" />
                {operationLabels[action]}
            </button>
        );
    };

    return (
        <>
            <div className="detail-actions" role="group" aria-label="App actions">
                {app.update && button('update', true)}
                {button('up', !app.update)}
                {app.services.length > 0 && button('restart')}
                {button('pull')}
                <EditComposeDialog app={app} onStarted={onStarted} />
            </div>
            {mutation.isError && (
                <p role="alert">
                    {operationLabels[mutation.variables]} failed: {mutation.error.message}
                </p>
            )}
        </>
    );
}
