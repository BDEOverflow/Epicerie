// Kept in sync by hand with the whitelist in api/main.go (`deliveryPeople`).
// The list here is only for display: the backend is the sole source of truth and
// rejects any name, or any supplement, it did not compute itself.
export const deliveryPeople = [
  'Noé',
  'Jules',
  'Bassirou',
  'Julien',
  'Mazz',
  'Léo',
  'Adrien',
  'Dragos',
  'Younes',
  'Evanne',
  'Mathieu',
  'Enzo',
  'Christophe',
] as const

export const deliveryPersonSupplementCents = 50
