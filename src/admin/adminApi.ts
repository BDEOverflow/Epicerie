import type { Stock } from '../useStock'

export class UnauthorizedError extends Error {}

export async function adminStock(token: string, adjustment?: { productId: string; quantity: number }): Promise<Stock> {
  const response = await fetch('/api/admin/stock', {
    method: adjustment ? 'POST' : 'GET',
    headers: {
      Authorization: `Bearer ${token}`,
      'Content-Type': 'application/json',
    },
    body: adjustment && JSON.stringify({ product_id: adjustment.productId, quantity: adjustment.quantity }),
  })

  if (response.status === 401)
    throw new UnauthorizedError('Token invalide.')

  const payload = await response.json().catch(() => null)

  if (!response.ok || !payload)
    throw new Error(payload?.error ?? 'Administration indisponible. Vérifie que ADMIN_TOKEN est configuré.')

  return payload as Stock
}
