import * as Dialog from '@radix-ui/react-dialog';
import { useMutation } from '@tanstack/react-query';
import type { LucideIcon } from 'lucide-react';
import { useState } from 'react';
import type { ReactElement, ReactNode } from 'react';
import StickerDialog from './StickerDialog';

// Asks before running something that can't be taken back.
export default function ConfirmDialog({
    trigger,
    icon: Icon,
    action,
    name,
    children,
    onConfirm,
}: {
    trigger: ReactElement;
    icon: LucideIcon;
    // What the button says, e.g. "Remove".
    action: string;
    name: string;
    children: ReactNode;
    onConfirm: () => Promise<unknown>;
}) {
    const [open, setOpen] = useState(false);
    const mutation = useMutation({ mutationFn: onConfirm, onSuccess: () => setOpen(false) });

    return (
        <StickerDialog
            trigger={trigger}
            icon={Icon}
            title={
                <>
                    {action} <code>{name}</code>?
                </>
            }
            description={`Confirm ${action.toLowerCase()} for ${name}.`}
            compact
            open={open}
            onOpenChange={(next) => {
                mutation.reset();
                setOpen(next);
            }}
        >
            {children}
            {mutation.isError && <p role="alert">Failed: {mutation.error.message}</p>}
            <footer className="dialog-actions">
                <Dialog.Close className="button button-white">Cancel</Dialog.Close>
                <button
                    className="button"
                    type="button"
                    disabled={mutation.isPending}
                    onClick={() => mutation.mutate()}
                >
                    <Icon size={17} aria-hidden="true" />
                    {mutation.isPending ? `${action}…` : action}
                </button>
            </footer>
        </StickerDialog>
    );
}
