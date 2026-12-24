import { SocialIcon } from '../features/links/social-icon'
import { SOCIAL_ACCOUNTS } from '../lib/social-accounts'

function LinkedInIcon({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 24 24" aria-hidden focusable={false} className={className} fill="none" stroke="currentColor" strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round">
      <rect x="3" y="3" width="18" height="18" rx="3" />
      <path d="M7.5 10.5v6M7.5 7.5v.01M11.5 16.5v-6M11.5 13a2.5 2.5 0 0 1 5 0v3.5" />
    </svg>
  )
}

/** Links to Product Exit's own social accounts. They are ours, so there is no "you're leaving" notice. */
export function SocialAccounts() {
  return (
    <ul aria-label="Product Exit on social media" className="-ml-2 flex flex-wrap gap-1 text-slate-600">
      {SOCIAL_ACCOUNTS.map(({ platform, label, url }) => (
        <li key={platform}>
          <a
            href={url}
            target="_blank"
            rel="me noopener"
            aria-label={`Product Exit on ${label} (opens in a new tab)`}
            className="block rounded-lg p-2 hover:text-ink"
          >
            {platform === 'linkedin' ? <LinkedInIcon className="size-5" /> : <SocialIcon platform={platform} className="size-5" />}
          </a>
        </li>
      ))}
    </ul>
  )
}
