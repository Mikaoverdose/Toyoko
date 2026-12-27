import { useMutation, useQuery } from '@tanstack/react-query';
import { FilePen, Rocket } from 'lucide-react';
import { useState } from 'react';
import { runAppAction, saveCompose } from '../../../api/mutations';
import { composeQuery } from '../../../api/queries';
import QueryState from '../../../components/common/QueryState';
import StickerDialog from '../../../components/common/StickerDialog';
import { useHost } from '../../../hooks/useHost';
import type { Application, ComposeFiles, Operation } from '../../../types/app.types';
import ComposeFields from './ComposeFields';

export default function EditComposeDialog({
    app,
    onStarted,
}: {
    app: Application;
    onStarted: (operation: Operation) => void;
}) {
    const [open, setOpen] = useState(false);
    // Kept when the dialog closes, so a stray click doesn't lose edits. It
    // carries the version it started from; Cancel drops it.
    const [draft, setDraft] = useState<ComposeFiles | null>(null);

    function finish() {
        setDraft(null);
        setOpen(false);
    }

    return (
        <StickerDialog
            trigger={
                <button className="button button-white" type="button" disabled={!!app.operation}>
                    <FilePen size={16} aria-hidden="true" />
                    Edit compose
                </button>
            }
            icon={FilePen}
            title={
                <>
                    Edit <span className="highlight">{app.name}</span>
                </>
            }
            description={`Edit the compose file and .env of ${app.name}.`}
            open={open}
            onOpenChange={setOpen}
        >
            <Editor
                app={app}
                draft={draft}
                onDraft={setDraft}
                onFinish={finish}
                onStarted={onStarted}
            />
        </StickerDialog>
    );
}

// Mounted only while the dialog is open, so the files are read when needed.
function Editor({
    app,
    draft,
    onDraft,
    onFinish,
    onStarted,
}: {
    app: Application;
    draft: ComposeFiles | null;
    onDraft: (files: ComposeFiles) => void;
    onFinish: () => void;
    onStarted: (operation: Operation) => void;
}) {
    const host = useHost();
    const { data, error, refetch } = useQuery(composeQuery(host, app.id));
    const files = draft ?? data;

    const mutation = useMutation({
        mutationFn: async ({ files, deploy }: { files: ComposeFiles; deploy: boolean }) => {
            await saveCompose(host, app.id, files);
            return deploy ? runAppAction(host, app.id, 'up') : null;
        },
        onSuccess: (operation) => {
            if (operation) onStarted(operation);
            onFinish();
        },
    });

    if (!files)
        return <QueryState label="compose file" error={error} onRetry={() => void refetch()} />;

    return (
        <form
            className="dialog-form"
            onSubmit={(event) => {
                event.preventDefault();
                mutation.mutate({
                    files,
                    deploy:
                        (event.nativeEvent as SubmitEvent).submitter?.getAttribute('value') !==
                        'save',
                });
            }}
        >
            {app.adopted && (
                <p className="muted">
                    This app was started outside Toyoko. Saving changes its original files.
                </p>
            )}
            <ComposeFields files={files} onChange={(edited) => onDraft({ ...files, ...edited })} />
            {mutation.isError && (
                <p className="error-text" role="alert">
                    {mutation.error.message}
                </p>
            )}
            <footer className="dialog-actions">
                <button className="button button-white" type="button" onClick={onFinish}>
                    Cancel
                </button>
                <button
                    className="button button-white"
                    type="submit"
                    value="save"
                    disabled={mutation.isPending}
                >
                    Save only
                </button>
                <button
                    className="button"
                    type="submit"
                    value="deploy"
                    disabled={mutation.isPending}
                >
                    <Rocket size={17} aria-hidden="true" />
                    Save and deploy
                </button>
            </footer>
        </form>
    );
}
