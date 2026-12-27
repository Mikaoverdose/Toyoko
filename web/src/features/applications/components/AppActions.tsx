import * as Dialog from '@radix-ui/react-dialog';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import {
    ArrowUpCircle,
    Download,
    HandHeart,
    PowerOff,
    Rocket,
    RotateCw,
    Trash2,
} from 'lucide-react';
import type { LucideIcon } from 'lucide-react';
import { useState } from 'react';
import { adoptApp, deleteApp, runAppAction } from '../../../api/mutations';
import { hostKey } from '../../../api/queries';
import StickerDialog from '../../../components/common/StickerDialog';
import { useHost } from '../../../hooks/useHost';
import type { AppAction, Application, Operation } from '../../../types/app.types';
import { operationLabels } from '../../../utils/format';
import EditComposeDialog from './EditComposeDialog';

type Step = AppAction | 'delete';

const icons: Record<Step, LucideIcon> = {
    up: Rocket,
    restart: RotateCw,
    pull: Download,
    update: ArrowUpCircle,
    down: PowerOff,
    delete: Trash2,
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
    const [confirming, setConfirming] = useState<'down' | 'delete' | null>(null);
    const [volumes, setVolumes] = useState(false);
    const refresh = () => queryClient.invalidateQueries({ queryKey: hostKey(host) });

    const adopt = useMutation({ mutationFn: () => adoptApp(host, app.id), onSettled: refresh });
    const mutation = useMutation({
        mutationFn: (step: Step) =>
            step === 'delete'
                ? deleteApp(host, app.id, { volumes })
                : runAppAction(host, app.id, step),
        onSuccess: (operation) => {
            setConfirming(null);
            onStarted(operation);
        },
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

    const run = (step: Step) => {
        mutation.reset();
        if (step === 'down' || step === 'delete') {
            setVolumes(false);
            setConfirming(step);
        } else {
            mutation.mutate(step);
        }
    };

    const button = (step: Step, primary = false) => {
        const Icon = icons[step];
        return (
            <button
                key={step}
                className={`button ${primary ? '' : 'button-white'}`}
                type="button"
                disabled={busy}
                onClick={() => run(step)}
            >
                <Icon size={16} aria-hidden="true" />
                {operationLabels[step]}
            </button>
        );
    };

    const ConfirmIcon = confirming ? icons[confirming] : null;

    return (
        <>
            <div className="detail-actions" role="group" aria-label="App actions">
                {app.update && button('update', true)}
                {button('up', !app.update)}
                {app.services.length > 0 && button('restart')}
                {button('pull')}
                <EditComposeDialog app={app} onStarted={onStarted} />
                {app.services.length > 0 && button('down')}
                {button('delete')}
            </div>
            {mutation.isError && !confirming && (
                <p role="alert">
                    {operationLabels[mutation.variables]} failed: {mutation.error.message}
                </p>
            )}
            {confirming && ConfirmIcon && (
                <StickerDialog
                    trigger={<span hidden />}
                    icon={ConfirmIcon}
                    title={
                        <>
                            {operationLabels[confirming]} <code>{app.name}</code>?
                        </>
                    }
                    description={`Confirm ${operationLabels[confirming].toLowerCase()} for ${app.name}.`}
                    compact
                    open
                    onOpenChange={(open) => {
                        if (!open) setConfirming(null);
                    }}
                >
                    {confirming === 'down' ? (
                        <p>
                            Its containers and networks are removed, so it stops serving. Volumes
                            and files stay; Deploy brings it back.
                        </p>
                    ) : (
                        <>
                            <p>
                                Its containers and networks are removed, and Toyoko forgets the app.
                                {app.adopted
                                    ? ' Its compose file stays where it is.'
                                    : ' Its compose file and .env are deleted; other files in its folder stay.'}
                            </p>
                            <label className="check-option">
                                <input
                                    type="checkbox"
                                    checked={volumes}
                                    onChange={(event) => setVolumes(event.target.checked)}
                                />
                                Also delete its volumes and all data in them
                            </label>
                        </>
                    )}
                    {mutation.isError && <p role="alert">Failed: {mutation.error.message}</p>}
                    <footer className="dialog-actions">
                        <Dialog.Close className="button button-white">Cancel</Dialog.Close>
                        <button
                            className="button"
                            type="button"
                            disabled={busy}
                            onClick={() => mutation.mutate(confirming)}
                        >
                            <ConfirmIcon size={17} aria-hidden="true" />
                            {operationLabels[confirming]}
                        </button>
                    </footer>
                </StickerDialog>
            )}
        </>
    );
}
