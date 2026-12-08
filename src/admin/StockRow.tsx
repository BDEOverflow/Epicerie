import { useState, type FormEvent } from 'react'
import { Button } from '../Button'
import type { Product } from '../catalog'

type Props = {
  product: Product
  level: number
  disabled: boolean
  onAdjust: (quantity: number) => Promise<boolean>
}

export function StockRow({ product, level, disabled, onAdjust }: Props) {
  const [amount, setAmount] = useState('')

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (await onAdjust(Number(amount)))
      setAmount('')
  }

  return (
    <li className="admin-row">
      <strong className="type-body">{product.name}</strong>
      <span className="type-price">{level}</span>
      <div className="quantity-control type-small">
        <button aria-label={`Retirer 1 ${product.name}`} disabled={disabled || level === 0} onClick={() => onAdjust(-1)} type="button">−</button>
        <button aria-label={`Ajouter 1 ${product.name}`} disabled={disabled} onClick={() => onAdjust(1)} type="button">+</button>
      </div>
      <form className="admin-adjust type-small" onSubmit={submit}>
        <input
          aria-label={`Quantité à ajouter ou retirer pour ${product.name}`}
          max={1000}
          min={-1000}
          onChange={(event) => setAmount(event.target.value)}
          placeholder="+24 / -3"
          required
          step={1}
          type="number"
          value={amount}
        />
        <Button disabled={disabled || !Number(amount)} size="sm" type="submit">Valider</Button>
      </form>
    </li>
  )
}
