import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import FilterListModal from './FilterListModal'
import { useListFilter } from './useListFilter'

const { scrollToOffset } = vi.hoisted(() => ({ scrollToOffset: vi.fn() }))
vi.mock('@tanstack/react-virtual', () => {
  const virtualizer = { getTotalSize: () => 0, getVirtualItems: () => [], scrollToOffset }
  return { useVirtualizer: () => virtualizer }
})

const List = ({ items }: { items: string[] }) => {
  const filter = useListFilter(true)
  return (
    <FilterListModal
      isOpen
      onOpenChange={() => {}}
      title="Things"
      filter={filter}
      chips={[]}
      items={items}
      total={items.length}
      itemKey={(i) => i}
      renderItem={(i) => i}
      rowHeight={10}
      emptyText="None."
    />
  )
}

describe('FilterListModal', () => {
  beforeEach(() => scrollToOffset.mockClear())

  it('keeps the scroll position when the items update', () => {
    const { rerender } = render(<List items={['a']} />)
    scrollToOffset.mockClear()
    rerender(<List items={['a', 'b']} />)
    expect(scrollToOffset).not.toHaveBeenCalled()
  })

  it('scrolls back to the top when the query changes', async () => {
    render(<List items={['a']} />)
    scrollToOffset.mockClear()
    await userEvent.type(screen.getByPlaceholderText('Filter…'), 'a')
    expect(scrollToOffset).toHaveBeenCalledWith(0)
  })
})
