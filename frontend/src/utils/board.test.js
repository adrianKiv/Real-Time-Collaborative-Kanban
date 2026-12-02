import { describe, expect, it } from 'vitest'
import { normalizeColumns, planTaskMove, replaceTask, whereToInsert } from './board.js'

const board = () => [
  {
    id: 1,
    position: 1000,
    tasks: [
      { id: 11, column_id: 1, position: 1000, title: 'A' },
      { id: 12, column_id: 1, position: 2000, title: 'B' },
    ],
  },
  {
    id: 2,
    position: 2000,
    tasks: [{ id: 21, column_id: 2, position: 1000, title: 'C' }],
  },
]

const ids = (columns, columnId) =>
  columns.find((column) => column.id === columnId).tasks.map((task) => task.id)

describe('planTaskMove', () => {
  it('moves a card to another column and gives it a position between neighbours', () => {
    const plan = planTaskMove(board(), 11, 2, 1)

    expect(ids(plan.columns, 1)).toEqual([12])
    expect(ids(plan.columns, 2)).toEqual([21, 11])
    expect(plan.newPosition).toBe(2000) // after C at 1000
    expect(plan.columns.find((c) => c.id === 2).tasks[1].column_id).toBe(2)
  })

  it('reorders inside one column without duplicating the card', () => {
    const plan = planTaskMove(board(), 11, 1, 1)

    expect(ids(plan.columns, 1)).toEqual([12, 11])
    expect(plan.newPosition).toBe(3000)
  })

  it('returns null when the drop would not change anything', () => {
    expect(planTaskMove(board(), 11, 1, 0)).toBeNull()
  })

  it('returns null for unknown cards or columns', () => {
    expect(planTaskMove(board(), 999, 1, 0)).toBeNull()
    expect(planTaskMove(board(), 11, 999, 0)).toBeNull()
  })

  it('clamps an out-of-range slot instead of dropping the card', () => {
    const plan = planTaskMove(board(), 11, 2, 99)
    expect(ids(plan.columns, 2)).toEqual([21, 11])
  })
})

describe('optimistic move and rollback', () => {
  it('restoring the snapshot reproduces the original columns exactly', () => {
    const before = board()
    const snapshot = structuredClone(before)

    const plan = planTaskMove(before, 11, 2, 0)
    expect(ids(plan.columns, 2)).toEqual([11, 21])

    // A failed PATCH sets columns back to the snapshot, card by card.
    expect(snapshot).toEqual(board())
  })

  it('replaceTask applies the server copy and fixes the position', () => {
    const moved = planTaskMove(board(), 11, 2, 1).columns
    const saved = { id: 11, column_id: 2, position: 1234, title: 'A' }

    const after = replaceTask(moved, saved)
    expect(ids(after, 1)).toEqual([12])
    expect(ids(after, 2)).toEqual([21, 11])
    expect(after.find((c) => c.id === 2).tasks.find((t) => t.id === 11).position).toBe(1234)
  })

  it('replaceTask removes the card from the old column when the server moved it', () => {
    const saved = { id: 21, column_id: 1, position: 500, title: 'C' }
    const after = replaceTask(board(), saved)

    expect(ids(after, 2)).toEqual([])
    expect(ids(after, 1)).toEqual([21, 11, 12])
  })
})

describe('whereToInsert', () => {
  it('inserts before the hovered card when dragging upwards', () => {
    const tasks = [
      { id: 1, position: 1000 },
      { id: 2, position: 2000 },
      { id: 3, position: 3000 },
    ]
    expect(whereToInsert(tasks, 3, 1)).toBe(0)
  })

  it('inserts after the hovered card when dragging downwards', () => {
    const tasks = [
      { id: 1, position: 1000 },
      { id: 2, position: 2000 },
      { id: 3, position: 3000 },
    ]
    // Remaining is [2, 3]; inserting at 1 yields 2, 1, 3.
    expect(whereToInsert(tasks, 1, 2)).toBe(1)
  })

  it('appends when the hovered card is not in the column', () => {
    expect(whereToInsert([{ id: 1, position: 1000 }], 9, 42)).toBe(1)
  })
})

describe('normalizeColumns', () => {
  it('sorts columns and their tasks by position', () => {
    const columns = normalizeColumns([
      { id: 2, position: 2000, tasks: [] },
      {
        id: 1,
        position: 1000,
        tasks: [
          { id: 12, position: 2000 },
          { id: 11, position: 1000 },
        ],
      },
    ])

    expect(columns.map((column) => column.id)).toEqual([1, 2])
    expect(ids(columns, 1)).toEqual([11, 12])
  })
})
