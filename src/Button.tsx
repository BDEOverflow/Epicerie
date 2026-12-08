import type { ButtonHTMLAttributes } from 'react'

type Props = ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: 'primary' | 'cta'
  size?: 'sm' | 'md' | 'lg'
}

export function Button({ variant = 'primary', size = 'md', className = '', children, ...props }: Props) {
  return (
    <button
      className={`button button-${variant} button-${size} type-small ${className}`}
      type="button"
      {...props}
    >
      <span>{children}</span>
    </button>
  )
}
