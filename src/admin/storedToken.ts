const tokenKey = 'adminToken'
const lifetime = 7 * 24 * 60 * 60 * 1000 // one week in milliseconds

export function loadToken(): string {
  try {
    const stored = JSON.parse(localStorage.getItem(tokenKey) ?? 'null')

    if (stored && Date.now() < stored.expiresAt)
      return String(stored.token)
    clearToken()
  } catch {
    // unreadable storage means logging in again
  }
  return ''
}

export function saveToken(token: string) {
  try {
    // expiry date: now plus the token lifetime
    localStorage.setItem(tokenKey, JSON.stringify({ token, expiresAt: Date.now() + lifetime }))
  } catch {
    // without storage the login lasts as long as the page
  }
}

export function clearToken() {
  try {
    localStorage.removeItem(tokenKey)
  } catch {
    // nothing was stored
  }
}
