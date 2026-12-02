import { afterEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import BoardSettingsModal from './BoardSettingsModal.jsx'

const board = {
  id: 1,
  title: 'Roadmap',
  description: 'Q1',
  members: [
    { board_id: 1, user_id: 1, role: 'admin', user: { id: 1, name: 'Alice', email: 'a@x.test' } },
    { board_id: 1, user_id: 2, role: 'member', user: { id: 2, name: 'Bob', email: 'b@x.test' } },
  ],
}

function setup(overrides = {}) {
  const props = {
    open: true,
    board,
    currentUserId: 1,
    onClose: vi.fn(),
    onSave: vi.fn().mockResolvedValue(undefined),
    onUpdateRole: vi.fn().mockResolvedValue(undefined),
    onRemoveMember: vi.fn().mockResolvedValue(undefined),
    onLeaveBoard: vi.fn().mockResolvedValue(undefined),
    ...overrides,
  }
  render(<BoardSettingsModal {...props} />)
  return props
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('BoardSettingsModal member management', () => {
  it('lets an admin change another member role', () => {
    const props = setup()
    const select = screen.getByLabelText('Role for Bob')
    fireEvent.change(select, { target: { value: 'admin' } })
    expect(props.onUpdateRole).toHaveBeenCalledWith(2, 'admin')
  })

  it('hides role controls from non-admins', () => {
    setup({ currentUserId: 2 })
    expect(screen.queryByLabelText('Role for Alice')).toBeNull()
    expect(screen.getByText(/Only board admins can rename the board/)).toBeTruthy()
  })

  it('removes a member only after confirmation', () => {
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
    const props = setup()

    fireEvent.click(screen.getByLabelText('Remove Bob from this board'))
    expect(confirm).toHaveBeenCalled()
    expect(props.onRemoveMember).not.toHaveBeenCalled()

    confirm.mockReturnValue(true)
    fireEvent.click(screen.getByLabelText('Remove Bob from this board'))
    expect(props.onRemoveMember).toHaveBeenCalledWith(2)
  })

  it('lets the current user leave the board', () => {
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    const props = setup()

    fireEvent.click(screen.getByRole('button', { name: /Leave board/i }))
    expect(props.onLeaveBoard).toHaveBeenCalled()
  })
})
