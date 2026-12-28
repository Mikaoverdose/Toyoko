import { useMutation, useQueryClient } from '@tanstack/react-query';
import { KeyRound } from 'lucide-react';
import { useState } from 'react';
import { login } from '../api/mutations';
import { sessionQuery } from '../api/queries';
import Doodle from '../components/common/Doodle';

export default function LoginPage() {
    const queryClient = useQueryClient();
    const [username, setUsername] = useState('');
    const [password, setPassword] = useState('');
    const mutation = useMutation({
        mutationFn: login,
        onSuccess: () => {
            // Nothing from an earlier login may show up.
            queryClient.removeQueries({
                predicate: ({ queryKey }) => queryKey[0] !== sessionQuery().queryKey[0],
            });
            queryClient.setQueryData(sessionQuery().queryKey, true);
        },
    });

    return (
        <main className="login" id="main">
            <form
                className="sticker widget dialog-form"
                onSubmit={(event) => {
                    event.preventDefault();
                    mutation.mutate({ username, password });
                }}
            >
                <Doodle motif="cat" className="host-cat" />
                <div className="section-heading">
                    <span className="badge-icon">
                        <KeyRound size={22} aria-hidden="true" />
                    </span>
                    <h1>
                        <span className="highlight pop-word">Toyoko</span>
                    </h1>
                </div>
                <label>
                    Username
                    <input
                        type="text"
                        name="username"
                        autoComplete="username"
                        autoCapitalize="none"
                        spellCheck={false}
                        value={username}
                        required
                        autoFocus
                        onChange={(event) => setUsername(event.target.value)}
                    />
                </label>
                <label>
                    Password
                    <input
                        type="password"
                        autoComplete="current-password"
                        value={password}
                        required
                        onChange={(event) => setPassword(event.target.value)}
                    />
                </label>
                {mutation.isError && (
                    <p className="error-text" role="alert">
                        {mutation.error.message}
                    </p>
                )}
                <button className="button" type="submit" disabled={mutation.isPending}>
                    {mutation.isPending ? 'Logging in…' : 'Log in'}
                </button>
                <p className="muted">
                    First time here? The username is <code>admin</code>, and the password is in the
                    file <code>initial-password</code> in the server’s data folder.
                </p>
            </form>
        </main>
    );
}
