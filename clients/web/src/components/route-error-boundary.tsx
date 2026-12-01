import { Component, type ErrorInfo, type ReactNode } from 'react'
import { Link, Outlet, useLocation } from 'react-router'
import { reportError } from '../lib/error-tracking'

type BoundaryProps = {
  children: ReactNode
  /**
   * When this changes while the fallback is showing, the children render again.
   * Route wrappers pass the location key so a navigation leaves the fallback.
   */
  resetKey?: string
}

type BoundaryState = {
  error: Error | null
}

/** Route render failures are reported here. */
function reportRouteError(error: Error, info: ErrorInfo) {
  console.error(error, info.componentStack ?? '')
  reportError(error, 'boundary')
}

/** Catches a render error in `children` and shows a way back, without unmounting whatever rendered this boundary. */
export class RouteErrorBoundary extends Component<BoundaryProps, BoundaryState> {
  state: BoundaryState = { error: null }

  static getDerivedStateFromError(error: Error): BoundaryState {
    return { error }
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    reportRouteError(error, info)
  }

  componentDidUpdate(prev: BoundaryProps) {
    if (this.state.error && prev.resetKey !== this.props.resetKey) {
      this.setState({ error: null })
    }
  }

  retry = () => {
    this.setState({ error: null })
  }

  render() {
    if (this.state.error) return <RouteErrorFallback onRetry={this.retry} />
    return this.props.children
  }
}

function RouteErrorFallback({ onRetry }: { onRetry: () => void }) {
  return (
    <div className="mx-auto max-w-lg px-6 py-24 text-center" role="alert">
      <h1 className="font-display text-4xl text-ink">Something went wrong</h1>
      <p className="mt-3 text-slate-600">This page ran into a problem and could not be shown.</p>
      <div className="mt-8 flex flex-wrap items-center justify-center gap-x-6 gap-y-3">
        <button
          type="button"
          onClick={onRetry}
          className="rounded-lg bg-ink px-4 py-2 font-semibold text-white hover:bg-ink-soft"
        >
          Try again
        </button>
        <Link to="/" className="font-semibold text-brand-700 hover:text-ink">
          Go home
        </Link>
      </div>
    </div>
  )
}

/** Resets after a navigation so the fallback does not stick to the next page. */
export function RoutedErrorBoundary({ children }: { children: ReactNode }) {
  const { key } = useLocation()
  return <RouteErrorBoundary resetKey={key}>{children}</RouteErrorBoundary>
}

/** Catches a render error in the matched child routes and leaves the surrounding layout mounted. */
export function RouteErrorOutlet() {
  return (
    <RoutedErrorBoundary>
      <Outlet />
    </RoutedErrorBoundary>
  )
}
