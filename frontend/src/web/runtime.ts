type Handler = (event: { data: unknown }) => void

const listeners = new Map<string, Set<Handler>>()

export function emit(name: string, data: unknown): void {
  const set = listeners.get(name)
  if (!set) return
  for (const handler of set) handler({ data })
}

export const Events = {
  On(name: string, handler: Handler): () => void {
    let set = listeners.get(name)
    if (!set) {
      set = new Set()
      listeners.set(name, set)
    }
    set.add(handler)
    return () => {
      set.delete(handler)
    }
  },
}

export const Browser = {
  OpenURL(url: string): void {
    window.open(url, '_blank', 'noopener,noreferrer')
  },
}
