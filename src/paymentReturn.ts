export type ConfirmedOrder = { name: string; room: string }

const token = new URLSearchParams(window.location.search).get('commande')

async function confirm(value: string): Promise<ConfirmedOrder> {
  const response = await fetch('/api/checkout/confirm', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ token: value }),
  })
  const payload = await response.json().catch(() => null)

  if (!response.ok || !payload)
    throw new Error(payload?.error ?? 'Impossible de confirmer la commande. Recharge la page.')

  return payload as ConfirmedOrder
}

// started once at load: running it from an effect would send it twice in StrictMode
export const paymentReturn = token ? confirm(token) : null
