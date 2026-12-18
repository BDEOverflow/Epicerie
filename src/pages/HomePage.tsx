import { Button } from '../Button'
import { maxPerOrder, type Cart } from '../cart'
import { formatPrice, products, type MenuCategory } from '../catalog'
import type { Page } from '../navigation'
import { ClosedShop } from '../ClosedShop'
import { ProductCard } from '../ProductCard'
import type { Stock } from '../useStock'

const categories: { id: MenuCategory; label: string }[] = [
  { id: 'snacks', label: 'Snacks' },
  { id: 'boissons', label: 'Boissons' },
]

type Props = {
  cart: Cart
  stock: Stock
  shopOpen: boolean | null
  category: MenuCategory
  onCategoryChange: (category: MenuCategory) => void
  itemCount: number
  totalCents: number
  onQuantityChange: (productId: string, change: number) => void
  onNavigate: (page: Page) => void
}

export function HomePage({
  cart,
  stock,
  shopOpen,
  category,
  itemCount,
  totalCents,
  onCategoryChange,
  onQuantityChange,
  onNavigate,
}: Props) {
  const visibleProducts = products
    .filter((product) => product.category === category)
    .sort((a, b) => Number(Boolean(b.isNew)) - Number(Boolean(a.isNew)))

  return (
    <main>
      <header className="site-header" id="accueil">
        <a className="brand" href="#accueil" onClick={() => onNavigate('home')}>
          <img alt="OVERFLOW" className="brand-logo" src="/overflow-logo.png" />
        </a>
        <a className="header-cart type-small" href="#checkout" onClick={() => onNavigate('checkout')}>
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="none">
            <path d="M3 4h2l2.2 11.2a2 2 0 0 0 2 1.6h8.5a2 2 0 0 0 1.9-1.4L21 8H6" />
            <circle cx="10" cy="20" r="1" />
            <circle cx="18" cy="20" r="1" />
          </svg>
          <span className="header-cart-label">Mon panier</span>
          <span className="count type-label">{itemCount}</span>
        </a>
      </header>

      <section className="hero">
        <div>
          <p className="eyebrow type-label">Le BDE vient à toi</p>
          <h1 className="type-hero">Faim ?<br /><span>On livre.</span></h1>
          <p className="hero-subtitle type-body-lg">Ton BDE te livre directement en salle.</p>
          <Button
            onClick={() => document.getElementById('menu')?.scrollIntoView({ behavior: 'smooth' })}
            size="lg"
          >
            Commander <span aria-hidden="true">↓</span>
          </Button>
          <div className="hero-footnote type-small"><span /> Fait avec amour par ton BDE</div>
        </div>
        <img
          alt=""
          className="hero-photo"
          decoding="async"
          fetchPriority="high"
          src="/snacks.jpg"
        />
      </section>

      <section className="menu-section" id="menu">
        {shopOpen === false && <ClosedShop />}
        {shopOpen && (
          <>
            <div className="menu-heading">
              <div>
                <p className="eyebrow type-label">Notre menu</p>
                <h2 className="type-h1">{category === 'snacks' ? 'Le menu.' : 'Bien frais.'}</h2>
                <p className="muted type-body">
                  {category === 'snacks' ? 'Foncedalle ?' : 'Chacal.'}
                </p>
              </div>
              <div className="category-tabs" role="tablist" aria-label="Catégories du menu">
                {categories.map((item) => (
                  <button
                    aria-selected={category === item.id}
                    className={`category-tab type-label ${category === item.id ? 'active' : ''}`}
                    key={item.id}
                    onClick={() => onCategoryChange(item.id)}
                    role="tab"
                    type="button"
                  >
                    {item.label}
                  </button>
                ))}
              </div>
            </div>
            <div className="product-grid">
              {visibleProducts.map((product) => (
                <ProductCard
                  key={product.id}
                  product={product}
                  quantity={Math.min(cart[product.id] ?? 0, stock[product.id] ?? maxPerOrder)}
                  max={Math.min(maxPerOrder, stock[product.id] ?? maxPerOrder)}
                  onChange={(change) => onQuantityChange(product.id, change)}
                />
              ))}
            </div>
          </>
        )}
      </section>

      {shopOpen && itemCount > 0 && (
        <div className="basket-bar">
          <div className="basket-bar-copy type-small">
            <span className="count type-label">{itemCount}</span>
            <span className="basket-bar-label">{itemCount === 1 ? 'article dans ton panier' : 'articles dans ton panier'}</span>
          </div>
          <strong className="type-price">{formatPrice(totalCents)}</strong>
          <Button onClick={() => onNavigate('checkout')} variant="cta">
            Continuer <span aria-hidden="true">→</span>
          </Button>
        </div>
      )}

      <footer className="site-footer type-small">
        <a className="brand" href="#accueil" onClick={() => onNavigate('home')}>
          <img alt="OVERFLOW" className="brand-logo" src="/overflow-logo.png" />
        </a>
        <span>La pause qui vient à toi.</span>
        <a className="link" href="#menu" onClick={() => onNavigate('home')}>Voir le menu ↑</a>
      </footer>
    </main>
  )
}
