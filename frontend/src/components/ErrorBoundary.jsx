import { Component } from 'react'

/**
 * Catches render-time errors so one broken screen cannot white-out the app.
 * The error is logged with its component stack; the user gets a way out.
 */
export default class ErrorBoundary extends Component {
  state = { error: null }

  static getDerivedStateFromError(error) {
    return { error }
  }

  componentDidCatch(error, info) {
    console.error('Unhandled UI error', error, info?.componentStack)
  }

  render() {
    const { error } = this.state
    if (!error) return this.props.children

    return (
      <div className="flex min-h-screen flex-col items-center justify-center gap-4 px-6 text-center">
        <div className="max-w-md space-y-2">
          <h1 className="text-lg font-semibold text-slate-100">Something went wrong</h1>
          <p className="text-sm text-muted">
            The screen crashed unexpectedly. Reloading usually fixes it; the board data is safe on the server.
          </p>
          <p className="break-words rounded-lg border border-edge/70 bg-panel/60 p-2 font-mono text-[11px] text-rose-300">
            {String(error?.message ?? error)}
          </p>
        </div>
        <div className="flex gap-2">
          <button
            type="button"
            onClick={() => window.location.reload()}
            className="rounded-lg bg-brand px-3 py-1.5 text-xs font-medium text-white hover:bg-brand/90"
          >
            Reload
          </button>
          <a
            href="/"
            className="rounded-lg border border-edge px-3 py-1.5 text-xs text-slate-300 hover:bg-white/5"
          >
            Back to boards
          </a>
        </div>
      </div>
    )
  }
}
