import type { CartItem } from './cart'

export type PaymentMethod = 'cash' | 'online'
type CheckoutResult =
  | { status: 'accepted'; total_cents: number }
  | { status: 'payment_pending'; total_cents: number; payment_url: string }
type ApiError = { error?: string }
type Order = {
  name: string
  room: string
  paymentMethod: PaymentMethod
  deliveryPerson: string
  items: CartItem[]
}

// resolves to the SumUp URL for online payment, null once a cash order is accepted
export async function placeOrder({ name, room, paymentMethod, deliveryPerson, items }: Order): Promise<string | null> {
  const response = await fetch('/api/checkout', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      name,
      room,
      payment_method: paymentMethod,
      // the server is the only one who prices this: it checks the name and adds the supplement itself
      delivery_person: deliveryPerson,
      items: items.map(({ product, quantity }) => ({
        product_id: product.id,
        quantity,
      })),
    }),
  })
  const payload = (await response.json()) as CheckoutResult | ApiError
  if (!response.ok) {
    throw new Error(
      'error' in payload && payload.error
        ? payload.error
        : 'Impossible de préparer la commande. Réessayez.',
    )
  }

  if (!('status' in payload))
    throw new Error('La réponse du serveur est invalide. Réessayez.')

  if (paymentMethod === 'online') {
    if (payload.status !== 'payment_pending' || !('payment_url' in payload))
      throw new Error('Le lien de paiement n’a pas pu être préparé.')

    const paymentURL = new URL(payload.payment_url)

    if (
      paymentURL.protocol !== 'https:' ||
      paymentURL.hostname !== 'checkout.sumup.com' ||
      paymentURL.username ||
      paymentURL.password
    ) {
      throw new Error('Le fournisseur a renvoyé un lien de paiement invalide.')
    }
    return paymentURL.href
  }

  if (payload.status !== 'accepted')
    throw new Error('La commande n’a pas pu être préparée.')

  return null
}
