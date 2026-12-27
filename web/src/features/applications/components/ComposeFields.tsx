import type { ComposeFiles } from '../../../types/app.types';

type Files = Pick<ComposeFiles, 'compose' | 'env'>;

export default function ComposeFields({
    files,
    onChange,
}: {
    files: Files;
    onChange: (files: Files) => void;
}) {
    return (
        <>
            <label>
                compose.yaml
                <textarea
                    className="code-box compose-text"
                    value={files.compose}
                    required
                    spellCheck={false}
                    autoCapitalize="off"
                    autoComplete="off"
                    placeholder={
                        'services:\n  web:\n    image: nginx:alpine\n    ports:\n      - "8081:80"'
                    }
                    onChange={(event) => onChange({ ...files, compose: event.target.value })}
                />
            </label>
            <label>
                .env{' '}
                <span className="muted">optional, used for {'${VARIABLES}'} in the file above</span>
                <textarea
                    className="code-box"
                    value={files.env}
                    spellCheck={false}
                    autoCapitalize="off"
                    autoComplete="off"
                    placeholder="TOKEN=value"
                    onChange={(event) => onChange({ ...files, env: event.target.value })}
                />
            </label>
        </>
    );
}
