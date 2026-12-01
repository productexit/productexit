import Markdown from 'react-markdown'
import remarkGfm from 'remark-gfm'

/** A legal document: headings and lists styled, raw HTML and images never rendered. */
export function LegalMarkdown({ source }: { source: string }) {
  return (
    <div className="text-[17px] leading-relaxed text-slate-700">
      <Markdown
        remarkPlugins={[remarkGfm]}
        disallowedElements={['img']}
        components={{
          h1: ({ children }) => <h1 className="font-display text-4xl text-ink">{children}</h1>,
          h2: ({ children }) => <h2 className="mt-8 text-2xl font-bold tracking-tight text-ink">{children}</h2>,
          h3: ({ children }) => <h3 className="mt-6 text-xl font-bold text-ink">{children}</h3>,
          p: ({ children }) => <p className="mt-4">{children}</p>,
          ul: ({ children }) => <ul className="mt-4 list-disc space-y-1 pl-6">{children}</ul>,
          ol: ({ children }) => <ol className="mt-4 list-decimal space-y-1 pl-6">{children}</ol>,
          table: ({ children }) => (
            <div className="mt-4 overflow-x-auto">
              <table className="w-full border-collapse text-left text-[15px]">{children}</table>
            </div>
          ),
          th: ({ children }) => <th scope="col" className="border border-slate-300 bg-slate-50 px-3 py-2 align-top font-semibold text-ink">{children}</th>,
          td: ({ children }) => <td className="border border-slate-300 px-3 py-2 align-top">{children}</td>,
          blockquote: ({ children }) => <blockquote className="mt-4 border-l-4 border-amber-300 bg-amber-50 px-4 py-2 text-amber-900">{children}</blockquote>,
          a: ({ href, children }) => (
            <a href={href} target="_blank" rel="noopener noreferrer nofollow" className="font-semibold text-brand-700 underline underline-offset-2">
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
