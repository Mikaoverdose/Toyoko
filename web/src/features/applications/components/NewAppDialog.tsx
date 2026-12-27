import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Plus, Rocket } from 'lucide-react';
import { useState } from 'react';
import { createApp, runAppAction } from '../../../api/mutations';
import { hostKey } from '../../../api/queries';
import StickerDialog from '../../../components/common/StickerDialog';
import { useHost } from '../../../hooks/useHost';
import { appLink } from '../../../routes/paths';
import ComposeFields from './ComposeFields';

const empty = { name: '', compose: '', env: '' };

export default function NewAppDialog() {
    const host = useHost();
    const queryClient = useQueryClient();
    const [open, setOpen] = useState(false);
    // Kept when the dialog closes, so a stray click doesn't lose a long file.
    const [app, setApp] = useState(empty);

    const mutation = useMutation({
        mutationFn: async (deploy: boolean) => {
            const { id } = await createApp(host, app);
            // The app exists from here on. If deploying can't start, its page is
            // still the right place to go and has the button to try again.
            if (deploy) await runAppAction(host, id, 'up').catch(() => undefined);
            return id;
        },
        onSuccess: (id) => {
            setOpen(false);
            setApp(empty);
            window.location.hash = appLink(host, id);
            return queryClient.invalidateQueries({ queryKey: hostKey(host) });
        },
    });

    function cancel() {
        setApp(empty);
        mutation.reset();
        setOpen(false);
    }

    return (
        <StickerDialog
            trigger={
                <button className="button" type="button">
                    <Plus size={17} aria-hidden="true" />
                    New app
                </button>
            }
            icon={Plus}
            title={<span className="highlight">New app</span>}
            description="Create an application from a compose file."
            open={open}
            onOpenChange={setOpen}
        >
            <form
                className="dialog-form"
                onSubmit={(event) => {
                    event.preventDefault();
                    mutation.mutate(
                        (event.nativeEvent as SubmitEvent).submitter?.getAttribute('value') !==
                            'save',
                    );
                }}
            >
                <label>
                    App name
                    <input
                        value={app.name}
                        placeholder="my-app"
                        required
                        maxLength={63}
                        pattern="[a-z0-9][a-z0-9_\-]*"
                        title="Lowercase letters, numbers, - and _"
                        autoCapitalize="off"
                        autoComplete="off"
                        spellCheck={false}
                        onChange={(event) => setApp({ ...app, name: event.target.value })}
                    />
                </label>
                <ComposeFields files={app} onChange={(files) => setApp({ ...app, ...files })} />
                {mutation.isError && (
                    <p className="error-text" role="alert">
                        {mutation.error.message}
                    </p>
                )}
                <footer className="dialog-actions">
                    <button className="button button-white" type="button" onClick={cancel}>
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
                        Create and deploy
                    </button>
                </footer>
            </form>
        </StickerDialog>
    );
}
