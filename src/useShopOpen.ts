import { useCallback, useEffect, useState } from 'react'

// null while loading; an unreachable API counts as open, checkout still enforces the real state
export function useShopOpen(page: string): [boolean | null, () => void] {
  const [open, setOpen] = useState<boolean | null>(null)
  const refresh = useCallback(() => {
    fetch('/api/shop')
      .then((response) => response.json())
      .then((shop) => setOpen(shop.open !== false))
      .catch(() => setOpen(true))
  }, [])

  useEffect(refresh, [refresh, page])

  return [open, refresh]
}
