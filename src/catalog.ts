export type MenuCategory = 'snacks' | 'boissons'

export type Product = {
  id: string
  name: string
  priceCents: number
  category: MenuCategory
  detail?: string
  image: string
  imageAlt: string
  isNew?: boolean
}

export const products: Product[] = [
  {
    id: 'kinder-bueno-white',
    name: 'Kinder Bueno White',
    priceCents: 100,
    category: 'snacks',
    image: '/products/bueno2.jpg',
    imageAlt: 'Kinder Bueno White',
  },
  {
    id: 'madeleine',
    name: 'Madeleines',
    priceCents: 100,
    category: 'snacks',
    detail: 'les deux',
    image: '/products/madeleines2.png',
    imageAlt: 'Deux madeleines dorees',
  },
  {
    id: 'm-and-ms',
    name: 'M&Ms',
    priceCents: 100,
    category: 'snacks',
    image: '/products/mms2-crop.jpg',
    imageAlt: 'Bonbons M&M’s colores',
  },
  {
    id: 'coca-cola',
    name: 'Coca-Cola',
    priceCents: 100,
    category: 'boissons',
    image: '/products/coca-cola.png',
    imageAlt: 'Canette Coca-Cola rouge',
  },
  {
    id: 'oasis-tropical',
    name: 'Oasis Tropical',
    priceCents: 100,
    category: 'boissons',
    image: '/products/oasis-tropical.png',
    imageAlt: 'Canette Oasis Tropical',
  },
  {
    id: 'fuze-tea',
    name: 'Fuze Tea',
    priceCents: 100,
    category: 'boissons',
    image: '/products/fuze-tea.png',
    imageAlt: 'Canette Fuze Tea peche',
  },
  {
    id: 'lipton-watermelon-mint',
    name: 'Lipton Pastèque Menthe',
    priceCents: 100,
    category: 'boissons',
    image: '/products/lipton-watermelon-mint.png',
    imageAlt: 'Canette Lipton pastèque menthe',
  },
  {
    id: 'red-bull',
    name: 'Red Bull',
    priceCents: 150,
    category: 'boissons',
    image: '/products/red-bull.png',
    imageAlt: 'Canette Red Bull classique',
  },
  {
    id: 'red-bull-ice',
    name: 'Red Bull Mûre Givrée & Vanille',
    priceCents: 150,
    category: 'boissons',
    image: '/products/red-bull-ice.png',
    imageAlt: 'Canette Red Bull Ice Edition mûre givrée et vanille',
  },
  {
    id: 'monster-ultra-zero',
    name: 'Monster Energy Ultra Zéro',
    priceCents: 200,
    category: 'boissons',
    image: '/products/monster-ultra-zero.jpg',
    imageAlt: 'Canette Monster Energy Ultra Zéro blanche',
    isNew: true,
  },
  {
    id: 'kinder-bueno',
    name: 'Kinder Bueno',
    priceCents: 100,
    category: 'snacks',
    image: '/products/kinder-bueno-classic.jpg',
    imageAlt: 'Barre Kinder Bueno classique',
    isNew: true,
  },
  {
    id: 'oasis-pomme-cassis-framboise',
    name: 'Oasis Pomme Cassis Framboise',
    priceCents: 100,
    category: 'boissons',
    image: '/products/oasis-pomme-cassis-framboise.webp',
    imageAlt: 'Bouteille Oasis Pomme Cassis Framboise',
    isNew: true,
  },
  {
    id: 'red-bull-juneberry',
    name: 'Red Bull Juneberry',
    priceCents: 150,
    category: 'boissons',
    image: '/products/red-bull-juneberry.jpeg',
    imageAlt: 'Canette Red Bull Juneberry',
    isNew: true,
  },
  {
    id: 'freedent-menthe-verte',
    name: 'Freedent Chewing-Gum menthe verte sans sucre',
    priceCents: 100,
    category: 'snacks',
    image: '/products/freedent-menthe-verte.jpg',
    imageAlt: 'Paquet de chewing-gums Freedent menthe verte sans sucre',
    isNew: true,
  },
]

export const formatPrice = (priceCents: number) =>
  new Intl.NumberFormat('fr-FR', {
    style: 'currency',
    currency: 'EUR',
  }).format(priceCents / 100)
