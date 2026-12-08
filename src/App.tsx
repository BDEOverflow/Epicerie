import { useEffect, useMemo, useState } from 'react'
import type { Cart } from './cart'
import { products, type MenuCategory } from './catalog'
import type { Page } from './navigation'
import { CheckoutPage } from './pages/CheckoutPage'
import { ConfirmationPage } from './pages/ConfirmationPage'
import { HomePage } from './pages/HomePage'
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
  const [cart, setCart] = useState<Cart>({})
  const [name, setName] = useState('')
  const [room, setRoom] = useState('')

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
      // new quantity, clamped between 0 and 20
      const quantity = Math.min(20, Math.max(0, (current[productId] ?? 0) + change))
      const next = { ...current }

      if (quantity === 0)
        delete next[productId]
      else
        next[productId] = quantity
      return next
    })
  }

  function completeOrder() {
    setCart({})
    navigate('confirmation')
  }

  if (page === 'confirmation')
    return <ConfirmationPage name={name} room={room} onNavigate={navigate} />

  if (page === 'checkout') {
    return (
      <CheckoutPage
        cartItems={cartItems}
        itemCount={itemCount}
        totalCents={totalCents}
        name={name}
        room={room}
        onNameChange={setName}
        onRoomChange={setRoom}
        onQuantityChange={updateQuantity}
        onOrderAccepted={completeOrder}
        onNavigate={navigate}
      />
    )
  }

  return (
    <HomePage
      cart={cart}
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
