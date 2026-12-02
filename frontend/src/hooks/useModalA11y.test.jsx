import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import useModalA11y from './useModalA11y.js'

function Dialog({ open, onClose }) {
  const ref = useModalA11y(open, onClose)
  if (!open) return null
  return (
    <div ref={ref} role="dialog" aria-modal="true" aria-label="Example dialog" tabIndex={-1}>
      <button type="button" data-autofocus>
        First
      </button>
      <button type="button">Last</button>
    </div>
  )
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

// jsdom never computes layout, so offsetParent is null for every element and
// the hook would consider the dialog empty. Pretend every attached element is
// visible.
beforeAll(() => {
  Object.defineProperty(HTMLElement.prototype, 'offsetParent', {
    configurable: true,
    get() {
      return this.isConnected ? document.body : null
    },
  })
})

describe('useModalA11y', () => {
  it('focuses the autofocus target when it opens', () => {
    render(<Dialog open onClose={vi.fn()} />)
    expect(document.activeElement.textContent).toBe('First')
  })

  it('cycles Tab inside the dialog and wraps with Shift+Tab', () => {
    render(<Dialog open onClose={vi.fn()} />)

    const first = screen.getByText('First')
    const last = screen.getByText('Last')

    last.focus()
    fireEvent.keyDown(document, { key: 'Tab' })
    expect(document.activeElement).toBe(first)

    fireEvent.keyDown(document, { key: 'Tab', shiftKey: true })
    expect(document.activeElement).toBe(last)
  })

  it('closes on Escape', () => {
    const onClose = vi.fn()
    render(<Dialog open onClose={onClose} />)

    fireEvent.keyDown(document, { key: 'Escape' })
    expect(onClose).toHaveBeenCalledTimes(1)
  })

  it('returns focus to the element that opened it', () => {
    const opener = document.createElement('button')
    opener.textContent = 'Open'
    document.body.appendChild(opener)
    opener.focus()

    const { rerender } = render(<Dialog open onClose={vi.fn()} />)
    expect(document.activeElement).not.toBe(opener)

    rerender(<Dialog open={false} onClose={vi.fn()} />)
    expect(document.activeElement).toBe(opener)
    opener.remove()
  })
})
