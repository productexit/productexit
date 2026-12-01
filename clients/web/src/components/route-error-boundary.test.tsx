import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { RouteErrorBoundary, RouteErrorOutlet } from './route-error-boundary'

let fail = false

function Flaky() {
  if (fail) throw new Error('kaboom')
  return <p>All clear</p>
}

function Broken(): never {
  throw new Error('kaboom')
}

describe('RouteErrorBoundary', () => {
  beforeEach(() => {
    fail = false
    vi.spyOn(console, 'error').mockImplementation(() => {})
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('shows a fallback when a child throws and remounts it on try again', async () => {
    fail = true
    const user = userEvent.setup()
    render(
      <MemoryRouter>
        <RouteErrorBoundary>
          <Flaky />
        </RouteErrorBoundary>
      </MemoryRouter>,
    )

    expect(screen.getByRole('heading', { name: 'Something went wrong' })).toBeInTheDocument()
    expect(screen.getByRole('alert')).toHaveTextContent('could not be shown')
    expect(screen.getByRole('link', { name: 'Go home' })).toHaveAttribute('href', '/')
    expect(screen.queryByText('kaboom')).not.toBeInTheDocument()
    expect(console.error).toHaveBeenCalledWith(expect.objectContaining({ message: 'kaboom' }), expect.any(String))

    fail = false
    await user.click(screen.getByRole('button', { name: 'Try again' }))
    expect(screen.getByText('All clear')).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Something went wrong' })).not.toBeInTheDocument()
  })

  it('keeps surrounding chrome and clears the fallback when the route changes', async () => {
    const user = userEvent.setup()
    render(
      <MemoryRouter initialEntries={['/broken']}>
        <p>Site nav</p>
        <Routes>
          <Route element={<RouteErrorOutlet />}>
            <Route path="/broken" element={<Broken />} />
            <Route path="/" element={<p>Home page</p>} />
          </Route>
        </Routes>
      </MemoryRouter>,
    )

    expect(screen.getByText('Site nav')).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Something went wrong' })).toBeInTheDocument()

    await user.click(screen.getByRole('link', { name: 'Go home' }))
    expect(screen.getByText('Home page')).toBeInTheDocument()
    expect(screen.getByText('Site nav')).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Something went wrong' })).not.toBeInTheDocument()
  })
})
