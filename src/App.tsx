import { useEffect, useMemo, useState, type FormEvent } from 'react'
import { Button } from './Button'
import { formatPrice, products, type MenuCategory } from './catalog'
import { ProductArtwork } from './ProductArtwork'
import { ProductCard } from './ProductCard'
import { QuantityControl } from './QuantityControl'
import './App.css'

type Cart = Record<string, number>
type PaymentMethod = 'cash' | 'online'
type CheckoutResult =
  | { status: 'accepted'; total_cents: number }
  | { status: 'payment_pending'; total_cents: number; payment_url: string }
type ApiError = { error?: string }
type Page = 'home' | 'checkout' | 'confirmation'

const categories: { id: MenuCategory; label: string }[] = [
  { id: 'snacks', label: 'Snacks' },
  { id: 'boissons', label: 'Boissons' },
]

function currentPage(): Page {
  if (window.location.hash === '#checkout') return 'checkout'
  if (window.location.hash === '#confirmation') return 'confirmation'
  return 'home'
}

function App() {
  const [page, setPage] = useState<Page>(currentPage)
  const [category, setCategory] = useState<MenuCategory>('snacks')
  const [cart, setCart] = useState<Cart>({})
  const [name, setName] = useState('')
  const [room, setRoom] = useState('')
  const [paymentMethod, setPaymentMethod] = useState<PaymentMethod>('cash')
  const [checkoutError, setCheckoutError] = useState('')
  const [submitting, setSubmitting] = useState(false)

  useEffect(() => {
    const handleHashChange = () => setPage(currentPage())
    window.addEventListener('hashchange', handleHashChange)
    return () => window.removeEventListener('hashchange', handleHashChange)
  }, [])

  const cartItems = useMemo(
    () =>
      products.flatMap((product) => {
        const quantity = cart[product.id] ?? 0
        return quantity ? [{ product, quantity }] : []
      }),
    [cart],
  )
  const itemCount = cartItems.reduce((sum, item) => sum + item.quantity, 0)
  const totalCents = cartItems.reduce(
    (sum, item) => sum + item.product.priceCents * item.quantity,
    0,
  )

  function navigate(nextPage: Page) {
    window.location.hash =
      nextPage === 'home' ? 'menu' : nextPage
    setPage(nextPage)
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }

  function updateQuantity(productId: string, change: number) {
    setCart((current) => {
      const quantity = Math.min(20, Math.max(0, (current[productId] ?? 0) + change))
      const next = { ...current }
      if (quantity === 0) delete next[productId]
      else next[productId] = quantity
      return next
    })
  }

  async function submitCheckout(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setCheckoutError('')
    if (cartItems.length === 0) {
      setCheckoutError('Ton panier est vide.')
      return
    }

    setSubmitting(true)
    try {
      const response = await fetch('/api/checkout', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          name,
          room,
          payment_method: paymentMethod,
          items: cartItems.map(({ product, quantity }) => ({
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

      if (!('status' in payload)) {
        throw new Error('La réponse du serveur est invalide. Réessayez.')
      }

      if (paymentMethod === 'online') {
        if (payload.status !== 'payment_pending' || !('payment_url' in payload)) {
          throw new Error('Le lien de paiement n’a pas pu être préparé.')
        }
        const paymentURL = new URL(payload.payment_url)
        if (
          paymentURL.protocol !== 'https:' ||
          paymentURL.hostname !== 'checkout.sumup.com' ||
          paymentURL.username ||
          paymentURL.password
        ) {
          throw new Error('Le fournisseur a renvoyé un lien de paiement invalide.')
        }
        window.location.assign(paymentURL.href)
        return
      }

      if (payload.status !== 'accepted') {
        throw new Error('La commande n’a pas pu être préparée.')
      }

      setCart({})
      navigate('confirmation')
    } catch (error) {
      setCheckoutError(
        error instanceof Error
          ? error.message
          : 'Le service est momentanément indisponible. Réessayez.',
      )
    } finally {
      setSubmitting(false)
    }
  }

  if (page === 'confirmation') {
    return (
      <main className="confirmation-page">
        <a className="brand" href="#menu" onClick={() => navigate('home')}>
          <img alt="OVERFLOW" className="brand-logo" src="/overflow-logo.png" />
        </a>
        <div className="confirmation-card">
          <span className="confirmation-check type-h1" aria-hidden="true">✓</span>
          <p className="eyebrow type-label">C’EST NOTÉ</p>
          <h1 className="type-h2">Merci, {name.trim()} !</h1>
          <p>
            Aperçu de commande prêt. Le paiement se fera à la livraison, en
            salle {room.trim()}.
          </p>
          <p className="confirmation-note type-small">
            Ce prototype ne sauvegarde ni ne transmet les commandes.
          </p>
          <Button onClick={() => navigate('home')}>
            Retour au menu
          </Button>
        </div>
      </main>
    )
  }

  if (page === 'checkout') {
    return (
      <main className="checkout-page">
        <header className="checkout-header">
          <button className="back-link type-small" onClick={() => navigate('home')}>
            <span aria-hidden="true">←</span> Retour au menu
          </button>
          <a className="brand" href="#menu" onClick={() => navigate('home')}>
            <img alt="OVERFLOW" className="brand-logo" src="/overflow-logo.png" />
          </a>
          <span className="checkout-step type-label">ÉTAPE 2 / 2</span>
        </header>
        <div className="checkout-layout">
          <section className="checkout-form-column">
            <p className="eyebrow type-label">DERNIÈRE ÉTAPE</p>
            <h1 className="type-h1">On livre où ?</h1>
            <p className="checkout-intro type-body">Quelques infos et on s’occupe du reste.</p>
            <form onSubmit={submitCheckout} className="checkout-form type-small">
              <label>
                Ton nom
                <input
                  autoComplete="name"
                  maxLength={80}
                  onChange={(event) => setName(event.target.value)}
                  placeholder="Ex. Camille Martin"
                  required
                  value={name}
                />
              </label>
              <label>
                Salle
                <input
                  autoComplete="off"
                  maxLength={40}
                  onChange={(event) => setRoom(event.target.value)}
                  placeholder="Ex. B204"
                  required
                  value={room}
                />
              </label>
              <fieldset className="payment-options">
                <legend>Comment tu règles ?</legend>
                <label className={`payment-option ${paymentMethod === 'cash' ? 'selected' : ''}`}>
                  <input
                    checked={paymentMethod === 'cash'}
                    name="payment"
                    onChange={() => setPaymentMethod('cash')}
                    type="radio"
                    value="cash"
                  />
                  <span className="payment-icon" aria-hidden="true">€</span>
                  <span className="payment-copy">
                    <strong>À la livraison</strong>
                    <small className="type-small">Espèces au moment de recevoir ta commande</small>
                  </span>
                  <span className="payment-radio" />
                </label>
                <label className={`payment-option ${paymentMethod === 'online' ? 'selected' : ''}`}>
                  <input
                    checked={paymentMethod === 'online'}
                    name="payment"
                    onChange={() => setPaymentMethod('online')}
                    type="radio"
                    value="online"
                  />
                  <span className="payment-icon" aria-hidden="true">↗</span>
                  <span className="payment-copy">
                    <strong>Paiement en ligne</strong>
                    <small className="type-small">Paiement sécurisé hébergé par SumUp</small>
                  </span>
                  <span className="payment-radio" aria-hidden="true" />
                </label>
              </fieldset>
              {checkoutError && (
                <p className="form-error type-small" role="alert">{checkoutError}</p>
              )}
              <Button
                disabled={submitting || itemCount === 0}
                size="lg"
                type="submit"
                variant="cta"
              >
                {submitting
                  ? 'Préparation…'
                  : `${paymentMethod === 'online' ? 'Payer en ligne' : 'Valider ma commande'} · ${formatPrice(totalCents)}`}
              </Button>
              <p className="privacy-note type-small">
                Tes informations servent uniquement à préparer cette commande et ne sont pas enregistrées.
              </p>
            </form>
          </section>
          <aside className="order-summary">
            <h2 className="type-h3">Ton panier ({itemCount})</h2>
            {cartItems.length === 0 ? (
              <p className="muted type-small">Ton panier est vide.</p>
            ) : (
              <ul className="summary-list">
                {cartItems.map(({ product, quantity }) => (
                  <li className="summary-item" key={product.id}>
                    <ProductArtwork image={product.image} label={product.imageAlt} />
                    <div className="summary-description type-small">
                      <strong>{product.name}</strong>
                      <span className="muted">{formatPrice(product.priceCents)}{product.detail ? ` · ${product.detail}` : ''}</span>
                      <QuantityControl
                        name={product.name}
                        quantity={quantity}
                        onChange={(change) => updateQuantity(product.id, change)}
                      />
                    </div>
                    <strong className="type-small">
                      {formatPrice(product.priceCents * quantity)}
                    </strong>
                  </li>
                ))}
              </ul>
            )}
            <div className="summary-total type-body">
              <span>Total à régler</span>
              <strong className="type-price">{formatPrice(totalCents)}</strong>
            </div>
          </aside>
        </div>
      </main>
    )
  }

  const visibleProducts = products.filter((product) => product.category === category)

  return (
    <main>
      <header className="site-header" id="accueil">
        <a className="brand" href="#accueil" onClick={() => navigate('home')}>
          <img alt="OVERFLOW" className="brand-logo" src="/overflow-logo.png" />
        </a>
        <a className="header-cart type-small" href="#checkout" onClick={() => navigate('checkout')}>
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
          src="/hero-snacks-drinks.png"
        />
      </section>

      <section className="menu-section" id="menu">
        <div className="menu-heading">
          <div>
            <p className="eyebrow type-label">Notre menu</p>
            <h2 className="type-h1">{category === 'snacks' ? 'Le menu.' : 'Bien frais.'}</h2>
            <p className="muted type-body">
              {category === 'snacks' ? 'Une petite faim ?' : 'À boire sans modération.'}
            </p>
          </div>
          <div className="category-tabs" role="tablist" aria-label="Catégories du menu">
            {categories.map((item) => (
              <button
                aria-selected={category === item.id}
                className={`category-tab type-label ${category === item.id ? 'active' : ''}`}
                key={item.id}
                onClick={() => setCategory(item.id)}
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
              quantity={cart[product.id] ?? 0}
              onChange={(change) => updateQuantity(product.id, change)}
            />
          ))}
        </div>
      </section>

      {itemCount > 0 && (
        <div className="basket-bar">
          <div className="basket-bar-copy type-small">
            <span className="count type-label">{itemCount}</span>
            <span className="basket-bar-label">{itemCount === 1 ? 'article dans ton panier' : 'articles dans ton panier'}</span>
          </div>
          <strong className="type-price">{formatPrice(totalCents)}</strong>
          <Button onClick={() => navigate('checkout')} variant="cta">
            Continuer <span aria-hidden="true">→</span>
          </Button>
        </div>
      )}

      <footer className="site-footer type-small">
        <a className="brand" href="#accueil" onClick={() => navigate('home')}>
          <img alt="OVERFLOW" className="brand-logo" src="/overflow-logo.png" />
        </a>
        <span>La pause qui vient à toi.</span>
        <a className="link" href="#menu" onClick={() => navigate('home')}>Voir le menu ↑</a>
      </footer>
    </main>
  )
}

export default App
