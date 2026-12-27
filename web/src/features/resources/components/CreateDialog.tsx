import * as Dialog from '@radix-ui/react-dialog';
import { useMutation } from '@tanstack/react-query';
import { Plus } from 'lucide-react';
import { useState } from 'react';
import type { ReactNode } from 'react';
import StickerDialog from '../../../components/common/StickerDialog';

// Makes a volume or network from a name, plus whatever options are children.
export default function CreateDialog({
    kind,
    children,
    onCreate,
}: {
    kind: 'volume' | 'network';
    children?: ReactNode;
    onCreate: (name: string) => Promise<unknown>;
}) {
    const [open, setOpen] = useState(false);
    const [name, setName] = useState('');
    const mutation = useMutation({ mutationFn: onCreate, onSuccess: () => setOpen(false) });

    return (
        <StickerDialog
            trigger={
                <button className="button" type="button">
                    <Plus size={17} aria-hidden="true" />
                    New {kind}
                </button>
            }
            icon={Plus}
            title={<span className="highlight">New {kind}</span>}
            description={`Create a ${kind}.`}
            compact
            open={open}
            onOpenChange={(next) => {
                mutation.reset();
                setName('');
                setOpen(next);
            }}
        >
            <form
                className="dialog-form"
                onSubmit={(event) => {
                    event.preventDefault();
                    mutation.mutate(name);
                }}
            >
                <label>
                    Name
                    <input
                        value={name}
                        required
                        autoFocus
                        maxLength={128}
                        pattern="[a-zA-Z0-9][a-zA-Z0-9_.\-]*"
                        title="Letters, numbers, ., - and _"
                        autoCapitalize="off"
                        autoComplete="off"
                        spellCheck={false}
                        onChange={(event) => setName(event.target.value)}
                    />
                </label>
                {children}
                {mutation.isError && (
                    <p className="error-text" role="alert">
                        {mutation.error.message}
                    </p>
                )}
                <footer className="dialog-actions">
                    <Dialog.Close className="button button-white">Cancel</Dialog.Close>
                    <button className="button" type="submit" disabled={mutation.isPending}>
                        Create
                    </button>
                </footer>
            </form>
        </StickerDialog>
    );
}
