import { maxPerOrder, type Cart } from './cart'
import { products } from './catalog'

const cartKey = 'cart'

export function loadCart(): Cart {
  try {
    const stored: unknown = JSON.parse(localStorage.getItem(cartKey) ?? '{}')
    const entries = Object.entries(Object(stored)).filter(
      ([id, quantity]) =>
        products.some((product) => product.id === id) &&
        Number.isInteger(quantity) &&
        (quantity as number) > 0 &&
        (quantity as number) <= maxPerOrder,
    )

    return Object.fromEntries(entries) as Cart
  } catch {
    return {}
  }
}

export function saveCart(cart: Cart) {
  try {
    localStorage.setItem(cartKey, JSON.stringify(cart))
  } catch {
    // storage can be full or disabled, the cart then lives in memory only
  }
}
