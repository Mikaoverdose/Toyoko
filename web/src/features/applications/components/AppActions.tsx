import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ArrowUpCircle, Download, HandHeart, Rocket, RotateCw } from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import { adoptApp, runAppAction } from '../../../api/mutations';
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
    const refresh = () => queryClient.invalidateQueries({ queryKey: hostKey(host) });

    const adopt = useMutation({ mutationFn: () => adoptApp(host, app.id), onSettled: refresh });
    const mutation = useMutation({
        mutationFn: (action: AppAction) => runAppAction(host, app.id, action),
        onSuccess: onStarted,
        onSettled: refresh,
    });
    const busy = mutation.isPending || app.operation !== null;

    if (!app.managed) {
        return (
            <div className="detail-actions">
                <button
                    className="button button-white"
                    type="button"
                    disabled={adopt.isPending}
                    onClick={() => adopt.mutate()}
                >
                    <HandHeart size={16} aria-hidden="true" />
                    Manage with Toyoko
                </button>
                {adopt.isError ? (
                    <p role="alert">Can’t manage this app: {adopt.error.message}</p>
                ) : (
                    <p className="muted">
                        Started outside Toyoko, so it is read-only. Managing it changes nothing by
                        itself.
                    </p>
                )}
            </div>
        );
    }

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
