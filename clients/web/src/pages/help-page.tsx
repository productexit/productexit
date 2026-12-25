import type { ReactNode } from 'react'
import { Link } from 'react-router'

const SUPPORT_EMAIL = 'support@productexit.com'

/** Task-oriented help articles. They are guides (server/content/guides) tagged "help". */
const articles: { slug: string; title: string; summary: string }[] = [
  { slug: 'deal-room', title: 'The deal room, step by step', summary: 'Deal statuses, filling in and signing agreements, signed copies, the handover checklist and the data room.' },
  { slug: 'escrow-steps', title: 'Escrow, step by step', summary: 'What the buyer and seller each do on Escrow.com, who pays which fee, and the inspection period.' },
  { slug: 'disputes', title: 'Disputes', summary: 'How to raise an issue, what support can and can’t do, and how an issue ends.' },
  { slug: 'contacting-support', title: 'Contacting support', summary: 'What to include, how fast we reply, and what we will never ask you for.' },
  { slug: 'deleting-your-account', title: 'Deleting your account', summary: 'How to delete your account and its data, what is removed after 14 days, and what is kept.' },
]

const faqs: { q: string; a: ReactNode }[] = [
  {
    q: 'How do I browse listings?',
    a: (
      <>
        Anyone can search the marketplace without an account. Filter by category, price, metrics and more.
        Some listings keep identity or figures behind an NDA until you sign and the seller approves.
        For longer walkthroughs, see the <Link to="/guides" className="font-semibold text-brand-700">Guides</Link>.
      </>
    ),
  },
  {
    q: 'How do offers and auctions work?',
    a: (
      <>
        On a fixed-price listing you make an offer (or counter) after verifying your email. The seller can accept,
        decline or counter. Auctions take bids until they close; the seller may accept the high bid if the reserve
        was met. Once a price is agreed, both sides move into a deal room to sign agreements and fund escrow.
      </>
    ),
  },
  {
    q: 'What is an NDA on a listing?',
    a: (
      <>
        Sellers can hide name, description, financials, traction, media or tech until you sign their NDA.
        Built-in and custom (PDF) NDAs are supported. Signing requests seller approval; once approved, the hidden
        sections unlock for you. While a listing is under an exclusive letter of intent, only that buyer gets new NDAs approved.
      </>
    ),
  },
  {
    q: 'Do I get a copy of what I sign?',
    a: (
      <>
        Yes. Once everyone required has signed an agreement, letter of intent or NDA, we make a PDF with the signed
        text and an audit certificate, and email it to both parties. Download your copy from the deal room or from{' '}
        <Link to="/account/data" className="font-semibold text-brand-700">Settings → Your data</Link>. Your copy shows
        your own IP address and browser, not the other party’s.
      </>
    ),
  },
  {
    q: 'How do escrow and handover work?',
    a: (
      <>
        Product Exit brokers the sale through Escrow.com. After agreements are signed, the buyer opens an Escrow.com
        transaction from the deal room, funds it, and both parties complete pay, ship, receive and accept on Escrow.com.
        Product Exit mirrors status into the deal room and the handover checklist. Money is held until the buyer accepts
        (or a refund/dispute path is followed on Escrow.com). See{' '}
        <Link to="/guides/escrow-steps" className="font-semibold text-brand-700">Escrow, step by step</Link>.
      </>
    ),
  },
  {
    q: 'What does Product Exit charge?',
    a: (
      <>
        Success fees, escrow fee payer and listing plans are spelled out on the{' '}
        <Link to="/legal/fees" className="font-semibold text-brand-700">Fees</Link> page. Buyer Pro membership
        and featuring add-ons are optional; the success fee is collected through the Escrow.com transaction.
      </>
    ),
  },
  {
    q: 'I want to sell — where do I start?',
    a: (
      <>
        Create a listing in <Link to="/studio" className="font-semibold text-brand-700">Studio</Link>. Work through
        the readiness checklist (details, price, handover terms, optional revenue connect and domain check), then
        publish. You can edit live listing content; price and auction settings stay locked while it is listed.
        Practical articles live under <Link to="/guides" className="font-semibold text-brand-700">Guides</Link>.
      </>
    ),
  },
  {
    q: 'What if something goes wrong in a deal?',
    a: (
      <>
        Either party can raise an issue from the deal room; that pauses the deal while Product Exit support reviews it.
        Funded disputes that need escrow action are referred to Escrow.com — Product Exit never moves escrowed money itself.
        For account or marketplace questions outside an open deal, email support (below).
      </>
    ),
  },
  {
    q: 'How do I open a dispute?',
    a: (
      <>
        Either the buyer or the seller can raise an issue from the deal room. That pauses the deal and puts it in
        front of Product Exit support, who read the deal room and may add notes that both parties can see. It does
        not pause Escrow.com, so if Escrow.com holds the money, raise the problem there too. See{' '}
        <Link to="/guides/disputes" className="font-semibold text-brand-700">Disputes</Link>.
      </>
    ),
  },
  {
    q: 'How can a dispute end?',
    a: (
      <>
        Support records one of three outcomes. <strong>Resume</strong> puts the deal back where it was.{' '}
        <strong>Cancel</strong> ends the deal; it is not available once the deal is funded. <strong>Refer to
        Escrow.com</strong> is for funded deals: the deal stays disputed until Escrow.com releases the money to the
        seller or returns it to the buyer. Product Exit does not move money itself; Escrow.com holds and releases
        it. For what the outcomes mean for you in law, see the{' '}
        <Link to="/legal/terms" className="font-semibold text-brand-700">Terms</Link>.
      </>
    ),
  },
  {
    q: 'What do the deal stages mean?',
    a: (
      <>
        <strong>Letter of intent</strong> (larger or opted-in deals): both sides sign the agreed terms, then the deal
        moves to due diligence. <strong>Due diligence</strong>: the buyer reviews the data room and asks questions.{' '}
        <strong>Awaiting signatures</strong>: the binding agreements are signed. <strong>Awaiting funding</strong>:
        the buyer opens and funds the Escrow.com transaction. <strong>Handover in progress</strong>: funds are
        secured and the handover checklist is worked through. <strong>Completed</strong>: Escrow.com has paid the
        seller and the listing is sold. <strong>Cancelled</strong>: the deal ended without a sale. A deal can also be{' '}
        <strong>disputed</strong> or <strong>refunded</strong>.
      </>
    ),
  },
  {
    q: 'Who signs what in a deal?',
    a: (
      <>
        Every agreement is signed by typing your name, and you need a verified email first. A deal carries an asset
        purchase agreement, an IP assignment, a transition services agreement and a non-compete and support
        agreement (a share sale uses a share purchase agreement instead of the first two). Both parties sign each
        one, and larger deals also sign a letter of intent first. Signed text never changes afterwards.
      </>
    ),
  },
  {
    q: 'What is the data room for?',
    a: (
      <>
        The seller shares documents with the buyer in folders during due diligence. Access is checked on every
        request, some files may be view-only, and downloads of PDFs are watermarked for the buyer. Each folder has
        its own access level, set by the seller.
      </>
    ),
  },
  {
    q: 'What are due-diligence questions for?',
    a: (
      <>
        A buyer can ask the seller questions about a listing or a document in the data room. Only the buyer who
        asked and the seller can see a question and its answer, and both are emailed when one is asked or answered.
      </>
    ),
  },
]

