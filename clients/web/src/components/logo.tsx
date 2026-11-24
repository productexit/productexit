type LogoVariant = 'color' | 'dark' | 'mono'

const lockups: Record<LogoVariant, string> = {
  color: '/brand/logo.svg',
  // Self-contained plate (#0E1024). Do not place this on a background of another color.
  dark: '/brand/logo-dark.svg',
  mono: '/brand/logo-mono.svg',
}

/**
 * Product Exit lockup. On viewports below `sm`, the color lockup collapses to the
 * mark so the header still fits beside the account actions.
 */
export function Logo({ variant = 'color', className = 'h-8 w-auto' }: { variant?: LogoVariant; className?: string }) {
  const lockup = lockups[variant]

  if (variant !== 'color') {
    return <img src={lockup} alt="Product Exit" className={`block ${className}`} />
  }

  return (
    <picture className="inline-flex">
      <source media="(min-width: 640px)" srcSet={lockup} />
      <img src="/brand/mark.svg" alt="Product Exit" className={`block ${className}`} />
    </picture>
  )
}
