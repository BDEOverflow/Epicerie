import { useEffect, useMemo, useState } from 'react'
import { maxPerOrder, type Cart } from './cart'
import { products, type MenuCategory } from './catalog'
import type { Page } from './navigation'
import { CheckoutPage } from './pages/CheckoutPage'
import { ConfirmationPage } from './pages/ConfirmationPage'
import { HomePage } from './pages/HomePage'
import { PaymentReturnPage } from './pages/PaymentReturnPage'
import { loadCart, saveCart } from './storedCart'
import { usePaymentReturn } from './usePaymentReturn'
import { useShopOpen } from './useShopOpen'
import { useStock } from './useStock'
import './App.css'

function currentPage(): Page {
  if (window.location.hash === '#checkout')
    return 'checkout'
  if (window.location.hash === '#confirmation')
    return 'confirmation'
  return 'home'
}

function App() {
  const [page, setPage] = useState<Page>(currentPage)
  const [category, setCategory] = useState<MenuCategory>('snacks')
  const [cart, setCart] = useState<Cart>(loadCart)
  const [name, setName] = useState('')
  const [room, setRoom] = useState('')
  const [deliveryPerson, setDeliveryPerson] = useState('')
  const [paid, setPaid] = useState(false)
  const payment = usePaymentReturn((order) => {
    setName(order.name)
    setRoom(order.room)
    setCart({})
    setPaid(true)
    setPage('confirmation')
  })

  const [stock, refreshStock] = useStock(page)
  const [shopOpen, refreshShop] = useShopOpen(page)

  useEffect(() => saveCart(cart), [cart])

  useEffect(() => {
    const handleHashChange = () => setPage(currentPage())

    window.addEventListener('hashchange', handleHashChange)
    return () => window.removeEventListener('hashchange', handleHashChange)
  }, [])

  const cartItems = useMemo(
    () =>
      products.flatMap((product) => {
        // what the buyer asked for, capped by what is left
        const quantity = Math.min(cart[product.id] ?? 0, stock[product.id] ?? maxPerOrder)

        return quantity ? [{ product, quantity }] : []
      }),
    [cart, stock],
  )
  const itemCount = cartItems.reduce((sum, item) => sum + item.quantity, 0)
  // order total: unit price times quantity, summed over the cart
  const totalCents = cartItems.reduce(
    (sum, item) => sum + item.product.priceCents * item.quantity,
    0,
  )

  function navigate(nextPage: Page) {
    window.location.hash = nextPage === 'home' ? 'menu' : nextPage
    setPage(nextPage)
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }

  function updateQuantity(productId: string, change: number) {
    setCart((current) => {
      const max = Math.min(maxPerOrder, stock[productId] ?? maxPerOrder)
      // new quantity, clamped between 0 and what can be ordered
      const quantity = Math.min(max, Math.max(0, Math.min(current[productId] ?? 0, max) + change))
      const next = { ...current }

      if (quantity === 0)
        delete next[productId]
      else
        next[productId] = quantity
      return next
    })
  }

  function completeOrder() {
    setPaid(false)
    setCart({})
    setDeliveryPerson('')
    navigate('confirmation')
  }

  function refreshAvailability() {
    refreshStock()
    refreshShop()
  }

  if (payment.pending)
    return <PaymentReturnPage error={payment.error} />

  if (page === 'confirmation')
    return <ConfirmationPage name={name} room={room} paid={paid} onNavigate={navigate} />

  if (page === 'checkout') {
    return (
      <CheckoutPage
        cartItems={cartItems}
        stock={stock}
        onOrderRefused={refreshAvailability}
        itemCount={itemCount}
        totalCents={totalCents}
        name={name}
        room={room}
        deliveryPerson={deliveryPerson}
        onNameChange={setName}
        onRoomChange={setRoom}
        onDeliveryPersonChange={setDeliveryPerson}
        onQuantityChange={updateQuantity}
        onOrderAccepted={completeOrder}
        onNavigate={navigate}
      />
    )
  }

  return (
    <HomePage
      cart={cart}
      stock={stock}
      shopOpen={shopOpen}
      category={category}
      onCategoryChange={setCategory}
      itemCount={itemCount}
      totalCents={totalCents}
      onQuantityChange={updateQuantity}
      onNavigate={navigate}
    />
  )
}

export default App
