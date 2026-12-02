// Pure board state helpers. They live outside BoardView so the optimistic
// update and its rollback can be unit tested without a DndContext.
import { positionBetween } from './helpers.js'

export const byPosition = (a, b) => a.position - b.position

export function normalizeColumns(columns = []) {
  return [...columns]
    .sort(byPosition)
    .map((column) => ({ ...column, tasks: [...(column.tasks ?? [])].sort(byPosition) }))
}

// replaceTask puts the authoritative server copy back in its column, moving it
// between columns when `saved.column_id` changed.
export function replaceTask(columns, saved) {
  return columns.map((column) => {
    const hasTask = column.tasks.some((task) => task.id === saved.id)
    if (column.id !== saved.column_id) {
      return hasTask ? { ...column, tasks: column.tasks.filter((task) => task.id !== saved.id) } : column
    }
    const others = column.tasks.filter((task) => task.id !== saved.id)
    return { ...column, tasks: [...others, saved].sort(byPosition) }
  })
}

// planTaskMove mirrors what a drop does: fractional position between the two
// neighbours the card lands between, then the card is placed. Returns null when
// the drop would not change anything, so callers skip the API round-trip.
export function planTaskMove(columns, taskId, targetColumnId, insertAt) {
  const source = columns.find((column) => column.tasks.some((task) => task.id === taskId))
  const target = columns.find((column) => column.id === targetColumnId)
  if (!source || !target) return null

  const task = source.tasks.find((item) => item.id === taskId)
  const remaining = target.tasks.filter((item) => item.id !== taskId)
  const index = Math.max(0, Math.min(insertAt ?? remaining.length, remaining.length))

  const newPosition = positionBetween(
    index > 0 ? remaining[index - 1].position : null,
    index < remaining.length ? remaining[index].position : null,
  )

  const ordered = [
    ...remaining.slice(0, index),
    { ...task, column_id: target.id, position: newPosition },
    ...remaining.slice(index),
  ].sort(byPosition)

  const unchanged =
    source.id === target.id &&
    source.tasks.map((item) => item.id).join() === ordered.map((item) => item.id).join()
  if (unchanged) return null

  const next = columns.map((column) => {
    if (column.id === source.id && source.id === target.id) {
      return { ...column, tasks: ordered }
    }
    if (column.id === source.id) {
      return { ...column, tasks: column.tasks.filter((item) => item.id !== taskId) }
    }
    if (column.id === target.id) {
      return { ...column, tasks: ordered }
    }
    return column
  })

  return { columns: next, newPosition }
}

// whereToInsert answers "which slot did the pointer land on", for both
// cross-column and same-column drops.
export function whereToInsert(targetTasks, taskId, overId) {
  const remaining = targetTasks.filter((item) => item.id !== taskId)
  const overIndex = remaining.findIndex((item) => item.id === Number(overId))
  if (overIndex === -1) return remaining.length

  const fromIndex = targetTasks.findIndex((item) => item.id === taskId)
  const hoverIndex = targetTasks.findIndex((item) => item.id === Number(overId))
  // Dragging downwards lands after the hovered card, not before it.
  if (fromIndex !== -1 && hoverIndex > fromIndex) return overIndex + 1
  return overIndex
}
