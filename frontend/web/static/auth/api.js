export function authAPI(send) {
  return {
    login: (credentials) => send("POST", "/auth/login", credentials),
    register: (account) => send("POST", "/auth/register", account),
  };
}
