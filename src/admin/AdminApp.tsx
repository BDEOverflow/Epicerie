import { useCallback, useEffect, useState } from 'react'
import { Button } from '../Button'
import { products } from '../catalog'
import type { Stock } from '../useStock'
import { adminStock, setShopOpen, shopOpen, UnauthorizedError } from './adminApi'
import { DeliveryPeoplePage } from './DeliveryPeoplePage'
import { LoginForm } from './LoginForm'
import { ShopToggle } from './ShopToggle'
import { clearToken, loadToken, saveToken } from './storedToken'
import { StockRow } from './StockRow'
import { useAdminPage } from './useAdminPage'

export function AdminApp() {
  const [token, setToken] = useState(loadToken)
  const [stock, setStock] = useState<Stock | null>(null)
  const [open, setOpen] = useState<boolean | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const page = useAdminPage()

  const logout = useCallback(() => {
    clearToken()
    setToken('')
    setStock(null)
    setOpen(null)
  }, [])

  const run = useCallback(
    async <T,>(request: Promise<T>, apply: (result: T) => void) => {
      setBusy(true)
      try {
        apply(await request)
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

  const load = useCallback(() => {
    run(Promise.all([adminStock(token), shopOpen()]), ([levels, isOpen]) => {
      setStock(levels)
      setOpen(isOpen)
    })
  }, [token, run])

  useEffect(() => {
    if (token)
      load()
  }, [token, load])

  function login(value: string) {
    saveToken(value)
    setError('')
    setToken(value)
  }

  return (
    <main className="admin">
      <header className="admin-heading">
        <h1 className="type-h1">{page === 'livreurs' ? 'Livreurs' : 'Boutique'}</h1>
        {token && (
          <div className="admin-actions">
            <Button disabled={busy} onClick={load} size="sm">Actualiser</Button>
            <Button onClick={logout} size="sm">Quitter</Button>
          </div>
        )}
      </header>
      {error && <p className="form-error type-small" role="alert">{error}</p>}
      {!token && <LoginForm onSubmit={login} />}
      {token && (
        <nav className="admin-nav type-body">
          <a aria-current={page === 'boutique' ? 'page' : undefined} href="#boutique">Boutique</a>
          <a aria-current={page === 'livreurs' ? 'page' : undefined} href="#livreurs">Livreurs</a>
        </nav>
      )}
      {token && page === 'livreurs' && <DeliveryPeoplePage disabled={busy} run={run} token={token} />}
      {token && page === 'boutique' && open !== null && (
        <ShopToggle disabled={busy} onToggle={() => run(setShopOpen(token, !open), setOpen)} open={open} />
      )}
      {token && page === 'boutique' && stock && (
        <ul className="admin-list">
          {products.map((product) => (
            <StockRow
              disabled={busy}
              key={product.id}
              level={stock[product.id] ?? 0}
              onAdjust={(quantity) => run(adminStock(token, { productId: product.id, quantity }), setStock)}
              product={product}
            />
          ))}
        </ul>
      )}
    </main>
  )
}
