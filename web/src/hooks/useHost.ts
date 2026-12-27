import { createContext, useContext } from 'react';

// The ID of the host the current page is about. It comes from the URL, so two
// tabs can show two hosts.
export const HostContext = createContext('');

export function useHost() {
    return useContext(HostContext);
}
