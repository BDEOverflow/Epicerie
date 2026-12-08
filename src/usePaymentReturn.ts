import { useEffect, useState } from 'react'
import { paymentReturn, type ConfirmedOrder } from './paymentReturn'

export function usePaymentReturn(onConfirmed: (order: ConfirmedOrder) => void) {
  const [pending, setPending] = useState(paymentReturn !== null)
  const [error, setError] = useState('')

  useEffect(() => {
    let active = true

    paymentReturn
      ?.then((order) => {
        if (!active)
          return
        // drops the token from the address bar once the order is through
        window.history.replaceState(null, '', '/#confirmation')
        onConfirmed(order)
        setPending(false)
      })
      .catch((failure: Error) => {
        if (active)
          setError(failure.message)
      })
    return () => {
      active = false
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  return { pending, error }
}
