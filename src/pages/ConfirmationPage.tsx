import { Button } from '../Button'
import type { Page } from '../navigation'

type Props = {
  name: string
  room: string
  paid: boolean
  onNavigate: (page: Page) => void
}

export function ConfirmationPage({ name, room, paid, onNavigate }: Props) {
  return (
    <main className="confirmation-page">
      <a className="brand" href="#menu" onClick={() => onNavigate('home')}>
        <img alt="OVERFLOW" className="brand-logo" src="/overflow-logo.png" />
      </a>
      <div className="confirmation-card">
        <span className="confirmation-check type-h1" aria-hidden="true">✓</span>
        <p className="eyebrow type-label">C’EST NOTÉ</p>
        <h1 className="type-h2">{name.trim() ? `Merci, ${name.trim()} !` : 'Merci !'}</h1>
        <p>
          On vient te livrer{room.trim() && ` en salle ${room.trim()}`}.{' '}
          {paid ? 'C’est déjà payé.' : 'Tu paies à la livraison.'}
        </p>
        <Button onClick={() => onNavigate('home')}>
          Retour au menu
        </Button>
      </div>
    </main>
  )
}
