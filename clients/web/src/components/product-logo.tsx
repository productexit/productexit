const sizes = {
  sm: 'size-10 rounded-xl text-lg',
  md: 'size-20 rounded-2xl text-3xl',
} as const

/**
 * A product's logo, or its first letter on a dark tile when it has none.
 * Decorative: the product name is always written next to it.
 */
export function ProductLogo({ name, logoUrl, size = 'md', className = '' }: {
  name: string
  logoUrl: string
  size?: keyof typeof sizes
  className?: string
}) {
  const box = `${sizes[size]} shrink-0 ${className}`
  if (logoUrl) {
    return <img src={logoUrl} alt="" className={`${box} bg-white object-contain ring-1 ring-slate-200`} />
  }
  return (
    <div className={`${box} flex items-center justify-center bg-ink`} aria-hidden="true">
      <span className="font-display text-brand-300">{name.slice(0, 1).toUpperCase()}</span>
    </div>
  )
}
