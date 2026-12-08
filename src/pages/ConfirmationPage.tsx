import { Button } from '../Button'
import type { Page } from '../navigation'

type Props = {
  name: string
  room: string
  onNavigate: (page: Page) => void
}

export function ConfirmationPage({ name, room, onNavigate }: Props) {
  return (
    <main className="confirmation-page">
      <a className="brand" href="#menu" onClick={() => onNavigate('home')}>
        <img alt="OVERFLOW" className="brand-logo" src="/overflow-logo.png" />
      </a>
      <div className="confirmation-card">
        <span className="confirmation-check type-h1" aria-hidden="true">✓</span>
        <p className="eyebrow type-label">C’EST NOTÉ</p>
        <h1 className="type-h2">Merci, {name.trim()} !</h1>
        <p>
          Aperçu de commande prêt. Le paiement se fera à la livraison, en
          salle {room.trim()}.
        </p>
        <p className="confirmation-note type-small">
          Ce prototype ne sauvegarde ni ne transmet les commandes.
        </p>
        <Button onClick={() => onNavigate('home')}>
          Retour au menu
        </Button>
      </div>
    </main>
  )
}
