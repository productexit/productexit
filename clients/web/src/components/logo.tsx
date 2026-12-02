type LogoVariant = 'color' | 'dark' | 'mono'

const lockups: Record<'dark' | 'mono', string> = {
  // Self-contained plate (#0E1024). Do not place this on a background of another color.
  dark: '/brand/logo-dark.svg',
  mono: '/brand/logo-mono.svg',
}

/**
 * Product Exit lockup. The color variant is mark + wordmark in the page font so
 * type stays sharp; dark/mono stay single SVG plates for placing on other grounds.
 * Below `sm`, the wordmark hides so the header still fits beside account actions.
 */
export function Logo({ variant = 'color', className }: { variant?: LogoVariant; className?: string }) {
  if (variant !== 'color') {
    return <img src={lockups[variant]} alt="Product Exit" className={`block h-10 w-auto ${className ?? ''}`} />
  }

  return (
    <span className={`inline-flex items-center gap-3 ${className ?? ''}`}>
      <img src="/brand/mark.svg" alt="" aria-hidden className="block h-6 w-auto shrink-0 sm:h-7" />
      <span className="hidden leading-none text-xl font-bold tracking-[-0.035em] text-ink sm:inline">
        Product Exit
      </span>
    </span>
  )
}
