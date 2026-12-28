import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { LogOut, SlidersHorizontal } from 'lucide-react';
import { useState } from 'react';
import { changePassword, changeUsername, logout } from '../api/mutations';
import { sessionQuery } from '../api/queries';
import ThemePicker from '../components/common/ThemePicker';
import type { Theme } from '../config/themes';

const minPassword = 12;

function UsernameForm({ username }: { username: string }) {
    const queryClient = useQueryClient();
    const [change, setChange] = useState({ username, current: '' });
    const mutation = useMutation({
        mutationFn: changeUsername,
        onSuccess: () => {
            setChange((change) => ({ ...change, current: '' }));
            return queryClient.invalidateQueries(sessionQuery());
        },
    });

    return (
        <form
            className="dialog-form"
            onSubmit={(event) => {
                event.preventDefault();
                mutation.mutate(change);
            }}
        >
            <label>
                Username
                <input
                    type="text"
                    name="username"
                    autoComplete="username"
                    autoCapitalize="none"
                    spellCheck={false}
                    maxLength={64}
                    value={change.username}
                    required
                    onChange={(event) => setChange({ ...change, username: event.target.value })}
                />
            </label>
            <label>
                Current password
                <input
                    type="password"
                    autoComplete="current-password"
                    value={change.current}
                    required
                    onChange={(event) => setChange({ ...change, current: event.target.value })}
                />
            </label>
            {mutation.isError && (
                <p className="error-text" role="alert">
                    {mutation.error.message}
                </p>
            )}
            {mutation.isSuccess && <p role="status">Username changed.</p>}
            <footer className="dialog-actions">
                <button className="button" type="submit" disabled={mutation.isPending}>
                    Change username
                </button>
            </footer>
        </form>
    );
}

function PasswordForm({ username }: { username: string }) {
    const queryClient = useQueryClient();
    const [passwords, setPasswords] = useState({ current: '', new: '' });
    const mutation = useMutation({
        mutationFn: changePassword,
        onSuccess: () => {
            setPasswords({ current: '', new: '' });
            return queryClient.invalidateQueries(sessionQuery());
        },
    });

    return (
        <form
            className="dialog-form"
            onSubmit={(event) => {
                event.preventDefault();
                mutation.mutate(passwords);
            }}
        >
            <input
                type="text"
                name="username"
                autoComplete="username"
                value={username}
                readOnly
                hidden
            />
            <label>
                Current password
                <input
                    type="password"
                    autoComplete="current-password"
                    value={passwords.current}
                    required
                    onChange={(event) =>
                        setPasswords({ ...passwords, current: event.target.value })
                    }
                />
            </label>
            <label>
                New password <span className="muted">at least {minPassword} characters</span>
                <input
                    type="password"
                    autoComplete="new-password"
                    minLength={minPassword}
                    value={passwords.new}
                    required
                    onChange={(event) => setPasswords({ ...passwords, new: event.target.value })}
                />
            </label>
            {mutation.isError && (
                <p className="error-text" role="alert">
                    {mutation.error.message}
                </p>
            )}
            {mutation.isSuccess && (
                <p role="status">Password changed. Every other browser is logged out.</p>
            )}
            <footer className="dialog-actions">
                <button className="button" type="submit" disabled={mutation.isPending}>
                    Change password
                </button>
            </footer>
        </form>
    );
}

export default function SettingsPage({
    theme,
    onThemeChange,
}: {
    theme: Theme;
    onThemeChange: (theme: Theme) => void;
}) {
    const queryClient = useQueryClient();
    const { data: session } = useQuery(sessionQuery());
    const end = useMutation({
        mutationFn: logout,
        onSuccess: () => queryClient.setQueryData(sessionQuery().queryKey, null),
    });

    return (
        <main className="main-panel" id="main">
            <div className="section-heading">
                <span className="badge-icon">
                    <SlidersHorizontal size={22} aria-hidden="true" />
                </span>
                <h1>
                    <span className="highlight pop-word">Settings</span>
                </h1>
            </div>
            <section className="sticker widget settings" aria-labelledby="appearance-heading">
                <h2 id="appearance-heading">
                    <span className="highlight">Appearance</span>
                </h2>
                <ThemePicker theme={theme} onChange={onThemeChange} showLabels />
            </section>
            <section className="sticker widget settings" aria-labelledby="login-heading">
                <h2 id="login-heading">
                    <span className="highlight">Login</span>
                </h2>
                {session && (
                    <>
                        <UsernameForm username={session.username} />
                        <PasswordForm username={session.username} />
                    </>
                )}
                <div className="detail-actions">
                    <button
                        className="button button-white"
                        type="button"
                        disabled={end.isPending}
                        onClick={() => end.mutate()}
                    >
                        <LogOut size={16} aria-hidden="true" />
                        Log out
                    </button>
                    {end.isError && <p role="alert">{end.error.message}</p>}
                </div>
            </section>
        </main>
    );
}
