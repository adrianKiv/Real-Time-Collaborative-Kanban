import { useEffect, useRef } from 'react'

const FOCUSABLE = [
  'a[href]',
  'button:not([disabled])',
  'textarea:not([disabled])',
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  '[tabindex]:not([tabindex="-1"])',
].join(', ')

// Keyboard plumbing every dialog needs: move focus inside on open, keep Tab
// cycling within the dialog, close on Escape, and hand focus back to whatever
// opened it. Returns the ref to put on the dialog container.
export default function useModalA11y(open, onClose) {
  const ref = useRef(null)
  const closeRef = useRef(onClose)

  useEffect(() => {
    closeRef.current = onClose
  }, [onClose])

  useEffect(() => {
    if (!open) return undefined

    const node = ref.current
    const opener = document.activeElement

    const focusables = () =>
      Array.from(node?.querySelectorAll(FOCUSABLE) ?? []).filter(
        (element) => element.offsetParent !== null,
      )

    const initial = node?.querySelector('[data-autofocus]') ?? focusables()[0]
    if (initial) initial.focus()
    else node?.focus()

    function onKeyDown(event) {
      if (event.key === 'Escape') {
        event.preventDefault()
        closeRef.current?.()
        return
      }
      if (event.key !== 'Tab') return

      const items = focusables()
      if (items.length === 0) return

      const first = items[0]
      const last = items[items.length - 1]
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault()
        last.focus()
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault()
        first.focus()
      }
    }

    document.addEventListener('keydown', onKeyDown)
    return () => {
      document.removeEventListener('keydown', onKeyDown)
      if (opener instanceof HTMLElement && opener.isConnected) opener.focus()
    }
  }, [open])

  return ref
}
