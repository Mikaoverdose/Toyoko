// Who is logged in.
export type Session = {
    username: string;
    // Nobody changed the password yet, so anyone could log in.
    defaultPassword: boolean;
};
