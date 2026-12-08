import type { Product } from './catalog'

export type Cart = Record<string, number>
export type CartItem = { product: Product; quantity: number }

export const maxPerOrder = 20
