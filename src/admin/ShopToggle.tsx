import { Button } from '../Button'

type Props = {
  open: boolean
  disabled: boolean
  onToggle: () => void
}

export function ShopToggle({ open, disabled, onToggle }: Props) {
  return (
    <div className="admin-row admin-shop">
      <strong className="type-body">Boutique ouverte</strong>
      <Button aria-checked={open} aria-label="Boutique ouverte" disabled={disabled} onClick={onToggle} role="switch" size="sm">
        {open ? 'Oui' : 'Non'}
      </Button>
    </div>
  )
}
