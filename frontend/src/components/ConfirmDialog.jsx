import { Loader2, TriangleAlert, X } from 'lucide-react'
import useModalA11y from '../hooks/useModalA11y.js'

// Destructive confirmation in the app's own skin. Cancel takes focus by
// default so a stray Enter never deletes anything.
export default function ConfirmDialog({
  open,
  title,
  description,
  detail,
  confirmLabel = 'Delete',
  cancelLabel = 'Cancel',
  busy = false,
  onConfirm,
  onClose,
}) {
  const dialogRef = useModalA11y(open, () => {
    if (!busy) onClose?.()
  })

  if (!open) return null

  return (
    <div className="fixed inset-0 z-[60] flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm">
      <div className="absolute inset-0" onClick={() => !busy && onClose?.()} aria-hidden="true" />
      <section
        ref={dialogRef}
        role="alertdialog"
        aria-modal="true"
        aria-labelledby="confirm-dialog-title"
        aria-describedby="confirm-dialog-description"
        tabIndex={-1}
        className="relative z-10 w-full max-w-sm rounded-2xl border border-edge/80 bg-panel shadow-2xl shadow-black/60"
      >
        <header className="flex items-start gap-3 px-5 pt-4">
          <span className="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-rose-500/30 bg-rose-500/10 text-rose-300">
            <TriangleAlert className="h-4 w-4" />
          </span>
          <div className="min-w-0 flex-1">
            <h2 id="confirm-dialog-title" className="text-sm font-semibold text-slate-100">
              {title}
            </h2>
            <p id="confirm-dialog-description" className="mt-1 text-[13px] leading-relaxed text-slate-300">
              {description}
            </p>
            {detail && (
              <p className="mt-2 rounded-lg border border-edge bg-ink/60 px-2.5 py-1.5 text-[11px] text-slate-300">
                {detail}
              </p>
            )}
          </div>
          <button
            type="button"
            onClick={onClose}
            disabled={busy}
            aria-label="Close confirmation"
            className="rounded-md p-1 text-slate-500 transition hover:bg-white/5 hover:text-slate-200 disabled:opacity-50"
          >
            <X className="h-4 w-4" />
          </button>
        </header>

        <footer className="mt-4 flex justify-end gap-2 border-t border-edge/60 px-5 py-3.5">
          <button
            type="button"
            data-autofocus
            onClick={onClose}
            disabled={busy}
            className="rounded-lg border border-edge/80 px-3 py-1.5 text-xs font-medium text-slate-300 transition hover:bg-white/5 hover:text-foreground disabled:opacity-50"
          >
            {cancelLabel}
          </button>
          <button
            type="button"
            onClick={onConfirm}
            disabled={busy}
            className="flex items-center gap-1.5 rounded-lg bg-rose-600 px-3.5 py-1.5 text-xs font-semibold text-white transition hover:bg-rose-500 disabled:opacity-60"
          >
            {busy && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
            {busy ? 'Deleting…' : confirmLabel}
          </button>
        </footer>
      </section>
    </div>
  )
}
