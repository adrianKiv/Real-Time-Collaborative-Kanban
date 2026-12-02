import { useEffect, useState } from 'react'
import { Loader2, LogOut, UserMinus, X } from 'lucide-react'
import { errorMessage } from '../api/axios.js'
import useModalA11y from '../hooks/useModalA11y.js'
import { Avatar } from './TaskCard.jsx'

export default function BoardSettingsModal({
  open,
  board,
  currentUserId,
  onClose,
  onSave,
  onUpdateRole,
  onRemoveMember,
  onLeaveBoard,
}) {
  const [title, setTitle] = useState('')
  const [description, setDescription] = useState('')
  const [error, setError] = useState('')
  const [memberError, setMemberError] = useState('')
  const [busy, setBusy] = useState(false)
  const [pendingUserId, setPendingUserId] = useState(null)
  const dialogRef = useModalA11y(open, onClose)

  useEffect(() => {
    if (!open) return
    setTitle(board?.title ?? '')
    setDescription(board?.description ?? '')
    setError('')
    setMemberError('')
    setBusy(false)
    setPendingUserId(null)
  }, [open, board?.id])

  if (!open) return null

  const members = board?.members ?? []
  const isAdmin = members.some(
    (member) => member.user_id === currentUserId && member.role === 'admin',
  )

  async function handleSubmit(event) {
    event.preventDefault()
    if (!title.trim()) {
      setError('A board title is required')
      return
    }

    setBusy(true)
    setError('')
    try {
      await onSave({ title: title.trim(), description: description.trim() })
      onClose()
    } catch (err) {
      setError(errorMessage(err, 'Unable to update the board'))
    } finally {
      setBusy(false)
    }
  }

  async function changeRole(member, role) {
    if (role === member.role) return
    setPendingUserId(member.user_id)
    setMemberError('')
    try {
      await onUpdateRole(member.user_id, role)
    } catch (err) {
      setMemberError(errorMessage(err, 'Unable to change that role'))
    } finally {
      setPendingUserId(null)
    }
  }

  async function removeMember(member) {
    const name = member.user?.name ?? `user #${member.user_id}`
    if (!window.confirm(`Remove ${name} from this board?`)) return

    setPendingUserId(member.user_id)
    setMemberError('')
    try {
      await onRemoveMember(member.user_id)
    } catch (err) {
      setMemberError(errorMessage(err, 'Unable to remove that member'))
    } finally {
      setPendingUserId(null)
    }
  }

  async function leaveBoard() {
    if (!window.confirm('Leave this board? You will lose access until invited again.')) return

    setPendingUserId(currentUserId)
    setMemberError('')
    try {
      await onLeaveBoard()
    } catch (err) {
      setMemberError(errorMessage(err, 'Unable to leave the board'))
      setPendingUserId(null)
    }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm">
      <div className="absolute inset-0" onClick={onClose} aria-hidden="true" />
      <section
        ref={dialogRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby="board-settings-title"
        tabIndex={-1}
        className="relative z-10 max-h-[90vh] w-full max-w-lg overflow-y-auto rounded-2xl border border-edge/80 bg-panel shadow-2xl shadow-black/60"
      >
        <header className="flex items-center justify-between border-b border-edge/60 px-5 py-4">
          <h2 id="board-settings-title" className="text-sm font-semibold text-slate-100">
            {isAdmin ? 'Board settings' : 'Board members'}
          </h2>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close board settings"
            className="rounded-md p-1 text-slate-500 transition hover:bg-white/5 hover:text-slate-200"
          >
            <X className="h-4 w-4" />
          </button>
        </header>

        <div className="space-y-5 px-5 py-4">
          {isAdmin ? (
            <form onSubmit={handleSubmit} className="space-y-4">
              {error && (
                <p className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-300">
                  {error}
                </p>
              )}
              <label className="block text-sm">
                <span className="mb-1.5 block text-xs font-medium uppercase tracking-wide text-muted">
                  Title
                </span>
                <input
                  data-autofocus
                  required
                  maxLength={160}
                  value={title}
                  onChange={(event) => setTitle(event.target.value)}
                  className="w-full rounded-lg border border-edge bg-ink/60 px-3 py-2 text-sm outline-none focus:border-brand focus:ring-2 focus:ring-brand/30"
                />
              </label>
              <label className="block text-sm">
                <span className="mb-1.5 block text-xs font-medium uppercase tracking-wide text-muted">
                  Description
                </span>
                <textarea
                  rows={3}
                  maxLength={2000}
                  value={description}
                  onChange={(event) => setDescription(event.target.value)}
                  className="w-full resize-y rounded-lg border border-edge bg-ink/60 px-3 py-2 text-sm outline-none focus:border-brand focus:ring-2 focus:ring-brand/30"
                />
              </label>
              <button
                type="submit"
                disabled={busy || !title.trim()}
                className="flex items-center gap-1.5 rounded-lg bg-brand px-3.5 py-1.5 text-xs font-semibold text-ink transition hover:bg-brand-soft disabled:opacity-60"
              >
                {busy && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
                Save changes
              </button>
            </form>
          ) : (
            <p className="text-xs leading-relaxed text-muted">
              Only board admins can rename the board. You can still see who has access.
            </p>
          )}

          <div>
            <div className="mb-2 flex items-center justify-between">
              <h3 className="text-xs font-medium uppercase tracking-wide text-muted">
                Members ({members.length})
              </h3>
              {isAdmin && (
                <span className="text-[10px] text-slate-500">Admins can change roles</span>
              )}
            </div>

            {memberError && (
              <p className="mb-2 rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-300">
                {memberError}
              </p>
            )}

            <ul className="divide-y divide-edge/50 rounded-xl border border-edge/60">
              {members.map((member) => {
                const isSelf = member.user_id === currentUserId
                const name = member.user?.name ?? `User #${member.user_id}`
                const pending = pendingUserId === member.user_id

                return (
                  <li key={member.user_id} className="flex items-center gap-3 px-3 py-2">
                    <Avatar user={member.user} size="md" />
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-sm text-slate-200">
                        {name}
                        {isSelf && <span className="ml-1.5 text-[10px] text-muted">(you)</span>}
                      </p>
                      {member.user?.email && (
                        <p className="truncate text-[11px] text-muted">{member.user.email}</p>
                      )}
                    </div>

                    {isAdmin && !isSelf ? (
                      <select
                        value={member.role}
                        disabled={pending}
                        aria-label={`Role for ${name}`}
                        onChange={(event) => changeRole(member, event.target.value)}
                        className="rounded-lg border border-edge bg-ink/60 px-2 py-1 text-[11px] capitalize text-slate-200 outline-none focus:border-brand focus:ring-2 focus:ring-brand/30 disabled:opacity-50"
                      >
                        <option value="member">member</option>
                        <option value="admin">admin</option>
                      </select>
                    ) : (
                      <span className="rounded-full bg-white/5 px-2 py-0.5 text-[10px] font-medium capitalize text-slate-300">
                        {member.role}
                      </span>
                    )}

                    {isAdmin && !isSelf && (
                      <button
                        type="button"
                        onClick={() => removeMember(member)}
                        disabled={pending}
                        aria-label={`Remove ${name} from this board`}
                        title="Remove member"
                        className="rounded-md p-1 text-slate-500 transition hover:bg-rose-500/10 hover:text-rose-300 disabled:opacity-50"
                      >
                        {pending ? (
                          <Loader2 className="h-3.5 w-3.5 animate-spin" />
                        ) : (
                          <UserMinus className="h-3.5 w-3.5" />
                        )}
                      </button>
                    )}
                  </li>
                )
              })}
            </ul>
          </div>

          <footer className="flex items-center justify-between gap-2 border-t border-edge/60 pt-4">
            <button
              type="button"
              onClick={leaveBoard}
              disabled={pendingUserId === currentUserId}
              className="flex items-center gap-1.5 rounded-lg border border-edge px-3 py-1.5 text-xs font-medium text-slate-300 transition hover:border-rose-500/40 hover:text-rose-300 disabled:opacity-50"
            >
              <LogOut className="h-3.5 w-3.5" /> Leave board
            </button>
            <button
              type="button"
              onClick={onClose}
              className="rounded-lg px-3 py-1.5 text-xs font-medium text-slate-400 transition hover:bg-white/5 hover:text-slate-200"
            >
              Done
            </button>
          </footer>
        </div>
      </section>
    </div>
  )
}
