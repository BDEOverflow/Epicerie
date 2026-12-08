import { useEffect, useMemo, useState, type FormEvent } from 'react'
import { formatPrice, products, type MenuCategory } from './catalog'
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

function ProductArtwork({ image, label }: { image: string; label: string }) {
  return (
    <div className="product-art">
      <img alt={label} loading="lazy" src={image} className="object-cover" />
    </div>
  )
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
      setCheckoutError('Votre panier est vide.')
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
        <a className="brand brand-dark" href="#menu" onClick={() => navigate('home')}>
          <img alt="OVERFLOW" className="brand-logo" src="/overflow-logo.png" />
        </a>
        <div className="confirmation-card">
          <span className="confirmation-check" aria-hidden="true">✓</span>
          <p className="eyebrow">C’EST NOTÉ</p>
          <h1>Merci, {name.trim()} !</h1>
          <p>
            Aperçu de commande prêt. Le paiement se fera à la livraison, en
            salle {room.trim()}.
          </p>
          <p className="confirmation-note">
            Ce prototype ne sauvegarde ni ne transmet les commandes.
          </p>
          <button className="button button-primary" onClick={() => navigate('home')}>
            Retour au menu
          </button>
        </div>
      </main>
    )
  }

  if (page === 'checkout') {
    return (
      <main className="checkout-page">
        <header className="checkout-header">
          <button className="back-link" onClick={() => navigate('home')}>
            <span aria-hidden="true">←</span> Retour au menu
          </button>
          <a className="brand brand-dark" href="#menu" onClick={() => navigate('home')}>
            <img alt="OVERFLOW" className="brand-logo" src="/overflow-logo.png" />
          </a>
          <span className="checkout-step">ÉTAPE 2 / 2</span>
        </header>
        <div className="checkout-layout">
          <section className="checkout-form-column">
            <p className="eyebrow">DERNIÈRE ÉTAPE</p>
            <h1>On livre où ?</h1>
            <p className="checkout-intro">Quelques infos et on s’occupe du reste.</p>
            <form onSubmit={submitCheckout} className="checkout-form">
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
                    <small>Espèces au moment de recevoir ta commande</small>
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
                  <span className="payment-icon payment-icon-online" aria-hidden="true">↗</span>
                  <span className="payment-copy">
                    <strong>Paiement en ligne</strong>
                    <small>Paiement sécurisé hébergé par SumUp</small>
                  </span>
                  <span className="payment-radio" aria-hidden="true" />
                </label>
              </fieldset>
              {checkoutError && (
                <p className="form-error" role="alert">{checkoutError}</p>
              )}
              <button
                className="button button-primary submit-order"
                disabled={submitting || itemCount === 0}
                type="submit"
              >
                {submitting
                  ? 'Préparation…'
                  : `${paymentMethod === 'online' ? 'Payer en ligne' : 'Confirmer la commande'} · ${formatPrice(totalCents)}`}
              </button>
              <p className="privacy-note">
                Tes informations servent uniquement à préparer cette commande et ne sont pas enregistrées.
              </p>
            </form>
          </section>
          <aside className="order-summary">
            <h2>Ton panier <span>({itemCount})</span></h2>
            {cartItems.length === 0 ? (
              <p className="empty-cart">Ton panier est vide.</p>
            ) : (
              <ul className="summary-list">
                {cartItems.map(({ product, quantity }) => (
                  <li className="summary-item" key={product.id}>
                    <ProductArtwork image={product.image} label={product.imageAlt} />
                    <div className="summary-description">
                      <strong>{product.name}</strong>
                      <span>{formatPrice(product.priceCents)}{product.detail ? ` · ${product.detail}` : ''}</span>
                      <div className="quantity-control">
                        <button
                          aria-label={`Retirer un ${product.name}`}
                          onClick={() => updateQuantity(product.id, -1)}
                          type="button"
                        >−</button>
                        <span>{quantity}</span>
                        <button
                          aria-label={`Ajouter un ${product.name}`}
                          disabled={quantity >= 20}
                          onClick={() => updateQuantity(product.id, 1)}
                          type="button"
                        >+</button>
                      </div>
                    </div>
                    <strong className="summary-line-total">
                      {formatPrice(product.priceCents * quantity)}
                    </strong>
                  </li>
                ))}
              </ul>
            )}
            <div className="summary-total">
              <span>Total à régler</span>
              <strong>{formatPrice(totalCents)}</strong>
            </div>
          </aside>
        </div>
      </main>
    )
  }

  const visibleProducts = products.filter((product) => product.category === category)

  return (
    <main>
      <section className="hero" id="accueil">
        <header className="site-header">
          <a className="brand" href="#accueil" onClick={() => navigate('home')}>
            <img alt="OVERFLOW" className="brand-logo" src="/overflow-logo.png" />
          </a>
          <a className="header-cart" href="#checkout" onClick={() => navigate('checkout')}>
            <span className="cart-icon" aria-hidden="true">
              <svg viewBox="0 0 24 24" fill="none">
                <path d="M3 4h2l2.2 11.2a2 2 0 0 0 2 1.6h8.5a2 2 0 0 0 1.9-1.4L21 8H6" />
                <circle cx="10" cy="20" r="1" />
                <circle cx="18" cy="20" r="1" />
              </svg>
            </span>
            <span>Mon panier</span>
            <span className="cart-count">{itemCount}</span>
          </a>
        </header>
        <div className="hero-copy">
          <p className="eyebrow">LE BDE VIENT À TOI</p>
          <h1>Faim ?<br /><span>On livre.</span></h1>
          <p className="hero-subtitle">Ton BDE te livre directement en salle.</p>
          <button
            className="button button-primary hero-button"
            onClick={() => document.getElementById('menu')?.scrollIntoView({ behavior: 'smooth' })}
          >
            Commander maintenant <span aria-hidden="true">↓</span>
          </button>
        </div>
        <div className="hero-art" aria-hidden="true">
          <img
            alt=""
            className="hero-photo"
            decoding="async"
            fetchPriority="high"
            src="/hero-snacks-drinks.png"
          />
        </div>
        <div className="hero-footnote"><span /> Fait avec amour par ton BDE <span /></div>
      </section>

      <section className="menu-section" id="menu">
        <div className="menu-heading">
          <div>
            <p className="eyebrow">NOTRE MENU</p>
            <h2>{category === 'snacks' ? 'Le menu.' : 'Bien frais.'}</h2>
            <p className="menu-subtitle">
              {category === 'snacks' ? 'Une petite faim ?' : 'À boire sans modération.'}
            </p>
          </div>
          <div className="category-tabs" role="tablist" aria-label="Catégories du menu">
            {categories.map((item) => (
              <button
                aria-selected={category === item.id}
                className={category === item.id ? 'category-tab active' : 'category-tab'}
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
        <div className={`product-grid ${category}`}>
          {visibleProducts.map((product) => {
            const quantity = cart[product.id] ?? 0
            return (
              <article className="product-card" key={product.id}>
                <ProductArtwork image={product.image} label={product.imageAlt} />
                <div className="product-info">
                  <div className="product-name-line">
                    <h3>{product.name}</h3>
                    {quantity > 0 && <span className="in-cart">{quantity} au panier</span>}
                  </div>
                  <p className="product-price">
                    {formatPrice(product.priceCents)}
                    {product.detail && <span> ({product.detail})</span>}
                  </p>
                  {quantity > 0 ? (
                    <div className="quantity-control product-quantity">
                      <button
                        aria-label={`Retirer un ${product.name}`}
                        onClick={() => updateQuantity(product.id, -1)}
                        type="button"
                      >−</button>
                      <span>{quantity}</span>
                      <button
                        aria-label={`Ajouter un ${product.name}`}
                        disabled={quantity >= 20}
                        onClick={() => updateQuantity(product.id, 1)}
                        type="button"
                      >+</button>
                    </div>
                  ) : (
                    <button
                      className="add-button"
                      onClick={() => updateQuantity(product.id, 1)}
                      type="button"
                    >
                      <span aria-hidden="true">+</span> Ajouter
                    </button>
                  )}
                </div>
              </article>
            )
          })}
        </div>
      </section>

      {itemCount > 0 && (
        <div className="basket-bar">
          <div className="basket-bar-copy">
            <span className="basket-count">{itemCount}</span>
            <span>{itemCount === 1 ? 'article dans ton panier' : 'articles dans ton panier'}</span>
          </div>
          <strong>{formatPrice(totalCents)}</strong>
          <button className="button button-primary basket-continue" onClick={() => navigate('checkout')}>
            Continuer <span aria-hidden="true">→</span>
          </button>
        </div>
      )}

      <footer className="site-footer">
        <a className="brand" href="#accueil" onClick={() => navigate('home')}>
          <img alt="OVERFLOW" className="brand-logo" src="/overflow-logo.png" />
        </a>
        <span>La pause qui vient à toi.</span>
        <a href="#menu" onClick={() => navigate('home')}>Voir le menu ↑</a>
      </footer>
    </main>
  )
}

export default App
