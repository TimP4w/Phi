import { useEffect, useState } from 'react'

/** Search text plus toggled chips for a list modal, re-seeded each time the modal opens. */
export function useListFilter(isOpen: boolean, seed: Iterable<string> = []) {
  const [query, setQuery] = useState('')
  const [active, setActive] = useState<Set<string>>(() => new Set(seed))

  const seedKey = [...seed].sort().join(',')
  useEffect(() => {
    if (!isOpen) return
    setQuery('')
    setActive(new Set(seedKey ? seedKey.split(',') : []))
  }, [isOpen, seedKey])

  const toggle = (key: string) =>
    setActive((prev) => {
      const next = new Set(prev)
      if (!next.delete(key)) next.add(key)
      return next
    })

  const matches = (chip: string, texts: (string | undefined)[]): boolean => {
    if (active.size > 0 && !active.has(chip)) return false
    const q = query.trim().toLowerCase()
    return !q || texts.some((t) => t?.toLowerCase().includes(q))
  }

  return { query, setQuery, active, toggle, matches }
}

export type ListFilter = ReturnType<typeof useListFilter>
