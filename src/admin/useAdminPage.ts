import { useEffect, useState } from 'react'

const readPage = () => (window.location.hash === '#livreurs' ? 'livreurs' : 'boutique')

export function useAdminPage() {
  const [page, setPage] = useState(readPage)

  useEffect(() => {
    const update = () => setPage(readPage())

    window.addEventListener('hashchange', update)
    return () => window.removeEventListener('hashchange', update)
  }, [])

  return page
}
