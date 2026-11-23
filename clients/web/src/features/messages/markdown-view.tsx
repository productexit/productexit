import Markdown from 'react-markdown'
import remarkGfm from 'remark-gfm'

/**
 * Renders a message. Raw HTML is never rendered, images are dropped (a remote
 * image would tell its host who read the message), and links open in a new
 * tab without passing the referrer.
 */
export function MarkdownView({ source }: { source: string }) {
  return (
    <div className="md text-[15px] leading-relaxed">
      <Markdown
        remarkPlugins={[remarkGfm]}
        disallowedElements={['img']}
        components={{
          a: ({ href, children }) => (
            <a href={href} target="_blank" rel="noopener noreferrer nofollow ugc">
              {children}
            </a>
          ),
        }}
      >
        {source}
      </Markdown>
    </div>
  )
}
