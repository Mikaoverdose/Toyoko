import * as Dialog from '@radix-ui/react-dialog';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Plus, Server } from 'lucide-react';
import { useState } from 'react';
import { addHost } from '../../../api/mutations';
import { hostsQuery } from '../../../api/queries';
import StickerDialog from '../../../components/common/StickerDialog';
import InstallAgent from './InstallAgent';

export default function AddHostDialog() {
    const queryClient = useQueryClient();
    const [name, setName] = useState('');
    const mutation = useMutation({
        mutationFn: addHost,
        onSuccess: () => queryClient.invalidateQueries({ queryKey: hostsQuery().queryKey }),
    });

    return (
        <StickerDialog
            trigger={
                <button className="button" type="button">
                    <Plus size={17} aria-hidden="true" />
                    Add host
                </button>
            }
            icon={Server}
            title={<span className="highlight">Add host</span>}
            description="Connect another machine to Toyoko."
            onOpenChange={(open) => {
                if (!open) return;
                setName('');
                mutation.reset();
            }}
        >
            {mutation.data ? (
                <>
                    <InstallAgent install={mutation.data} />
                    <footer className="dialog-actions">
                        <Dialog.Close className="button">Done</Dialog.Close>
                    </footer>
                </>
            ) : (
                <form
                    className="dialog-form"
                    onSubmit={(event) => {
                        event.preventDefault();
                        mutation.mutate(name);
                    }}
                >
                    <label>
                        Name <span className="muted">what you call this machine</span>
                        <input
                            value={name}
                            placeholder="vps-berlin"
                            required
                            autoFocus
                            maxLength={64}
                            autoComplete="off"
                            onChange={(event) => setName(event.target.value)}
                        />
                    </label>
                    {mutation.isError && (
                        <p className="error-text" role="alert">
                            {mutation.error.message}
                        </p>
                    )}
                    <footer className="dialog-actions">
                        <Dialog.Close className="button button-white">Cancel</Dialog.Close>
                        <button className="button" type="submit" disabled={mutation.isPending}>
                            Next
                        </button>
                    </footer>
                </form>
            )}
        </StickerDialog>
    );
}
