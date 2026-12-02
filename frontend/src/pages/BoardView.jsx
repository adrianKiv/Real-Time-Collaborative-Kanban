import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import {
  DndContext,
  DragOverlay,
  KeyboardSensor,
  PointerSensor,
  closestCorners,
  useSensor,
  useSensors,
} from '@dnd-kit/core'
import {
  arrayMove,
  horizontalListSortingStrategy,
  sortableKeyboardCoordinates,
  SortableContext,
} from '@dnd-kit/sortable'
import { ArrowLeft, GripVertical, History, Loader2, Pencil, Plus, Search, Trash2, UserPlus, Users, X } from 'lucide-react'
import api, { errorMessage } from '../api/axios.js'
import { useAuth } from '../context/AuthContext.jsx'
import BoardSettingsModal from '../components/BoardSettingsModal.jsx'
import KanbanColumn, {
  columnSortableId,
  isColumnDropId,
  isColumnSortableId,
} from '../components/KanbanColumn.jsx'
import TaskCard, { Avatar } from '../components/TaskCard.jsx'
import TaskModal from '../components/TaskModal.jsx'
import InviteMemberModal from '../components/InviteMemberModal.jsx'
import ConfirmDialog from '../components/ConfirmDialog.jsx'
import { positionBetween } from '../utils/helpers.js'
import { byPosition, normalizeColumns, planTaskMove, replaceTask, whereToInsert } from '../utils/board.js'
import useBoardWebSocket from '../hooks/useBoardWebSocket.js'

function boardCollisionDetection(args) {
  if (args.active.data.current?.type === 'column') {
    const columnContainers = args.droppableContainers.filter((container) =>
      isColumnSortableId(container.id),
    )
    return closestCorners({ ...args, droppableContainers: columnContainers })
  }
  return closestCorners(args)
}

const ACTIVITY_TEXT = {
  'task.created': 'created a task',
  'task.updated': 'updated a task',
  'task.moved': 'moved a task',
  'task.deleted': 'deleted a task',
  'column.created': 'added a column',
  'column.updated': 'renamed a column',
  'column.moved': 'reordered columns',
  'column.deleted': 'deleted a column',
  'member.added': 'invited a member',
  'member.role_changed': 'changed a role',
  'member.removed': 'removed a member',
  'member.left': 'left the board',
  'board.updated': 'updated the board',
}

function activityText(activity) {
  return ACTIVITY_TEXT[activity.action] ?? activity.action
}

function timeAgo(iso) {
  if (!iso) return ''
  const then = new Date(iso).getTime()
  if (Number.isNaN(then)) return ''
  const seconds = Math.round((Date.now() - then) / 1000)
  if (seconds < 45) return 'just now'
  if (seconds < 3600) return `${Math.round(seconds / 60)}m ago`
  if (seconds < 86400) return `${Math.round(seconds / 3600)}h ago`
  return new Date(then).toLocaleDateString()
}

