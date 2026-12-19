import { Autocomplete, Dropdown, SearchField, useFilter } from '@heroui/react'
import { ChevronDown } from 'lucide-react'

export type FilterOption = { key: string; label: string }

type Props = {
  label: string
  options: FilterOption[]
  selected: string[]
  onChange: (next: string[]) => void
  /** Adds a search box and a "Clear selection" action, for long option lists. */
  searchable?: boolean
}

/** Multi-select filter as a compact dropdown. */
const FilterDropdown: React.FC<Props> = ({ label, options, selected, onChange, searchable }) => {
  const { contains } = useFilter({ sensitivity: 'base' })
  const menu = (
    <Dropdown.Menu
      className="max-h-56 overflow-y-auto"
      renderEmptyState={() => <p className="text-xs text-muted px-2 py-2">No matches</p>}
      selectionMode="multiple"
      selectedKeys={new Set(selected)}
      onSelectionChange={(keys) =>
        onChange(keys === 'all' ? options.map((o) => o.key) : Array.from(keys, (k) => String(k)))
      }
    >
      {options.map((o) => (
        <Dropdown.Item key={o.key} id={o.key} textValue={o.label}>
          <Dropdown.ItemIndicator />
          {o.label}
        </Dropdown.Item>
      ))}
    </Dropdown.Menu>
  )
  return (
    <Dropdown>
      <Dropdown.Trigger className="flex items-center gap-1.5 h-8 px-2.5 rounded-lg border border-border bg-surface text-xs text-muted hover:text-foreground hover:bg-surface-secondary transition-colors aria-expanded:text-foreground">
        <span className="text-foreground">{label}</span>
        {selected.length > 0 && (
          <span className="flex items-center justify-center min-w-4 h-4 px-1 rounded-full bg-accent text-[10px] font-semibold text-accent-foreground tabular-nums">
            {selected.length}
          </span>
        )}
        <ChevronDown className="w-3.5 h-3.5" />
      </Dropdown.Trigger>
      <Dropdown.Popover className="rounded-lg! min-w-40">
        {searchable ? (
          <Autocomplete.Filter filter={contains}>
            <SearchField autoFocus aria-label={`Search ${label}`} className="p-1">
              <SearchField.Group>
                <SearchField.SearchIcon />
                <SearchField.Input placeholder="Search…" />
                <SearchField.ClearButton />
              </SearchField.Group>
            </SearchField>
            {menu}
          </Autocomplete.Filter>
        ) : (
          menu
        )}
        {searchable && selected.length > 0 && (
          <button
            type="button"
            onClick={() => onChange([])}
            className="w-full text-left text-xs text-muted hover:text-foreground px-3 py-2 border-t border-border"
          >
            Clear selection
          </button>
        )}
      </Dropdown.Popover>
    </Dropdown>
  )
}

export default FilterDropdown
