import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import * as Dialog from '@radix-ui/react-dialog';
import { CircleAlert, CircleCheck, KeyRound, Trash2 } from 'lucide-react';
import { removeHost, renewHostToken } from '../../../api/mutations';
import { hostInfoQuery, hostsQuery } from '../../../api/queries';
import ConfirmDialog from '../../../components/common/ConfirmDialog';
import StickerDialog from '../../../components/common/StickerDialog';
import { hostLink } from '../../../routes/paths';
import type { Host } from '../../../types/host.types';
import { formatBytes, formatWhen } from '../../../utils/format';
import InstallAgent from './InstallAgent';
import ToyokoUpdate from './ToyokoUpdate';

export default function HostCard({ host }: { host: Host }) {
    const queryClient = useQueryClient();
    const { data: info } = useQuery({ ...hostInfoQuery(host.id), enabled: host.online });
    const refresh = () => queryClient.invalidateQueries({ queryKey: hostsQuery().queryKey });
    const renew = useMutation({ mutationFn: () => renewHostToken(host.id), onSuccess: refresh });

    return (
        <article className="sticker widget">
            <header className="card-heading">
                <h2>
                    <a href={hostLink(host.id, 'dashboard')}>{host.name}</a>
                </h2>
                {host.online ? (
                    <span className="chip status-healthy">
                        <CircleCheck size={14} aria-hidden="true" />
                        Online
                    </span>
                ) : (
                    <span className="chip status-degraded">
                        <CircleAlert size={14} aria-hidden="true" />
                        Offline
                    </span>
                )}
            </header>
            <dl className="facts">
                <div>
                    <dt>Docker</dt>
                    <dd>
                        <code>{info?.dockerVersion ?? '—'}</code>
                    </dd>
                </div>
                <div>
                    <dt>System</dt>
                    <dd>{info ? `${info.os} (${info.arch})` : '—'}</dd>
                </div>
                <div>
                    <dt>CPU / memory</dt>
                    <dd>
                        <strong>
                            {info ? `${info.cpus} cores / ${formatBytes(info.memory)}` : '—'}
                        </strong>
                    </dd>
                </div>
                <div>
                    <dt>Last seen</dt>
                    <dd>
                        {host.online ? 'now' : host.lastSeen ? formatWhen(host.lastSeen) : 'never'}
                    </dd>
                </div>
            </dl>
            <ToyokoUpdate host={host} />
            <div className="detail-actions">
                <StickerDialog
                    trigger={
                        <button
                            className="button button-white"
                            type="button"
                            onClick={() => renew.reset()}
                        >
                            <KeyRound size={16} aria-hidden="true" />
                            New token
                        </button>
                    }
                    icon={KeyRound}
                    title={<>New token for {host.name}</>}
                    description={`Replace the token of ${host.name}.`}
                >
                    {renew.data ? (
                        <>
                            <InstallAgent install={renew.data} />
                            <footer className="dialog-actions">
                                <Dialog.Close className="button">Done</Dialog.Close>
                            </footer>
                        </>
                    ) : (
                        <>
                            <p>
                                The current token stops working at once, and the host is offline
                                until its agent is started again with the new one.
                            </p>
                            {renew.isError && <p role="alert">Failed: {renew.error.message}</p>}
                            <footer className="dialog-actions">
                                <Dialog.Close className="button button-white">Cancel</Dialog.Close>
                                <button
                                    className="button"
                                    type="button"
                                    disabled={renew.isPending}
                                    onClick={() => renew.mutate()}
                                >
                                    Make a new token
                                </button>
                            </footer>
                        </>
                    )}
                </StickerDialog>
                <ConfirmDialog
                    trigger={
                        <button className="button button-white" type="button">
                            <Trash2 size={16} aria-hidden="true" />
                            Remove
                        </button>
                    }
                    icon={Trash2}
                    action="Remove"
                    name={host.name}
                    onConfirm={async () => {
                        await removeHost(host.id);
                        await refresh();
                    }}
                >
                    <p>
                        Toyoko forgets this host and its agent can’t connect anymore. Its
                        containers, apps and data stay as they are.
                    </p>
                </ConfirmDialog>
            </div>
        </article>
    );
}