export default function BoardView() {
  const { boardId } = useParams()
  const navigate = useNavigate()
  const { user } = useAuth()

  const [board, setBoard] = useState(null)
  const [columns, setColumns] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [banner, setBanner] = useState('')
  const [realtimeDown, setRealtimeDown] = useState(false)
  const [onlineIds, setOnlineIds] = useState([])
  const [query, setQuery] = useState('')
  const [activities, setActivities] = useState([])
  const [activityOpen, setActivityOpen] = useState(false)
  const [activeId, setActiveId] = useState(null)
  const [activeColumnId, setActiveColumnId] = useState(null)
  const [inviteOpen, setInviteOpen] = useState(false)
  const [boardSettingsOpen, setBoardSettingsOpen] = useState(false)
  const [deletingBoard, setDeletingBoard] = useState(false)
  const [pendingDelete, setPendingDelete] = useState(null)
  const [deleteBusy, setDeleteBusy] = useState(false)
  const [taskModal, setTaskModal] = useState({ open: false, task: null, columnId: null, columnTitle: '' })
  const [newColumn, setNewColumn] = useState({ open: false, title: '', busy: false })
  const previouslyConnected = useRef(false)
  const boardScrollerRef = useRef(null)
  const boardContentRef = useRef(null)
  const bottomScrollerRef = useRef(null)
  const [scrollMetrics, setScrollMetrics] = useState({ content: 0, viewport: 0 })

  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  )

  const loadBoard = useCallback(async () => {
    try {
      const { data } = await api.get(`/boards/${boardId}`)
      const next = data.data.board
      setBoard(next)
      setColumns(normalizeColumns(next.columns))
      setError('')
    } catch (err) {
      setError(errorMessage(err, 'Unable to load this board'))
    } finally {
      setLoading(false)
    }
  }, [boardId])

  useEffect(() => {
    setLoading(true)
    loadBoard()
  }, [loadBoard])

  const handleBoardEvent = useCallback(({ event, payload }) => {
    if (!payload) return

    switch (event) {
      case 'BOARD_UPDATED':
        setBoard((previous) =>
          previous ? { ...previous, title: payload.title, description: payload.description } : previous,
        )
        break
      case 'BOARD_DELETED':
        navigate('/', { replace: true })
        break
      case 'TASK_CREATED':
      case 'TASK_UPDATED':
      case 'TASK_MOVED':
        setColumns((previous) => replaceTask(previous, payload))
        break
      case 'TASK_DELETED':
        setColumns((previous) =>
          previous.map((column) => ({
            ...column,
            tasks: column.tasks.filter((task) => task.id !== payload.id),
          })),
        )
        break
      case 'COLUMN_CREATED':
        setColumns((previous) => {
          const existing = previous.find((column) => column.id === payload.id)
          const column = {
            ...payload,
            tasks: existing?.tasks ?? payload.tasks ?? [],
          }
          return normalizeColumns([...previous.filter((item) => item.id !== payload.id), column])
        })
        break
      case 'COLUMN_UPDATED':
      case 'COLUMN_MOVED':
        setColumns((previous) =>
          normalizeColumns(
            previous.map((column) =>
              column.id === payload.id ? { ...column, ...payload, tasks: column.tasks } : column,
            ),
          ),
        )
        break
      case 'COLUMN_DELETED':
        setColumns((previous) => previous.filter((column) => column.id !== payload.id))
        break
      case 'MEMBER_ADDED':
        setBoard((previous) => {
          if (!previous) return previous
          const members = previous.members ?? []
          return {
            ...previous,
            members: [
              ...members.filter((member) => member.user_id !== payload.user_id),
              payload,
            ],
          }
        })
        break
      case 'MEMBER_UPDATED':
        setBoard((previous) =>
          previous
            ? {
                ...previous,
                members: (previous.members ?? []).map((member) =>
                  member.user_id === payload.user_id ? payload : member,
                ),
              }
            : previous,
        )
        break
      case 'MEMBER_REMOVED':
        if (user && payload.user_id === user.id) {
          navigate('/', { replace: true })
          break
        }
        setBoard((previous) =>
          previous
            ? {
                ...previous,
                members: (previous.members ?? []).filter(
                  (member) => member.user_id !== payload.user_id,
                ),
              }
            : previous,
        )
        break
      case 'PRESENCE':
        setOnlineIds(Array.isArray(payload.user_ids) ? payload.user_ids : [])
        break
      case 'ACTIVITY_CREATED':
        setActivities((previous) => [payload, ...previous].slice(0, 50))
        break
      default:
        break
    }
  }, [navigate, user])

  const activeBoardId =
    !loading && board && String(board.id) === String(boardId) ? boardId : null
  const { isLive } = useBoardWebSocket(activeBoardId, handleBoardEvent)

  useEffect(() => {
    if (!isLive) return
    if (previouslyConnected.current) loadBoard()
    previouslyConnected.current = true
  }, [isLive, loadBoard])

  // Warn only after the socket has been down a few seconds, so an ordinary
  // reconnect does not flash a banner.
  useEffect(() => {
    if (isLive) {
      setRealtimeDown(false)
      return undefined
    }
    const timer = setTimeout(() => setRealtimeDown(true), 3000)
    return () => clearTimeout(timer)
  }, [isLive])

  useEffect(() => {
    if (!isLive) setOnlineIds([])
  }, [isLive])

  // Activity trail: one fetch on entry, then appended live from ACTIVITY_CREATED.
  useEffect(() => {
    let cancelled = false
    api
      .get(`/boards/${boardId}/activities`, { params: { limit: 50 } })
      .then(({ data }) => {
        if (!cancelled) setActivities(data.data.activities ?? [])
      })
      .catch(() => {
        if (!cancelled) setActivities([])
      })
    return () => {
      cancelled = true
    }
  }, [boardId])

  // A move failure reverts the optimistic card and shows a short-lived banner.
  useEffect(() => {
    if (!banner) return
    const timer = setTimeout(() => setBanner(''), 5000)
    return () => clearTimeout(timer)
  }, [banner])

  useEffect(() => {
    const viewport = boardScrollerRef.current
    const content = boardContentRef.current
    if (!viewport || !content) return undefined

    const updateScrollMetrics = () => {
      const next = { content: viewport.scrollWidth, viewport: viewport.clientWidth }
      setScrollMetrics((previous) =>
        previous.content === next.content && previous.viewport === next.viewport ? previous : next,
      )
    }

    const observer = new ResizeObserver(updateScrollMetrics)
    observer.observe(viewport)
    observer.observe(content)
    window.addEventListener('resize', updateScrollMetrics)
    updateScrollMetrics()
    return () => {
      observer.disconnect()
      window.removeEventListener('resize', updateScrollMetrics)
    }
  }, [columns.length, newColumn.open])

  function syncBottomScroll() {
    if (boardScrollerRef.current && bottomScrollerRef.current) {
      boardScrollerRef.current.scrollLeft = bottomScrollerRef.current.scrollLeft
    }
  }

  function syncBoardScroll() {
    if (boardScrollerRef.current && bottomScrollerRef.current) {
      bottomScrollerRef.current.scrollLeft = boardScrollerRef.current.scrollLeft
    }
  }

  const activeTask = useMemo(() => {
    if (activeId == null) return null
    for (const column of columns) {
      const found = column.tasks.find((task) => task.id === activeId)
      if (found) return found
    }
    return null
  }, [activeId, columns])
  const activeColumn = useMemo(
    () => columns.find((column) => column.id === activeColumnId) ?? null,
    [activeColumnId, columns],
  )

  const isAdmin = board?.members?.some(
    (member) => member.user_id === user?.id && member.role === 'admin',
  )

  // ---- drag & drop -------------------------------------------------------

  async function handleColumnDragEnd({ active, over }) {
    setActiveColumnId(null)
    if (!over || active.id === over.id) return

    const sourceId = Number(active.data.current?.columnId)
    const targetId = Number(over.data.current?.columnId ?? String(over.id).replace('column-', ''))
    const fromIndex = columns.findIndex((column) => column.id === sourceId)
    const toIndex = columns.findIndex((column) => column.id === targetId)
    if (fromIndex < 0 || toIndex < 0 || fromIndex === toIndex) return

    const snapshot = columns
    const reordered = arrayMove(columns, fromIndex, toIndex)
    const moved = reordered[toIndex]
    const newPosition = positionBetween(
      toIndex > 0 ? reordered[toIndex - 1].position : null,
      toIndex < reordered.length - 1 ? reordered[toIndex + 1].position : null,
    )
    setColumns(
      normalizeColumns(
        reordered.map((column) =>
          column.id === moved.id ? { ...column, position: newPosition } : column,
        ),
      ),
    )

    try {
      const { data } = await api.patch(`/columns/${moved.id}/move`, {
        new_position: newPosition,
      })
      const saved = data.data.column
      setColumns((previous) =>
        normalizeColumns(
          previous.map((column) =>
            column.id === saved.id ? { ...column, ...saved, tasks: column.tasks } : column,
          ),
        ),
      )
    } catch (err) {
      setColumns(snapshot)
      setBanner(errorMessage(err, 'Could not move the column — change reverted'))
    }
  }

  async function handleDragEnd({ active, over }) {
    if (active.data.current?.type === 'column') {
      await handleColumnDragEnd({ active, over })
      return
    }
    setActiveId(null)
    if (!over || active.id === over.id) return

    const taskId = Number(active.id)
    if (!columns.some((column) => column.tasks.some((task) => task.id === taskId))) return

    let targetId
    const overIsColumn =
      isColumnDropId(over.id) ||
      isColumnSortableId(over.id) ||
      over.data.current?.type === 'column'
    if (overIsColumn) {
      targetId = Number(
        over.data.current?.columnId ??
          (isColumnDropId(over.id) ? over.id.slice(4) : String(over.id).replace('column-', '')),
      )
    } else {
      const overColumn = columns.find((column) =>
        column.tasks.some((item) => item.id === Number(over.id)),
      )
      if (!overColumn) return
      targetId = overColumn.id
    }
    const target = columns.find((column) => column.id === targetId)
    if (!target) return

    // Slot the card is dropped into: end of the column, or before the card it
    // hovered. Same-column downward drags land after the hovered card.
    const insertAt = overIsColumn
      ? target.tasks.filter((item) => item.id !== taskId).length
      : whereToInsert(target.tasks, taskId, over.id)

    const plan = planTaskMove(columns, taskId, target.id, insertAt)
    if (!plan) return

    const snapshot = columns
    setColumns(plan.columns)

    try {
      const { data } = await api.patch(`/tasks/${taskId}/move`, {
        to_column_id: target.id,
        new_position: plan.newPosition,
      })
      setColumns((prev) => replaceTask(prev, data.data.task))
    } catch (err) {
      setColumns(snapshot)
      setBanner(errorMessage(err, 'Could not move the task — change reverted'))
    }
  }

  // ---- task & column mutations ------------------------------------------

  async function saveTask(payload, task) {
    if (task) {
      // Paint the edit immediately; roll back to the previous columns on failure.
      const snapshot = columns
      setColumns((prev) => replaceTask(prev, { ...task, ...payload }))
      try {
        const { data } = await api.put(`/tasks/${task.id}`, payload)
        setColumns((prev) => replaceTask(prev, data.data.task))
      } catch (err) {
        setColumns(snapshot)
        setBanner(errorMessage(err, 'Could not save the task — change reverted'))
        throw err
      }
      return
    }
    const { data } = await api.post(`/columns/${taskModal.columnId}/tasks`, payload)
    const saved = data.data.task
    setColumns((prev) => replaceTask(prev, saved))
  }

  async function deleteTask(task) {
    await api.delete(`/tasks/${task.id}`)
    setColumns((prev) =>
      prev.map((column) => ({
        ...column,
        tasks: column.tasks.filter((item) => item.id !== task.id),
      })),
    )
  }

  async function createColumn(event) {
    event.preventDefault()
    const title = newColumn.title.trim()
    if (!title) return
    setNewColumn((prev) => ({ ...prev, busy: true }))
    try {
      const { data } = await api.post(`/boards/${boardId}/columns`, { title })
      const created = data.data.column
      setColumns((prev) =>
        normalizeColumns([
          ...prev.filter((column) => column.id !== created.id),
          { ...created, tasks: created.tasks ?? [] },
        ]),
      )
      setNewColumn({ open: false, title: '', busy: false })
    } catch (err) {
      setBanner(errorMessage(err, 'Unable to add the column'))
      setNewColumn((prev) => ({ ...prev, busy: false }))
    }
  }

  async function updateColumn(column, title) {
    const { data } = await api.put(`/columns/${column.id}`, { title })
    const saved = data.data.column
    setColumns((previous) =>
      previous.map((item) =>
        item.id === saved.id ? { ...item, ...saved, tasks: item.tasks } : item,
      ),
    )
  }

  function deleteColumn(column) {
    const count = column.tasks?.length ?? 0
    setPendingDelete({
      kind: 'column',
      column,
      title: `Delete “${column.title}”?`,
      description:
        'The column is removed from this board for everyone, along with every task inside it.',
      detail:
        count === 0
          ? 'This column has no tasks.'
          : `${count} task${count === 1 ? '' : 's'} will be deleted too. This cannot be undone.`,
      confirmLabel: 'Delete column',
    })
  }

  async function deleteBoard() {
    // Read the live column state, not board.columns: deleting a column only
    // updates the columns array, so board.columns can lag behind by one.
    const tasks = columns.reduce((total, column) => total + (column.tasks?.length ?? 0), 0)
    setPendingDelete({
      kind: 'board',
      title: `Delete “${board.title}”?`,
      description:
        'Everyone on the board loses access, and all columns, tasks and activity history go with it.',
      detail: `${columns.length} column${columns.length === 1 ? '' : 's'} and ${tasks} task${
        tasks === 1 ? '' : 's'
      } will be deleted. This cannot be undone.`,
      confirmLabel: 'Delete board',
    })
  }

  async function confirmDelete() {
    if (!pendingDelete) return
    setDeleteBusy(true)

    try {
      if (pendingDelete.kind === 'column') {
        await api.delete(`/columns/${pendingDelete.column.id}`)
        setColumns((previous) => previous.filter((item) => item.id !== pendingDelete.column.id))
        setPendingDelete(null)
        setDeleteBusy(false)
        return
      }

      setDeletingBoard(true)
      await api.delete(`/boards/${boardId}`)
      navigate('/', { replace: true })
    } catch (err) {
      setBanner(
        errorMessage(
          err,
          pendingDelete.kind === 'column'
            ? 'Unable to delete the column'
            : 'Unable to delete the board',
        ),
      )
      setDeletingBoard(false)
      setPendingDelete(null)
      setDeleteBusy(false)
    }
  }

  async function saveBoard(payload) {
    const { data } = await api.put(`/boards/${boardId}`, payload)
    setBoard(data.data.board)
  }

  async function inviteMember(email) {
    const { data } = await api.post(`/boards/${boardId}/members`, { email })
    const member = data.data.member
    setBoard((prev) =>
      prev
        ? {
            ...prev,
            members: [
              ...(prev.members ?? []).filter((item) => item.user_id !== member.user_id),
              member,
            ],
          }
        : prev,
    )
  }

  async function updateMemberRole(userId, role) {
    const { data } = await api.put(`/boards/${boardId}/members/${userId}`, { role })
    const member = data.data.member
    setBoard((prev) =>
      prev
        ? {
            ...prev,
            members: (prev.members ?? []).map((item) =>
              item.user_id === member.user_id ? member : item,
            ),
          }
        : prev,
    )
  }

  async function removeMember(userId) {
    await api.delete(`/boards/${boardId}/members/${userId}`)
    setBoard((prev) =>
      prev
        ? { ...prev, members: (prev.members ?? []).filter((item) => item.user_id !== userId) }
        : prev,
    )
  }

  async function leaveBoard() {
    await removeMember(user.id)
    navigate('/', { replace: true })
  }

  // ---- render ------------------------------------------------------------

  if (loading) {
    return (
      <div className="flex h-full items-center justify-center gap-2 text-sm text-muted">
        <Loader2 className="h-4 w-4 animate-spin" /> Loading board…
      </div>
    )
  }

  if (error || !board) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-4 px-4 text-center">
        <p className="text-sm text-rose-300">{error || 'Board not found'}</p>
        <Link
          to="/"
          className="flex items-center gap-1.5 rounded-lg border border-edge px-3 py-1.5 text-xs text-slate-300 hover:bg-white/5"
        >
          <ArrowLeft className="h-3.5 w-3.5" /> Back to boards
        </Link>
      </div>
    )
  }

  const members = board.members ?? []
  const online = new Set(onlineIds)
  const onlineCount = members.filter((member) => online.has(member.user_id)).length

  // Search is a view filter only: the drag handlers keep using `columns`, so a
  // drop still lands relative to the full list.
  const needle = query.trim().toLowerCase()
  const matchesQuery = (task) =>
    [task.title, task.description, task.priority, task.assignee?.name].some((value) =>
      (value ?? '').toLowerCase().includes(needle),
    )
  const visibleColumns = needle
    ? columns.map((column) => ({ ...column, tasks: column.tasks.filter(matchesQuery) }))
    : columns
  const visibleTaskCount = visibleColumns.reduce((total, column) => total + column.tasks.length, 0)
  const totalTaskCount = columns.reduce((total, column) => total + column.tasks.length, 0)

  return (
    <div className="flex h-full min-h-screen flex-col">
      <header className="sticky top-0 z-20 border-b border-edge/60 bg-ink/85 backdrop-blur">
        <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-6">
          <div className="flex min-w-0 items-center gap-3">
            <Link
              to="/"
              className="rounded-lg border border-edge/70 p-1.5 text-slate-400 transition hover:bg-white/5 hover:text-slate-100"
              title="Back to boards"
            >
              <ArrowLeft className="h-4 w-4" />
            </Link>
            <div className="min-w-0">
              <h1 className="truncate text-base font-semibold tracking-tight text-slate-100">
                {board.title}
              </h1>
              {board.description && (
                <p className="truncate text-xs text-muted">{board.description}</p>
              )}
            </div>
          </div>

          <div className="flex flex-wrap items-center justify-end gap-2">
            <span
              className={`inline-flex items-center gap-1.5 rounded-full border px-2 py-1 text-[10px] font-medium ${
                isLive
                  ? 'border-emerald-500/25 bg-emerald-500/10 text-emerald-300'
                  : 'border-edge/70 bg-panel/60 text-slate-400'
              }`}
              role="status"
              aria-live="polite"
            >
              <span
                className={`h-1.5 w-1.5 rounded-full ${
                  isLive ? 'bg-emerald-400 shadow-[0_0_8px_rgba(52,211,153,0.7)]' : 'bg-slate-500'
                }`}
              />
              {isLive ? 'Live' : 'Reconnecting'}
            </span>
            <div className="flex -space-x-2">
              {members.slice(0, 5).map((member) => (
                <span
                  key={member.user_id}
                  className={`rounded-full ring-2 ${
                    online.has(member.user_id) ? 'ring-emerald-400/70' : 'ring-ink'
                  }`}
                >
                  <Avatar
                    user={member.user}
                    size="md"
                    title={`${member.user?.name ?? 'Member'} · ${member.role}${
                      online.has(member.user_id) ? ' · online' : ''
                    }`}
                  />
                </span>
              ))}
              {members.length > 5 && (
                <span className="flex h-8 w-8 items-center justify-center rounded-full bg-panel-2 text-[10px] font-semibold text-slate-300 ring-2 ring-ink">
                  +{members.length - 5}
                </span>
              )}
            </div>

            {onlineCount > 0 && (
              <span
                className="inline-flex items-center gap-1.5 rounded-full border border-emerald-500/25 bg-emerald-500/10 px-2 py-1 text-[10px] font-medium text-emerald-300"
                title={`${onlineCount} of ${members.length} members online`}
              >
                <span className="h-1.5 w-1.5 rounded-full bg-emerald-400" />
                {onlineCount} online
              </span>
            )}

            <label className="relative">
              <span className="sr-only">Search tasks</span>
              <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-500" />
              <input
                type="search"
                value={query}
                onChange={(event) => setQuery(event.target.value)}
                placeholder="Search tasks…"
                className="w-40 rounded-lg border border-edge bg-panel/70 py-1.5 pl-8 pr-2 text-xs text-slate-200 outline-none placeholder:text-slate-500 focus:border-brand focus:ring-2 focus:ring-brand/30 sm:w-52"
              />
            </label>

            <button
              type="button"
              onClick={() => setBoardSettingsOpen(true)}
              className="flex items-center gap-1.5 rounded-lg border border-edge bg-panel/70 px-3 py-1.5 text-xs font-medium text-slate-200 transition hover:border-brand/50 hover:text-foreground"
            >
              <Users className="h-3.5 w-3.5" /> Members
            </button>

            <button
              type="button"
              onClick={() => setActivityOpen(true)}
              aria-expanded={activityOpen}
              aria-controls="activity-panel"
              className="flex items-center gap-1.5 rounded-lg border border-edge bg-panel/70 px-3 py-1.5 text-xs font-medium text-slate-200 transition hover:border-brand/50 hover:text-foreground"
            >
              <History className="h-3.5 w-3.5" /> Activity
            </button>

            {isAdmin && (
              <>
                <button
                  type="button"
                  onClick={() => setBoardSettingsOpen(true)}
                  className="flex items-center gap-1.5 rounded-lg border border-edge bg-panel/70 px-3 py-1.5 text-xs font-medium text-slate-200 transition hover:border-brand/50 hover:text-foreground"
                >
                  <Pencil className="h-3.5 w-3.5" /> Edit Board
                </button>
                <button
                  type="button"
                  onClick={deleteBoard}
                  disabled={deletingBoard}
                  className="flex items-center gap-1.5 rounded-lg border border-edge bg-panel/70 px-3 py-1.5 text-xs font-medium text-slate-300 transition hover:border-rose-500/40 hover:text-rose-300 disabled:opacity-50"
                >
                  {deletingBoard ? (
                    <Loader2 className="h-3.5 w-3.5 animate-spin" />
                  ) : (
                    <Trash2 className="h-3.5 w-3.5" />
                  )}
                  Delete Board
                </button>
                <button
                  type="button"
                  onClick={() => setInviteOpen(true)}
                  className="flex items-center gap-1.5 rounded-lg border border-edge bg-panel/70 px-3 py-1.5 text-xs font-medium text-slate-200 transition hover:border-brand/50 hover:text-foreground"
                >
                  <UserPlus className="h-3.5 w-3.5" /> Invite Member
                </button>
              </>
            )}
          </div>
        </div>
      </header>

      {realtimeDown && (
        <div
          role="status"
          aria-live="polite"
          className="border-b border-amber-500/30 bg-amber-500/10 px-4 py-1.5 text-center text-[11px] text-amber-200"
        >
          Realtime connection lost — changes may not sync until it reconnects.
        </div>
      )}

      {needle && (
        <div
          role="status"
          aria-live="polite"
          className="border-b border-edge/60 bg-panel/40 px-4 py-1.5 text-center text-[11px] text-muted"
        >
          Showing {visibleTaskCount} of {totalTaskCount} tasks matching “{query.trim()}”
        </div>
      )}

      <main className="flex min-h-0 flex-1 flex-col overflow-hidden">
        <DndContext
          sensors={sensors}
          collisionDetection={boardCollisionDetection}
          onDragStart={({ active }) => {
            if (active.data.current?.type === 'column') {
              setActiveColumnId(Number(active.data.current.columnId))
              setActiveId(null)
            } else {
              setActiveColumnId(null)
              setActiveId(Number(active.id))
            }
          }}
          onDragCancel={() => {
            setActiveId(null)
            setActiveColumnId(null)
          }}
          onDragEnd={handleDragEnd}
        >
          <div
            ref={boardScrollerRef}
            onScroll={syncBoardScroll}
            className="scrollbar-hidden min-h-0 flex-1 overflow-x-auto overflow-y-hidden"
          >
            <div
              ref={boardContentRef}
              className="flex h-full w-max min-w-full items-stretch gap-4 px-4 py-5 sm:px-6"
            >
              <SortableContext
                items={visibleColumns.map((column) => columnSortableId(column.id))}
                strategy={horizontalListSortingStrategy}
              >
                {visibleColumns.map((column) => (
                  <KanbanColumn
                    key={column.id}
                    column={column}
                    onAddTask={(target) =>
                      setTaskModal({
                        open: true,
                        task: null,
                        columnId: target.id,
                        columnTitle: target.title,
                      })
                    }
                    onOpenTask={(task) => {
                      const parent = columns.find((item) =>
                        item.tasks.some((entry) => entry.id === task.id),
                      )
                      setTaskModal({
                        open: true,
                        task,
                        columnId: task.column_id,
                        columnTitle: parent?.title ?? '',
                      })
                    }}
                    onUpdateColumn={updateColumn}
                    onDeleteColumn={deleteColumn}
                  />
                ))}
              </SortableContext>

              {newColumn.open ? (
                <form
                  onSubmit={createColumn}
                  className="w-[19rem] shrink-0 rounded-2xl border border-brand/40 bg-panel/70 p-3 sm:w-[20rem]"
                >
                  <div className="flex items-center justify-between pb-2">
                    <span className="text-xs font-medium text-slate-300">New column</span>
                    <button
                      type="button"
                      onClick={() => setNewColumn({ open: false, title: '', busy: false })}
                      className="rounded p-1 text-slate-500 hover:bg-white/5 hover:text-slate-200"
                    >
                      <X className="h-3.5 w-3.5" />
                    </button>
                  </div>
                  <input
                    autoFocus
                    maxLength={160}
                    value={newColumn.title}
                    onChange={(event) =>
                      setNewColumn((prev) => ({ ...prev, title: event.target.value }))
                    }
                    placeholder="Column title"
                    className="w-full rounded-lg border border-edge bg-ink/60 px-3 py-2 text-sm outline-none placeholder:text-slate-500 focus:border-brand focus:ring-2 focus:ring-brand/30"
                  />
                  <button
                    type="submit"
                    disabled={newColumn.busy || !newColumn.title.trim()}
                    className="mt-2 flex w-full items-center justify-center gap-1.5 rounded-lg bg-brand px-3 py-2 text-xs font-semibold text-ink transition hover:bg-brand-soft disabled:opacity-50"
                  >
                    {newColumn.busy ? (
                      <Loader2 className="h-3.5 w-3.5 animate-spin" />
                    ) : (
                      <Plus className="h-3.5 w-3.5" />
                    )}
                    Add column
                  </button>
                </form>
              ) : (
                <button
                  type="button"
                  onClick={() => setNewColumn({ open: true, title: '', busy: false })}
                  className="flex w-[19rem] shrink-0 flex-col items-start justify-start gap-2 rounded-2xl border border-dashed border-edge bg-panel/30 p-3 text-xs font-medium text-slate-400 transition hover:border-brand/40 hover:text-slate-100 sm:w-[20rem]"
                >
                  <Plus className="h-4 w-4" /> Add Column
                </button>
              )}
            </div>
          </div>

          <div
            ref={bottomScrollerRef}
            onScroll={syncBottomScroll}
            aria-label="Scroll columns horizontally"
            role="region"
            className={`horizontal-scrollbar h-3 w-full shrink-0 overflow-x-auto overflow-y-hidden ${
              scrollMetrics.content > scrollMetrics.viewport ? '' : 'invisible'
            }`}
          >
            <div style={{ width: `${scrollMetrics.content}px` }} className="h-px" />
          </div>

          <DragOverlay dropAnimation={{ duration: 180, easing: 'cubic-bezier(0.18, 0.67, 0.6, 1.22)' }}>
            {activeTask ? (
              <div className="w-[18rem]">
                <TaskCard task={activeTask} overlay />
              </div>
            ) : activeColumn ? (
              <div className="w-[19rem] rounded-2xl border border-brand/50 bg-panel p-4 shadow-2xl shadow-black/50 sm:w-[20rem]">
                <div className="flex items-center gap-2 text-sm font-semibold text-slate-100">
                  <GripVertical className="h-4 w-4 text-slate-400" />
                  {activeColumn.title}
                </div>
                <p className="mt-2 text-xs text-muted">
                  {activeColumn.tasks.length} tasks
                </p>
              </div>
            ) : null}
          </DragOverlay>
        </DndContext>
      </main>

      {banner && (
        <div className="fixed bottom-5 left-1/2 z-40 -translate-x-1/2 rounded-lg border border-rose-500/40 bg-rose-500/15 px-4 py-2 text-xs text-rose-200 shadow-lg shadow-black/40">
          {banner}
        </div>
      )}

      <TaskModal
        open={taskModal.open}
        task={taskModal.task}
        columnTitle={taskModal.columnTitle}
        members={members}
        onClose={() => setTaskModal({ open: false, task: null, columnId: null, columnTitle: '' })}
        onSave={saveTask}
        onDelete={deleteTask}
      />

      {activityOpen && (
        <div className="fixed inset-0 z-40 flex justify-end">
          <div
            className="absolute inset-0 bg-black/60 backdrop-blur-sm"
            onClick={() => setActivityOpen(false)}
            aria-hidden="true"
          />
          <aside
            id="activity-panel"
            role="dialog"
            aria-modal="true"
            aria-label="Board activity"
            className="relative z-10 flex h-full w-full max-w-sm flex-col border-l border-edge bg-panel shadow-2xl shadow-black/60"
          >
            <header className="flex items-center justify-between border-b border-edge/60 px-4 py-3">
              <h2 className="text-sm font-semibold text-slate-100">Activity</h2>
              <button
                type="button"
                onClick={() => setActivityOpen(false)}
                aria-label="Close activity"
                className="rounded-md p-1 text-slate-500 transition hover:bg-white/5 hover:text-slate-200"
              >
                <X className="h-4 w-4" />
              </button>
            </header>

            <ul className="flex-1 space-y-3 overflow-y-auto px-4 py-3">
              {activities.length === 0 ? (
                <li className="text-xs text-muted">No activity recorded yet.</li>
              ) : (
                activities.map((activity) => {
                  const actor = members.find((member) => member.user_id === activity.actor_id)
                  return (
                    <li key={activity.id} className="flex gap-2 text-xs">
                      <span className="mt-1.5 h-1.5 w-1.5 shrink-0 rounded-full bg-brand/70" />
                      <div className="min-w-0">
                        <p className="text-slate-200">
                          <span className="font-medium text-slate-100">
                            {actor?.user?.name ?? `User #${activity.actor_id}`}
                          </span>{' '}
                          {activityText(activity)}
                        </p>
                        {activity.summary && (
                          <p className="truncate text-muted" title={activity.summary}>
                            {activity.summary}
                          </p>
                        )}
                        <p className="text-[10px] text-slate-500">
                          {timeAgo(activity.created_at)}
                        </p>
                      </div>
                    </li>
                  )
                })
              )}
            </ul>
          </aside>
        </div>
      )}

      <BoardSettingsModal
        open={boardSettingsOpen}
        board={board}
        currentUserId={user?.id}
        onClose={() => setBoardSettingsOpen(false)}
        onSave={saveBoard}
        onUpdateRole={updateMemberRole}
        onRemoveMember={removeMember}
        onLeaveBoard={leaveBoard}
      />

      <InviteMemberModal
        open={inviteOpen}
        boardTitle={board.title}
        onClose={() => setInviteOpen(false)}
        onInvite={inviteMember}
      />

      <ConfirmDialog
        open={Boolean(pendingDelete)}
        title={pendingDelete?.title ?? ''}
        description={pendingDelete?.description ?? ''}
        detail={pendingDelete?.detail}
        confirmLabel={pendingDelete?.confirmLabel ?? 'Delete'}
        busy={deleteBusy}
        onConfirm={confirmDelete}
        onClose={() => {
          if (!deleteBusy) setPendingDelete(null)
        }}
      />
    </div>
  )
}
