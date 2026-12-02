import { lazy, Suspense } from 'react'
import { BrowserRouter, Navigate, Outlet, Route, Routes } from 'react-router-dom'
import { AuthProvider, useAuth } from './context/AuthContext.jsx'
import ErrorBoundary from './components/ErrorBoundary.jsx'

// Route-level code splitting: the board (dnd-kit + socket code) is by far the
// heaviest screen, so it must not be part of the first paint.
const Login = lazy(() => import('./pages/Login.jsx'))
const Register = lazy(() => import('./pages/Register.jsx'))
const Dashboard = lazy(() => import('./pages/Dashboard.jsx'))
const BoardView = lazy(() => import('./pages/BoardView.jsx'))

function Splash() {
  return (
    <div className="flex h-full items-center justify-center text-sm text-muted">Loading…</div>
  )
}

function ProtectedRoute() {
  const { user, ready } = useAuth()
  if (!ready) return <Splash />
  return user ? <Outlet /> : <Navigate to="/login" replace />
}

function GuestRoute() {
  const { user, ready } = useAuth()
  if (!ready) return <Splash />
  return user ? <Navigate to="/" replace /> : <Outlet />
}

export default function App() {
  return (
    <BrowserRouter>
      <AuthProvider>
        <ErrorBoundary>
          <Suspense fallback={<Splash />}>
            <Routes>
              <Route element={<GuestRoute />}>
                <Route path="/login" element={<Login />} />
                <Route path="/register" element={<Register />} />
              </Route>
              <Route element={<ProtectedRoute />}>
                <Route path="/" element={<Dashboard />} />
                <Route path="/boards/:boardId" element={<BoardView />} />
              </Route>
              <Route path="*" element={<Navigate to="/" replace />} />
            </Routes>
          </Suspense>
        </ErrorBoundary>
      </AuthProvider>
    </BrowserRouter>
  )
}