/** /help: short FAQ and how to reach support. */
export function HelpPage() {
  return (
    <div className="mx-auto max-w-3xl px-6 py-12 lg:px-10">
      <nav aria-label="Breadcrumb">
        <ol className="flex gap-2 text-[15px] text-slate-600">
          <li><Link to="/listings" className="hover:text-ink">Marketplace</Link> /</li>
          <li aria-current="page" className="text-ink">Help</li>
        </ol>
      </nav>
      <h1 className="font-display mt-6 text-5xl">Help</h1>
      <p className="mt-4 text-lg leading-relaxed text-slate-600">
        Answers for buyers and sellers on Product Exit. Prefer a deeper read? Browse the{' '}
        <Link to="/guides" className="font-semibold text-brand-700">Guides</Link>.
      </p>

      <section aria-labelledby="contact-heading" className="mt-10 rounded-2xl border border-slate-200 bg-white p-6">
        <h2 id="contact-heading" className="text-xl font-bold">Contact support</h2>
        <p className="mt-2 text-slate-600">
          Email{' '}
          <a href={`mailto:${SUPPORT_EMAIL}`} className="font-semibold text-brand-700">
            {SUPPORT_EMAIL}
          </a>
          . Include your account email and any listing or deal reference so we can find the right thread. We aim to
          reply within one business day. We will never ask for your password, a two-factor code or card details.{' '}
          <Link to="/guides/contacting-support" className="font-semibold text-brand-700">More about contacting support</Link>
        </p>
      </section>

      <section aria-labelledby="articles-heading" className="mt-12">
        <h2 id="articles-heading" className="font-display text-2xl">Help articles</h2>
        <ul className="mt-6 grid gap-4 sm:grid-cols-2">
          {articles.map((a) => (
            <li key={a.slug}>
              <Link to={`/guides/${a.slug}`} className="block h-full rounded-2xl border border-slate-200 bg-white p-5 hover:border-brand-600">
                <span className="block text-lg font-semibold text-ink">{a.title}</span>
                <span className="mt-1 block text-slate-600">{a.summary}</span>
              </Link>
            </li>
          ))}
        </ul>
      </section>

      <section aria-labelledby="faq-heading" className="mt-12">
        <h2 id="faq-heading" className="font-display text-2xl">Frequently asked</h2>
        <dl className="mt-6 divide-y divide-slate-200 border-t border-slate-200">
          {faqs.map((item) => (
            <div key={item.q} className="py-6">
              <dt className="text-lg font-semibold text-ink">{item.q}</dt>
              <dd className="mt-2 leading-relaxed text-slate-600">{item.a}</dd>
            </div>
          ))}
        </dl>
      </section>
    </div>
  )
}
