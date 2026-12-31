import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowUpCircle, CircleAlert, CircleCheck, LoaderCircle, RefreshCw } from 'lucide-react';
import { ApiError } from '../../../api/client';
import { checkToyoko, updateToyoko } from '../../../api/mutations';
import { toyokoQuery } from '../../../api/queries';
import ConfirmDialog from '../../../components/common/ConfirmDialog';
import UpdateChip from '../../../components/common/UpdateChip';
import type { Host } from '../../../types/host.types';

// Checks for a newer Toyoko on one host, and installs it. It stays mounted while
// the host is offline, which it is for a moment during every update.
export default function ToyokoUpdate({ host }: { host: Host }) {
    const queryClient = useQueryClient();
    const { data: status, error } = useQuery({
        ...toyokoQuery(host.id),
        enabled: host.online,
    });
    const check = useMutation({
        mutationFn: () => checkToyoko(host.id),
        onSuccess: (status) => queryClient.setQueryData(toyokoQuery(host.id).queryKey, status),
    });
    const update = useMutation({
        mutationFn: () => updateToyoko(host.id),
        onSuccess: (status) => queryClient.setQueryData(toyokoQuery(host.id).queryKey, status),
    });

    if (!host.online && status?.state !== 'updating') return null;
    if (!status) {
        if (!error) return null;
        const tooOld = error instanceof ApiError && error.status === 404;
        return (
            <p className="muted">
                {tooOld
                    ? 'This agent is too old to update from here. Update it by hand once.'
                    : `Can’t check for updates: ${error.message}`}
            </p>
        );
    }

    const { state, server } = status;
    return (
        <>
            <div className="detail-actions" role="group" aria-label="Toyoko version">
                {state === 'updating' ? (
                    <span className="chip status-progressing" role="status">
                        <LoaderCircle size={14} aria-hidden="true" />
                        Updating Toyoko…
                    </span>
                ) : (
                    <>
                        {state === 'current' && (
                            <span className="chip status-healthy">
                                <CircleCheck size={14} aria-hidden="true" />
                                Toyoko is up to date
                            </span>
                        )}
                        {state === 'outdated' && <UpdateChip />}
                        {state === 'failed' && (
                            <span className="chip status-degraded">
                                <CircleAlert size={14} aria-hidden="true" />
                                Update failed
                            </span>
                        )}
                        {(state === 'outdated' || state === 'failed') && (
                            <ConfirmDialog
                                trigger={
                                    <button className="button" type="button">
                                        <ArrowUpCircle size={16} aria-hidden="true" />
                                        Update Toyoko
                                    </button>
                                }
                                icon={ArrowUpCircle}
                                action="Update"
                                name={`Toyoko on ${host.name}`}
                                onConfirm={() => update.mutateAsync()}
                            >
                                <p>
                                    {server
                                        ? 'This restarts the server and its agent, so this page can’t connect for a moment. '
                                        : 'This restarts the agent, so the host is offline for a moment. '}
                                    Your apps keep running.
                                </p>
                                {server && (
                                    <p>
                                        Update your other hosts first: an agent that is too old for
                                        the new server can’t connect, and then has to be updated by
                                        hand.
                                    </p>
                                )}
                            </ConfirmDialog>
                        )}
                        <button
                            className="button button-white"
                            type="button"
                            disabled={check.isPending}
                            onClick={() => check.mutate()}
                        >
                            <RefreshCw size={16} aria-hidden="true" />
                            {check.isPending ? 'Checking…' : 'Check for updates'}
                        </button>
                    </>
                )}
            </div>
            {check.isError && <p role="alert">Check failed: {check.error.message}</p>}
            {state === 'failed' && <pre className="code-box">{status.output}</pre>}
            {update.isSuccess && (state === 'current' || state === 'unknown') && (
                <p role="status">
                    Toyoko was updated. {/* This page still runs the old version's code. */}
                    {server && (
                        <button
                            className="button"
                            type="button"
                            onClick={() => window.location.reload()}
                        >
                            Reload the page
                        </button>
                    )}
                </p>
            )}
        </>
    );
}
