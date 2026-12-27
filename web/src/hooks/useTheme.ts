import { useState } from 'react';
import { readTheme } from '../config/themes';
import type { Theme } from '../config/themes';

export function useTheme() {
    const [theme, setTheme] = useState(readTheme);

    function changeTheme(next: Theme) {
        setTheme(next);
        try {
            localStorage.setItem('toyoko-theme', next);
        } catch {
            // Theme switching still works when storage is unavailable.
        }
    }

    return [theme, changeTheme] as const;
}
