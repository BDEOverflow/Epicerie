import { useState, type FormEvent } from 'react'
import { Button } from '../Button'
import { maxPerOrder, type CartItem } from '../cart'
import { formatPrice } from '../catalog'
import { placeOrder, type PaymentMethod } from '../checkout'
import { deliveryPersonSupplementCents } from '../deliveryPeople'
import type { Page } from '../navigation'
import { ProductArtwork } from '../ProductArtwork'
import { QuantityControl } from '../QuantityControl'
import { useDeliveryPeople } from '../useDeliveryPeople'
import type { Stock } from '../useStock'

type Props = {
  cartItems: CartItem[]
  stock: Stock
  onOrderRefused: () => void
  itemCount: number
  totalCents: number
  name: string
  room: string
  deliveryPerson: string
  onNameChange: (name: string) => void
  onRoomChange: (room: string) => void
  onDeliveryPersonChange: (deliveryPerson: string) => void
  onQuantityChange: (productId: string, change: number) => void
  onOrderAccepted: () => void
  onNavigate: (page: Page) => void
}

export function CheckoutPage({
  cartItems,
  stock,
  onOrderRefused,
  itemCount,
  totalCents,
  name,
  room,
  deliveryPerson,
  onNameChange,
  onRoomChange,
  onDeliveryPersonChange,
  onQuantityChange,
  onOrderAccepted,
  onNavigate,
}: Props) {
  const [paymentMethod, setPaymentMethod] = useState<PaymentMethod>('cash')
  const [checkoutError, setCheckoutError] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const deliveryPeople = useDeliveryPeople()
  // display only: the actual price always comes from the server's response, never from here
  const displayTotalCents = totalCents + (deliveryPerson ? deliveryPersonSupplementCents : 0)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setCheckoutError('')
    if (cartItems.length === 0) {
      setCheckoutError('Ton panier est vide.')
      return
    }

    setSubmitting(true)
    try {
      const paymentURL = await placeOrder({ name, room, paymentMethod, deliveryPerson, items: cartItems })

      if (paymentURL)
        window.location.assign(paymentURL)
      else
        onOrderAccepted()
    } catch (error) {
      onOrderRefused()
      setCheckoutError(
        error instanceof Error
          ? error.message
          : 'Le service est momentanément indisponible. Réessayez.',
      )
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <main className="checkout-page">
      <header className="checkout-header">
        <button className="back-link type-small" onClick={() => onNavigate('home')}>
          <span aria-hidden="true">←</span> Retour au menu
        </button>
        <a className="brand" href="#menu" onClick={() => onNavigate('home')}>
          <img alt="OVERFLOW" className="brand-logo" src="/overflow-logo.png" />
        </a>
        <span className="checkout-step type-label">ÉTAPE 2 / 2</span>
      </header>
      <div className="checkout-layout">
        <section className="checkout-form-column">
          <p className="eyebrow type-label">DERNIÈRE ÉTAPE</p>
          <h1 className="type-h1">On livre où ?</h1>
          <p className="checkout-intro type-body">Quelques infos et on s’occupe du reste.</p>
          <form onSubmit={submit} className="checkout-form type-small">
            <label>
              Ton nom
              <input
                autoComplete="name"
                maxLength={80}
                onChange={(event) => onNameChange(event.target.value)}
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
                onChange={(event) => onRoomChange(event.target.value)}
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
                  <strong>À la livraison (liquide/CB)</strong>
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
            <label>
              <span className="label-with-badge">
                Qui te livre ?
                <small className="delivery-person-price-badge">+{formatPrice(deliveryPersonSupplementCents)}</small>
              </span>
              <select
                onChange={(event) => onDeliveryPersonChange(event.target.value)}
                value={deliveryPerson}
              >
                <option value="">Aucune préférence (gratuit)</option>
                {deliveryPeople.map((personName) => (
                  <option key={personName} value={personName}>
                    {personName}
                  </option>
                ))}
              </select>
            </label>
            <p className="delivery-person-caption muted type-small">
              <p>On te déconseille de choisir certaines personnes 👀</p>
              <p>Nous sommes pas responsable de l'absence de certains.</p>
              <br/>
            </p>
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
                : `${paymentMethod === 'online' ? 'Payer en ligne' : 'Valider ma commande'} · ${formatPrice(displayTotalCents)}`}
            </Button>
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
                      max={Math.min(maxPerOrder, stock[product.id] ?? maxPerOrder)}
                      onChange={(change) => onQuantityChange(product.id, change)}
                    />
                  </div>
                  <strong className="type-small">
                    {formatPrice(product.priceCents * quantity)}
                  </strong>
                </li>
              ))}
            </ul>
          )}
          {deliveryPerson && (
            <div className="summary-delivery-person type-small">
              <span>Livreur choisi : {deliveryPerson}</span>
              <span>+{formatPrice(deliveryPersonSupplementCents)}</span>
            </div>
          )}
          <div className="summary-total type-body">
            <span>Total à régler</span>
            <strong className="type-price">{formatPrice(displayTotalCents)}</strong>
          </div>
        </aside>
      </div>
    </main>
  )
}
