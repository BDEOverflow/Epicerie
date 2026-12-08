import { Button } from './Button'
import { formatPrice, type Product } from './catalog'
import { ProductArtwork } from './ProductArtwork'
import { QuantityControl } from './QuantityControl'

type Props = {
  product: Product
  quantity: number
  onChange: (change: number) => void
}

export function ProductCard({ product, quantity, onChange }: Props) {
  return (
    <article className="product-card">
      <ProductArtwork image={product.image} label={product.imageAlt}>
        {quantity > 0 && <span className="in-cart type-label">{quantity} au panier</span>}
      </ProductArtwork>
      <div className="product-info">
        <h3 className="type-h3">{product.name}</h3>
        {product.detail && <p className="muted type-small">{product.detail}</p>}
        <div className="product-foot">
          <span className="type-price">{formatPrice(product.priceCents)}</span>
          {quantity > 0 ? (
            <QuantityControl name={product.name} quantity={quantity} onChange={onChange} />
          ) : (
            <Button aria-label={`Ajouter ${product.name} au panier`} onClick={() => onChange(1)} size="sm">
              Ajouter
            </Button>
          )}
        </div>
      </div>
    </article>
  )
}
