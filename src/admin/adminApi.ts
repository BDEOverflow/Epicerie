import type { Stock } from '../useStock'

export class UnauthorizedError extends Error {}

async function request<T>(path: string, token: string, body?: object): Promise<T> {
  const response = await fetch(path, {
    method: body ? 'POST' : 'GET',
    headers: {
      Authorization: `Bearer ${token}`,
      'Content-Type': 'application/json',
    },
    body: body && JSON.stringify(body),
  })

  if (response.status === 401)
    throw new UnauthorizedError('Token invalide.')

  const payload = await response.json().catch(() => null)

  if (!response.ok || !payload)
    throw new Error(payload?.error ?? 'Administration indisponible. Vérifie que ADMIN_TOKEN est configuré.')

  return payload as T
}

export function adminStock(token: string, adjustment?: { productId: string; quantity: number }) {
  return request<Stock>(
    '/api/admin/stock',
    token,
    adjustment && { product_id: adjustment.productId, quantity: adjustment.quantity },
  )
}

export async function shopOpen(): Promise<boolean> {
  const response = await fetch('/api/shop')

  if (!response.ok)
    throw new Error('État de la boutique indisponible.')

  return (await response.json()).open
}

export type DeliveryPerson = { name: string; discord_id: string }

export function adminDeliveryPeople(token: string, person?: DeliveryPerson) {
  return request<DeliveryPerson[]>('/api/admin/delivery-people', token, person)
}

export async function setShopOpen(token: string, open: boolean) {
  return (await request<{ open: boolean }>('/api/admin/shop', token, { open })).open
}
