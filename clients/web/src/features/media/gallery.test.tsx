import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'
import { ListingGallery } from './gallery'

const video = { provider: 'youtube' as const, url: 'https://www.youtube.com/watch?v=dQw4w9WgXcQ', embedUrl: 'https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ?rel=0' }
const images = [
  { id: '90000000-0000-4000-8000-000000000001', url: '/api/v1/product-images/1' },
  { id: '90000000-0000-4000-8000-000000000002', url: '/api/v1/product-images/2' },
]

describe('ListingGallery', () => {
  it('renders nothing without media', () => {
    const { container } = render(<ListingGallery name="ShipLog" video={null} images={[]} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('opens on the featured video and lets viewers browse the photos', async () => {
    const user = userEvent.setup()
    render(<ListingGallery name="ShipLog" video={video} images={images} />)

    expect(screen.getByTitle('ShipLog video')).toHaveAttribute('src', video.embedUrl)
    expect(screen.getByText('1 / 3')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Next' }))
    expect(screen.queryByTitle('ShipLog video')).not.toBeInTheDocument()
    expect(screen.getByAltText('ShipLog screenshot 1 of 2')).toHaveAttribute('src', images[0]!.url)

    await user.click(screen.getByRole('button', { name: 'Screenshot 2' }))
    expect(screen.getByAltText('ShipLog screenshot 2 of 2')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Next' })) // wraps to the video
    expect(screen.getByTitle('ShipLog video')).toBeInTheDocument()
  })

  it('shows a single photo without navigation', () => {
    render(<ListingGallery name="ShipLog" video={null} images={images.slice(0, 1)} />)
    expect(screen.getByAltText('ShipLog screenshot 1 of 1')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Next' })).not.toBeInTheDocument()
  })
})
