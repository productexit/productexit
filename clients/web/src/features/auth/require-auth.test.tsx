import { render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router'
import { expect, it } from 'vitest'
import { AuthContext, type AuthContextValue } from './auth-context'
import { RequireAuth } from './require-auth'

function Login() {
  return <p>from {(useLocation().state as { from: string }).from}</p>
}

it('remembers the whole address, query included', () => {
  render(
    <AuthContext value={{ status: 'anonymous', user: null } as AuthContextValue}>
      <MemoryRouter initialEntries={['/billing/return?session_id=cs_1&next=%2Fstudio#top']}>
        <Routes>
          <Route path="/login" element={<Login />} />
          <Route path="*" element={<RequireAuth>private</RequireAuth>} />
        </Routes>
      </MemoryRouter>
    </AuthContext>,
  )
  expect(screen.getByText('from /billing/return?session_id=cs_1&next=%2Fstudio#top')).toBeInTheDocument()
})
