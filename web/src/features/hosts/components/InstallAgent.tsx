import { Check, Copy } from 'lucide-react';
import { useState } from 'react';
import type { NewHostToken } from '../../../types/host.types';

function isLoopback(name: string) {
    return name === 'localhost' || name === '[::1]' || name.startsWith('127.');
}

// How to start the agent on the new machine. The token is shown only here.
export default function InstallAgent({ install: { token, image } }: { install: NewHostToken }) {
    const [copied, setCopied] = useState(false);
    const { origin, protocol, hostname } = window.location;
    const command = [
        'docker run -d --name toyoko-agent --restart unless-stopped',
        '-v /var/run/docker.sock:/var/run/docker.sock',
        '-v /opt/toyoko:/opt/toyoko',
        `-e TOYOKO_SERVER=${origin}`,
        ...(protocol === 'http:' ? ['-e TOYOKO_ALLOW_HTTP=true'] : []),
        `-e TOYOKO_TOKEN=${token}`,
        image,
    ].join(' \\\n  ');

    return (
        <div className="dialog-section">
            <p>
                Run this on the new machine. It needs Docker, but no open port: the agent connects
                to this server.
            </p>
            <pre className="code-box" role="region" aria-label="Install command" tabIndex={0}>
                {command}
            </pre>
            <button
                className="button button-white"
                type="button"
                onClick={() =>
                    void navigator.clipboard?.writeText(command).then(() => setCopied(true))
                }
            >
                {copied ? (
                    <Check size={16} aria-hidden="true" />
                ) : (
                    <Copy size={16} aria-hidden="true" />
                )}
                {copied ? 'Copied' : 'Copy'}
            </button>
            {isLoopback(hostname) ? (
                <p className="error-text">
                    You opened Toyoko at {hostname}, which other machines can’t reach. Put its real
                    address in TOYOKO_SERVER.
                </p>
            ) : (
                protocol === 'http:' && (
                    <p className="error-text">
                        This server is not behind HTTPS. Anyone on the way could read the token and
                        take over the machine.
                    </p>
                )
            )}
            <p className="muted">
                The token is shown only once. It gives control over that machine’s Docker, so keep
                it to yourself.
            </p>
        </div>
    );
}
