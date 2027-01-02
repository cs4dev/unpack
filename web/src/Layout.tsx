import type { ReactNode } from 'react'
import { Link, NavLink } from 'react-router'
import { SignOut } from './SignOut'

// A page joins the navigation when it is built.
const pages = [
  { to: '/ask', label: 'Ask' },
  { to: '/map', label: 'Map' },
  { to: '/metrics', label: 'Metrics' },
  { to: '/tests', label: 'How it’s tested' },
  { to: '/usage', label: 'Usage' },
]

const bar = 'mx-auto flex w-[90%] max-w-[1100px] flex-wrap items-center gap-x-1 gap-y-2.5 sm:gap-2.5'

const widths = {
  narrow: 'w-[90%] max-w-[820px] lg:pt-14',
  medium: 'w-[90%] max-w-[940px] lg:pt-14',
  normal: 'w-[90%] max-w-[1060px] lg:pt-14',
  wide: 'w-[90%] max-w-[1100px] lg:pt-14',
  map: 'w-[92%] max-w-[1160px]',
}

export const Mark = ({ className }: { className: string }) => (
  <svg width="34" height="34" viewBox="0 0 34 34" aria-hidden="true">
    <path
      className={className}
      d="M1 7 10 3 17 7 24 3 33 7 26 12 33 17 24 22 17 17 10 22 1 17 8 12Z M5 21 10 24 16 20 16 33 5 27ZM18 20 24 24 29 21V27L18 33Z"
    />
  </svg>
)

export function Layout({ title, width = 'normal', children }: { title: string; width?: keyof typeof widths; children: ReactNode }) {
  return (
    <div className="flex min-h-screen flex-col">
      <title>{`${title} · Unpack`}</title>
      <header className="border-b border-line">
        <nav aria-label="Main" className={`${bar} py-4`}>
          <Link to="/" className="mr-1 flex basis-full items-center sm:basis-auto gap-1.5 text-[22px] sm:mr-6 sm:gap-2 sm:text-[26px] font-bold tracking-tight">
            <Mark className="fill-brand" />
            Unpack
          </Link>
          {pages.map((p) => (
            <NavLink
              key={p.to}
              to={p.to}
              className="flex min-h-11 items-center rounded-lg px-[7px] text-[13px] font-medium sm:px-2.5 sm:text-base text-muted hover:bg-line hover:text-ink aria-[current=page]:bg-brand-soft aria-[current=page]:text-brand"
            >
              {p.label}
            </NavLink>
          ))}
        </nav>
      </header>
      <main className={`mx-auto flex-1 pt-8 pb-11 lg:pb-18 ${widths[width]}`}>{children}</main>
      <footer className="border-t border-line text-[13px] text-muted">
        <div className={`${bar} justify-between pt-3 pb-14`}>
          <p>
            <b className="mr-2.5 text-ink">Sample data</b>
            Restaurants, shops, notes and figures are fictional. Dates are relative to Mon 30 Nov 2026.
          </p>
          <SignOut />
        </div>
      </footer>
    </div>
  )
}

