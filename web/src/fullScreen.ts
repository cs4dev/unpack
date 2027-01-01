import { type RefObject, useEffect, useRef, useState } from 'react'

const typing = 'input:not([type=range]), textarea, select, [contenteditable]'

// Full screen with the F key. Where the browser refuses, the element fills the window instead.
export function useFullScreen(stage: RefObject<HTMLElement | null>, icon: RefObject<HTMLElement | null>) {
  const [full, setFull] = useState(false)
  const toggle = async () => {
    if (full) return leave()
    try {
      await stage.current?.requestFullscreen()
      if (document.fullscreenElement === stage.current) return
    } catch {
      // Refused, as in some embedded views, or not there at all, as on some phones.
    }
    setFull(true)
  }
  const leave = async () => {
    if (document.fullscreenElement) await document.exitFullscreen()
    setFull(false)
  }

  // The listeners always see the latest state.
  const latest = useRef({ full, toggle, leave })
  useEffect(() => {
    latest.current = { full, toggle, leave }
  })
  useEffect(() => {
    const changed = () => setFull(document.fullscreenElement !== null && document.fullscreenElement === stage.current)
    const pressed = (e: KeyboardEvent) => {
      const now = latest.current
      const target = e.target instanceof Element ? e.target : null
      if (e.key.toLowerCase() === 'f' && !e.repeat && !e.ctrlKey && !e.metaKey && !e.altKey && stage.current && !target?.closest(typing)) {
        e.preventDefault()
        now.toggle()
      }
      if (!now.full) return
      if (e.key === 'Escape') {
        e.preventDefault()
        now.leave()
      }
      if (e.key === 'Tab') {
        // Nothing outside can be seen, so the keyboard stays inside.
        const all = [...(stage.current?.querySelectorAll<HTMLElement>('button, input, textarea, summary') ?? [])].filter((x) => x.tabIndex >= 0 && x.getClientRects().length)
        const [first, last] = [all[0], all.at(-1)]
        if (e.shiftKey && (target === first || target === stage.current)) {
          e.preventDefault()
          last?.focus()
        } else if (!e.shiftKey && target === last) {
          e.preventDefault()
          first?.focus()
        }
      }
    }
    document.addEventListener('fullscreenchange', changed)
    document.addEventListener('keydown', pressed)
    return () => {
      document.removeEventListener('fullscreenchange', changed)
      document.removeEventListener('keydown', pressed)
    }
  }, [stage])

  const opened = useRef(false)
  useEffect(() => {
    if (full) {
      opened.current = true
      stage.current?.focus({ preventScroll: true })
      document.body.style.overflow = 'hidden' // the page behind does not scroll
      return () => {
        document.body.style.overflow = ''
      }
    }
    if (opened.current) icon.current?.focus({ preventScroll: true })
    opened.current = false
  }, [full, stage, icon])
  return { full, toggle, leave }
}
