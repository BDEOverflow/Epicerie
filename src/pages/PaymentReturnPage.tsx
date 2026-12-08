import { Button } from '../Button'

export function PaymentReturnPage({ error }: { error: string }) {
  return (
    <main className="confirmation-page">
      <a className="brand" href="/">
        <img alt="OVERFLOW" className="brand-logo" src="/overflow-logo.png" />
      </a>
      <div className="confirmation-card" role="status">
        <h1 className="type-h2">{error ? 'Oups.' : 'Merci !'}</h1>
        <p>{error || 'On transmet ta commande au BDE…'}</p>
        {error && (
          <>
            <Button onClick={() => window.location.reload()}>Réessayer</Button>{' '}
            <Button onClick={() => window.location.assign('/')}>Retour au menu</Button>
          </>
        )}
      </div>
    </main>
  )
}
