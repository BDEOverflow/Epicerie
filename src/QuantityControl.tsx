type Props = {
  name: string
  quantity: number
  max: number
  onChange: (change: number) => void
}

export function QuantityControl({ name, quantity, max, onChange }: Props) {
  return (
    <div className="quantity-control type-small">
      <button aria-label={`Retirer un ${name}`} onClick={() => onChange(-1)} type="button">−</button>
      <span>{quantity}</span>
      <button aria-label={`Ajouter un ${name}`} disabled={quantity >= max} onClick={() => onChange(1)} type="button">+</button>
    </div>
  )
}
