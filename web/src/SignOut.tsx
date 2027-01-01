import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router'
import { get, signOut } from './api'
import { link } from './ui'

// open: this browser may enter. password: the site has one, which a developer's own computer does not need.
type Session = { open: boolean; password: boolean }

export const useSession = () => useQuery({ queryKey: ['session'], queryFn: () => get<Session>('/session'), staleTime: Number.POSITIVE_INFINITY })

export function SignOut() {
  const session = useSession()
  const queries = useQueryClient()
  const navigate = useNavigate()
  const leaving = useMutation({
    mutationFn: signOut,
    onSuccess: () => {
      navigate('/')
      queries.setQueryData(['session'], { open: false, password: true })
      queries.removeQueries({ predicate: (q) => q.queryKey[0] !== 'session' }) // answers this tab still holds
    },
  })
  if (!session.data?.password) return null
  return (
    <span className="inline-flex flex-wrap items-center gap-x-3">
      <button type="button" disabled={leaving.isPending} onClick={() => leaving.mutate()} className={`${link} min-h-11`}>
        Sign out
      </button>
      <span role="alert">{leaving.isError && 'Could not sign out. Try again.'}</span>
    </span>
  )
}
