import Markdown from 'react-markdown'
import remarkGfm from 'remark-gfm'
import { Link } from 'react-router'

/**
 * A guide body. Links to pages on this site stay in the app; anything else opens
 * in a new tab without passing the referrer. Raw HTML and images are never rendered.
 */
export function GuideMarkdown({ source }: { source: string }) {
  return (
    <div className="text-[17px] leading-relaxed text-slate-700">
      <Markdown
        remarkPlugins={[remarkGfm]}
        disallowedElements={['img']}
        components={{
          h2: ({ children }) => <h2 className="font-display mt-10 text-3xl text-ink">{children}</h2>,
          h3: ({ children }) => <h3 className="mt-8 text-xl font-bold text-ink">{children}</h3>,
          p: ({ children }) => <p className="mt-4">{children}</p>,
          ul: ({ children }) => <ul className="mt-4 list-disc space-y-2 pl-6">{children}</ul>,
          ol: ({ children }) => <ol className="mt-4 list-decimal space-y-2 pl-6">{children}</ol>,
          a: ({ href, children }) => {
            if (href?.startsWith('/')) {
              return <Link to={href} className="font-semibold text-brand-700 underline underline-offset-2">{children}</Link>
            }
            return (
              <a href={href} target="_blank" rel="noopener noreferrer nofollow" className="font-semibold text-brand-700 underline underline-offset-2">
                {children}
              </a>
            )
          },
        }}
      >
        {source}
      </Markdown>
    </div>
  )
}
