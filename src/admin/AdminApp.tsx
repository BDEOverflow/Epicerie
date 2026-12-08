import { useCallback, useEffect, useState } from 'react'
import { Button } from '../Button'
import { products } from '../catalog'
import type { Stock } from '../useStock'
import { adminStock, UnauthorizedError } from './adminApi'
import { LoginForm } from './LoginForm'
import { StockRow } from './StockRow'

const tokenKey = 'adminToken'

export function AdminApp() {
  const [token, setToken] = useState(() => sessionStorage.getItem(tokenKey) ?? '')
  const [stock, setStock] = useState<Stock | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const logout = useCallback(() => {
    sessionStorage.removeItem(tokenKey)
    setToken('')
    setStock(null)
  }, [])

  const run = useCallback(
    async (request: Promise<Stock>) => {
      setBusy(true)
      try {
        setStock(await request)
        setError('')
        return true
      } catch (failure) {
        setError(failure instanceof Error ? failure.message : 'Administration indisponible.')
        if (failure instanceof UnauthorizedError)
          logout()
        return false
      } finally {
        setBusy(false)
      }
    },
    [logout],
  )

  useEffect(() => {
    if (token)
      run(adminStock(token))
  }, [token, run])

  function login(value: string) {
    sessionStorage.setItem(tokenKey, value)
    setError('')
    setToken(value)
  }

  return (
    <main className="admin">
      <header className="admin-heading">
        <h1 className="type-h1">Stocks</h1>
        {token && (
          <div className="admin-actions">
            <Button disabled={busy} onClick={() => run(adminStock(token))} size="sm">Actualiser</Button>
            <Button onClick={logout} size="sm">Quitter</Button>
          </div>
        )}
      </header>
      {error && <p className="form-error type-small" role="alert">{error}</p>}
      {!token && <LoginForm onSubmit={login} />}
      {token && stock && (
        <ul className="admin-list">
          {products.map((product) => (
            <StockRow
              disabled={busy}
              key={product.id}
              level={stock[product.id] ?? 0}
              onAdjust={(quantity) => run(adminStock(token, { productId: product.id, quantity }))}
              product={product}
            />
          ))}
        </ul>
      )}
    </main>
  )
}
