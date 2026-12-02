import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import ConfirmDialog from './ConfirmDialog.jsx'

function setup(overrides = {}) {
  const props = {
    open: true,
    title: 'Delete “Done”?',
    description: 'The column is removed for everyone.',
    detail: '3 tasks will be deleted too. This cannot be undone.',
    confirmLabel: 'Delete column',
    onConfirm: vi.fn(),
    onClose: vi.fn(),
    ...overrides,
  }
  render(<ConfirmDialog {...props} />)
  return props
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('ConfirmDialog', () => {
  it('renders the message as an alert dialog', () => {
    setup()
    const dialog = screen.getByRole('alertdialog')
    expect(dialog.getAttribute('aria-modal')).toBe('true')
    expect(screen.getByText('Delete “Done”?')).toBeTruthy()
    expect(screen.getByText('3 tasks will be deleted too. This cannot be undone.')).toBeTruthy()
  })

  it('only fires onConfirm from the destructive button', () => {
    const props = setup()
    fireEvent.click(screen.getByRole('button', { name: 'Delete column' }))
    expect(props.onConfirm).toHaveBeenCalledTimes(1)
    expect(props.onClose).not.toHaveBeenCalled()
  })

  it('closes without deleting on Cancel and Escape', () => {
    const props = setup()
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(props.onClose).toHaveBeenCalledTimes(1)
    expect(props.onConfirm).not.toHaveBeenCalled()

    fireEvent.keyDown(document, { key: 'Escape' })
    expect(props.onClose).toHaveBeenCalledTimes(2)
    expect(props.onConfirm).not.toHaveBeenCalled()
  })

  it('blocks every exit while busy', () => {
    const props = setup({ busy: true })
    expect(screen.getByText('Deleting…')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    fireEvent.keyDown(document, { key: 'Escape' })
    expect(props.onClose).not.toHaveBeenCalled()
  })

  it('renders nothing when closed', () => {
    setup({ open: false })
    expect(screen.queryByRole('alertdialog')).toBeNull()
  })
})
