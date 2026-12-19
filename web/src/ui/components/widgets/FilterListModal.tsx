import { ReactNode, useEffect, useRef } from 'react'
import { useVirtualizer } from '@tanstack/react-virtual'
import { Chip, Input, Modal, ModalBody, ModalFooter, ModalHeader, Spinner } from '@heroui/react'
import { Search } from 'lucide-react'
import { StatusColor } from '../../shared/helpers'
import { ListFilter } from './useListFilter'

export type FilterChip = { key: string; label: string; color: StatusColor }

type Props<T> = {
  isOpen: boolean
  onOpenChange: (isOpen: boolean) => void
  title: string
  filter: ListFilter
  placeholder?: string
  chips: FilterChip[]
  chipClassName?: string
  /** Items left after filtering, out of `total`. */
  items: T[]
  total: number
  itemKey: (item: T) => string
  renderItem: (item: T) => ReactNode
  // Fixed-height rows keep the virtual scroll range exact, so it shrinks correctly
  // when filtering and rows never overlap.
  rowHeight: number
  emptyText: string
  isLoading?: boolean
  footer?: ReactNode
}

/** A searchable, chip-filtered, virtualised list in a modal. */
function FilterListModal<T>({
  isOpen,
  onOpenChange,
  title,
  filter,
  placeholder = 'Filter…',
  chips,
  chipClassName = '',
  items,
  total,
  itemKey,
  renderItem,
  rowHeight,
  emptyText,
  isLoading = false,
  footer,
}: Props<T>) {
  const { query, active } = filter
  const scrollRef = useRef<HTMLDivElement>(null)
  const virtualizer = useVirtualizer({
    count: items.length,
    getScrollElement: () => scrollRef.current,
    estimateSize: () => rowHeight,
    overscan: 12,
    getItemKey: (index) => (items[index] ? itemKey(items[index]) : index),
  })

  // Only a filter change resets the position; live updates to the items must not.
  useEffect(() => {
    virtualizer.scrollToOffset(0)
  }, [query, active, virtualizer])

  return (
    <Modal.Backdrop isOpen={isOpen} onOpenChange={onOpenChange}>
      <Modal.Container size="lg">
        <Modal.Dialog className="!max-w-3xl w-full">
          <Modal.CloseTrigger className="absolute right-3 top-3 z-10" />
          <ModalHeader className="flex-row items-center gap-2">
            {title}
            <span className="text-sm font-normal text-muted">
              ({items.length}
              {items.length !== total ? ` / ${total}` : ''})
            </span>
          </ModalHeader>
          <ModalBody className="px-0 py-0 gap-0">
            <div className="flex flex-col gap-2 px-4 py-3 border-b border-border">
              <div className="relative w-full">
                <Search className="absolute left-2.5 top-1/2 -translate-y-1/2 w-3.5 h-3.5 text-muted pointer-events-none" />
                <Input
                  className="w-full pl-8"
                  placeholder={placeholder}
                  value={query}
                  onChange={(e) => filter.setQuery(e.target.value)}
                />
              </div>
              {chips.length > 1 && (
                <div className="flex flex-wrap gap-1.5">
                  {chips.map(({ key, label, color }) => (
                    <Chip
                      key={key}
                      size="sm"
                      variant={active.has(key) ? 'primary' : 'soft'}
                      color={color}
                      className={`cursor-pointer ${chipClassName}`}
                      onClick={() => filter.toggle(key)}
                    >
                      {label}
                    </Chip>
                  ))}
                </div>
              )}
            </div>

            {isLoading ? (
              <div className="flex justify-center py-10">
                <Spinner size="sm" />
              </div>
            ) : items.length === 0 ? (
              <div className="text-center text-muted text-sm py-10">{emptyText}</div>
            ) : (
              <div ref={scrollRef} className="overflow-y-auto" style={{ height: '60vh' }}>
                <div
                  className="relative w-full"
                  style={{ height: `${virtualizer.getTotalSize()}px` }}
                >
                  {virtualizer.getVirtualItems().map((vItem) => (
                    <div
                      key={vItem.key}
                      className="absolute top-0 left-0 w-full border-b border-border overflow-hidden"
                      style={{
                        height: `${rowHeight}px`,
                        transform: `translateY(${vItem.start}px)`,
                      }}
                    >
                      {renderItem(items[vItem.index])}
                    </div>
                  ))}
                </div>
              </div>
            )}
          </ModalBody>
          {footer && <ModalFooter className="py-2">{footer}</ModalFooter>}
        </Modal.Dialog>
      </Modal.Container>
    </Modal.Backdrop>
  )
}

export default FilterListModal
