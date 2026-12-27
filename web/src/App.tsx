import { useQuery } from '@tanstack/react-query';
import { sessionQuery } from './api/queries';
import Mascot from './components/common/Mascot';
import QueryState from './components/common/QueryState';
import Workspace from './components/layout/Workspace';
import { useTheme } from './hooks/useTheme';
import LoginPage from './pages/LoginPage';

export default function App() {
    const [theme, changeTheme] = useTheme();
    const { data: loggedIn, error, refetch } = useQuery(sessionQuery());

    return (
        <div className="desk" data-theme={theme}>
            {loggedIn === undefined ? (
                <div className="login">
                    <QueryState label="Toyoko" error={error} onRetry={() => void refetch()} />
                </div>
            ) : loggedIn ? (
                <Workspace theme={theme} onThemeChange={changeTheme} />
            ) : (
                <LoginPage />
            )}
            <Mascot />
        </div>
    );
}
