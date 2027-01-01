import { useMutation, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, type ReactNode, useEffect, useRef, useState } from 'react'
import { signIn } from './api'
import { Mark } from './Layout'
import parcel from './parcel.svg'
import { useSession } from './SignOut'

const problems: Record<string, string> = {
  wrong_password: 'That password is not correct. Check it and try again.',
  too_many_tries: 'Too many wrong passwords. Wait 15 minutes and try again.',
}

// Shows the page asked for once the server knows the visitor has the site password.
export function Door({ children }: { children: ReactNode }) {
  const session = useSession()
  if (session.isPending) return null
  // When the server does not answer, each page says so itself.
  return session.data?.open === false ? <SignIn /> : children
}

export function SignIn() {
  const queries = useQueryClient()
  const [password, setPassword] = useState('')
  const [shown, setShown] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  const entering = useMutation({
    mutationFn: signIn,
    onSuccess: () => queries.setQueryData(['session'], { open: true, password: true }),
    onError: () => setPassword(''),
  })
  useEffect(() => {
    if (entering.isError) input.current?.focus()
  }, [entering.isError])
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (password.trim() && !entering.isPending) entering.mutate(password)
  }
  const problem = entering.error && (problems[entering.error.message] ?? 'The password could not be checked. Try again.')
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
          <h2 className="text-[28px] leading-tight font-bold tracking-[-.04em] sm:text-[34px]">Enter the site password</h2>
          <p className="mt-2 mb-4.5 text-muted sm:mb-6">You received it together with the link to this page.</p>
          <form onSubmit={submit}>
            {/* Lets password managers save the password. */}
            <input type="text" autoComplete="username" value="unpack" readOnly hidden />
            <label htmlFor="password" className="mb-1.5 block font-semibold">
              Site password
            </label>
            <div className="relative">
              <input
                id="password"
                ref={input}
                type={shown ? 'text' : 'password'}
                required
                autoComplete="current-password"
                autoCapitalize="none"
                autoCorrect="off"
                spellCheck={false}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                aria-invalid={problem ? true : undefined}
                aria-describedby="problem"
                className="block min-h-12.5 w-full rounded-lg border border-[#8b8a97] bg-white py-3 pr-13.5 pl-3 aria-invalid:border-[#b3261e]"
              />
              <button
                type="button"
                aria-label={shown ? 'Hide password' : 'Show password'}
                onClick={() => setShown(!shown)}
                className="absolute inset-y-0 right-0 grid w-12.5 cursor-pointer place-items-center text-muted"
              >
                <svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" aria-hidden="true">
                  <path d="M2 12s3.6-6.5 10-6.5S22 12 22 12s-3.6 6.5-10 6.5S2 12 2 12z" />
                  <circle cx="12" cy="12" r="3" />
                  {shown && <path d="M4 4l16 16" />}
                </svg>
              </button>
            </div>
            <p id="problem" role="alert" className={`text-[15px] text-[#b3261e] ${problem ? 'mt-2' : ''}`}>
              {problem}
            </p>
            <button type="submit" className="mt-3 min-h-12.5 w-full cursor-pointer rounded-lg bg-brand-strong text-[17px] font-semibold text-white hover:bg-[#8d0740]">
              Open Unpack
            </button>
            <p className="mt-6.5 border-t border-line pt-4 text-[13px] text-muted">
              <b className="mr-2 text-ink">Sample data</b>
              Restaurants, shops, notes and figures are fictional.
            </p>
          </form>
        </div>
      </div>
    </main>
  )
}
