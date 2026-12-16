import { useEffect, useState } from 'react'

// an unreachable API leaves only "no preference", which is always valid
export function useDeliveryPeople() {
  const [people, setPeople] = useState<string[]>([])

  useEffect(() => {
    fetch('/api/delivery-people')
      .then((response) => response.json())
      .then((names) => setPeople(Array.isArray(names) ? names : []))
      .catch(() => setPeople([]))
  }, [])

  return people
}
