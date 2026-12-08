import { useCallback, useEffect, useState } from 'react'

export type Stock = Record<string, number>

// an empty object means "unknown": the API still refuses oversold orders
export function useStock(page: string): [Stock, () => void] {
  const [stock, setStock] = useState<Stock>({})
  const refresh = useCallback(() => {
    fetch('/api/stock')
      .then((response) => (response.ok ? response.json() : {}))
      .then(setStock)
      .catch(() => setStock({}))
  }, [])

  useEffect(refresh, [refresh, page])

  return [stock, refresh]
}
