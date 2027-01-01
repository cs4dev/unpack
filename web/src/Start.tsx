import type { ReactNode } from 'react'
import { Mark } from './Layout'
import parcel from './parcel.svg'

export const wide =
  'mt-3 flex min-h-12.5 w-full cursor-pointer items-center justify-center rounded-lg border border-brand-strong text-[17px] font-semibold'
export const filled = `${wide} bg-brand-strong text-white hover:bg-[#8d0740]`

// The two pages before the navigation: the site password, and the first question. Phones show only the icon above the form.
export function Start({ title, intro, children }: { title: string; intro: string; children: ReactNode }) {
  return (
    <main className="grid min-h-screen grid-rows-[auto_1fr] lg:grid-cols-[55%_45%] lg:grid-rows-none">
      <title>Unpack</title>
      <div className="flex flex-col justify-center bg-linear-145 from-[#2b1122] to-[#43152f] to-78% px-[6%] py-4 text-white sm:pt-6.5 sm:pb-5 lg:px-[9%] lg:py-11">
        <p className="flex items-center gap-2.5 text-[28px] font-bold tracking-tight">
          <Mark className="fill-white" />
          <span className="sr-only sm:not-sr-only">Unpack</span>
        </p>
        <h1 className="sr-only text-[52px] leading-[1.04] font-bold tracking-[-.055em] sm:not-sr-only sm:mt-4.5 sm:mb-2.5 lg:mt-9 lg:mb-4.5 lg:text-[clamp(40px,4.5vw,62px)]">
          Ask a question.
          <br />
          Get an answer
          <br />
          <em className="font-serif font-normal tracking-[-.045em]">with receipts.</em>
        </h1>
        <p className="hidden max-w-[42ch] leading-relaxed text-[#e3cdd8] sm:block lg:text-lg">
          See why food and grocery orders moved, and open any number to check how it was calculated.
        </p>
        <img src={parcel} alt="" width="670" height="560" className="mx-auto hidden h-auto w-full max-w-62.5 sm:block lg:mt-2.5 lg:max-w-135" />
      </div>
      <div className="grid items-start bg-[#faf7f8] px-[6%] pt-7 pb-11 lg:items-center lg:p-9">
        <div className="mx-auto w-full max-w-130 lg:max-w-100">
          <h2 className="text-[28px] leading-tight font-bold tracking-[-.04em] sm:text-[34px]">{title}</h2>
          <p className="mt-2 mb-4.5 text-muted sm:mb-6">{intro}</p>
          {children}
        </div>
      </div>
    </main>
  )
}

export const SampleData = ({ children }: { children?: ReactNode }) => (
  <p className="mt-6.5 border-t border-line pt-4 text-[13px] text-muted">
    <b className="mr-2 text-ink">Sample data</b>
    Restaurants, shops and figures are fictional.{children}
  </p>
)
