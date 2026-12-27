import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { ApiError } from './api/client';
import { sessionQuery } from './api/queries';
import './index.css';
import App from './App.tsx';

// Any request can find out that the login has ended; the login page follows.
function onError(error: Error) {
    if (error instanceof ApiError && error.status === 401)
        queryClient.setQueryData(sessionQuery().queryKey, false);
}

const queryClient = new QueryClient({
    queryCache: new QueryCache({ onError }),
    mutationCache: new MutationCache({ onError }),
    defaultOptions: {
        queries: {
            staleTime: 5_000,
            // A 4xx (e.g. a removed container's 404) will not change on retry.
            retry: (failures, error) =>
                !(error instanceof ApiError && error.status < 500) && failures < 3,
        },
    },
});

createRoot(document.getElementById('root')!).render(
    <StrictMode>
        <QueryClientProvider client={queryClient}>
            <App />
        </QueryClientProvider>
    </StrictMode>,
);
