import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, type ReactNode, useEffect, useRef, useState } from 'react'
import { get, signIn } from './api'
import { filled, SampleData, Start } from './Start'

const problems: Record<string, string> = {
  wrong_password: 'That password is not correct. Check it and try again.',
  too_many_tries: 'Too many wrong passwords. Wait 15 minutes and try again.',
}

// Shows the page asked for once the server knows the visitor has the site password.
export function Door({ children }: { children: ReactNode }) {
  const session = useQuery({ queryKey: ['session'], queryFn: () => get<{ open: boolean }>('/session'), staleTime: Number.POSITIVE_INFINITY })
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
    onSuccess: () => queries.setQueryData(['session'], { open: true }),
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
    <Start title="Enter the site password" intro="You received it together with the link to this page.">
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
        <button type="submit" className={filled}>
          Open Unpack
        </button>
        <SampleData />
      </form>
    </Start>
  )
}
