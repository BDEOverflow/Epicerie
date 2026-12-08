import type { ReactNode } from 'react'

export function ProductArtwork({ image, label, children }: { image: string; label: string; children?: ReactNode }) {
  return (
    <div className="product-art">
      <img alt={label} loading="lazy" src={image} />
      {children}
    </div>
  )
}
