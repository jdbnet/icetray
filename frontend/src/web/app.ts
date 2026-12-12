import type { NowPlaying } from '../types'
import type {
  ImportStreamsResult,
  PlaybackState,
  SettingsView,
  StreamTestView,
  StreamView,
} from '../../bindings/github.com/jdbnet/icetray/models'
import { readBundle, writeBundle } from './bundle'
import { emit } from './runtime'

const STORAGE_KEY = 'icetray.webplayer'

interface StoredState {
  streams: StreamView[]
  volume: number
  autoplay: boolean
  crossfadeSeconds: number
  launchOnLogin: boolean
  launchMinimized: boolean
  lastStreamId: string
}

const state: StoredState = load()
const audio = new Audio()
audio.preload = 'none'
audio.volume = state.volume / 100

let playToken = 0
let status: 'idle' | 'loading' | 'playing' | 'paused' = 'idle'

audio.addEventListener('waiting', () => {
  if (!playback().streamId) return
  status = 'loading'
  emitPlayback()
})

audio.addEventListener('playing', () => {
  status = 'playing'
  emitPlayback()
  emitNowPlaying()
})

audio.addEventListener('pause', () => {
  if (status === 'idle') return
  status = 'paused'
  emitPlayback()
})

audio.addEventListener('error', () => {
  status = 'paused'
  emitPlayback()
})

function load(): StoredState {
  const empty: StoredState = {
    streams: [],
    volume: 80,
    autoplay: false,
    crossfadeSeconds: 0,
    launchOnLogin: false,
    launchMinimized: false,
    lastStreamId: '',
  }
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return empty
    const parsed = JSON.parse(raw) as Partial<StoredState>
    return {
      streams: Array.isArray(parsed.streams) ? parsed.streams.filter(isStream) : [],
      volume: clamp(parsed.volume, 0, 100, 80),
      autoplay: parsed.autoplay === true,
      crossfadeSeconds: clamp(parsed.crossfadeSeconds, 0, 8, 0),
      launchOnLogin: parsed.launchOnLogin === true,
      launchMinimized: parsed.launchMinimized === true,
      lastStreamId: typeof parsed.lastStreamId === 'string' ? parsed.lastStreamId : '',
    }
  } catch {
    return empty
  }
}

function persist(): void {
  localStorage.setItem(STORAGE_KEY, JSON.stringify(state))
}

function isStream(value: unknown): value is StreamView {
  if (!value || typeof value !== 'object') return false
  const stream = value as StreamView
  return typeof stream.id === 'string' && typeof stream.name === 'string' && typeof stream.url === 'string'
}

function clamp(value: unknown, min: number, max: number, fallback: number): number {
  if (typeof value !== 'number' || Number.isNaN(value)) return fallback
  return Math.min(max, Math.max(min, Math.round(value)))
}

function playback(): PlaybackState {
  return {
    playing: status === 'playing',
    paused: status === 'paused',
    loading: status === 'loading',
    streamId: status === 'idle' ? '' : state.lastStreamId,
    volume: state.volume,
  }
}

function settings(): SettingsView {
  return {
    autoplay: state.autoplay,
    launchOnLogin: state.launchOnLogin,
    launchMinimized: state.launchMinimized,
    volume: state.volume,
    crossfadeSeconds: state.crossfadeSeconds,
    desktop: true,
    version: 'web',
  }
}

function nowPlaying(): NowPlaying {
  return { station: '', title: '' }
}

function emitPlayback(): void {
  emit('playback:state', playback())
}

function emitNowPlaying(): void {
  emit('nowplaying:update', nowPlaying())
}

function currentStream(): StreamView | undefined {
  return state.streams.find((item) => item.id === state.lastStreamId)
}

function start(stream: StreamView): void {
  const token = ++playToken
  state.lastStreamId = stream.id
  status = 'loading'
  persist()
  emitPlayback()
  emitNowPlaying()
  audio.src = stream.url
  void audio.play().catch(() => {
    if (token !== playToken) return
    status = 'paused'
    emitPlayback()
  })
}

function halt(): void {
  playToken += 1
  audio.pause()
  audio.removeAttribute('src')
  audio.load()
  status = 'idle'
  emitPlayback()
  emitNowPlaying()
}

function step(direction: -1 | 1): void {
  if (state.streams.length === 0) return
  const index = state.streams.findIndex((item) => item.id === state.lastStreamId)
  const startIndex = index < 0 ? 0 : index
  const next = (startIndex + direction + state.streams.length) % state.streams.length
  const stream = state.streams[next]
  if (stream) start(stream)
}

function pickFile(accept: string): Promise<File | null> {
  return new Promise((resolve) => {
    const input = document.createElement('input')
    input.type = 'file'
    input.accept = accept
    input.onchange = () => resolve(input.files?.[0] ?? null)
    input.click()
  })
}

export function GetStreams(): Promise<StreamView[]> {
  return Promise.resolve(state.streams.map((stream) => ({ ...stream })))
}

export function GetPlaybackState(): Promise<PlaybackState> {
  return Promise.resolve(playback())
}

export function GetSettings(): Promise<SettingsView> {
  return Promise.resolve(settings())
}

export function GetNowPlaying(): Promise<NowPlaying> {
  return Promise.resolve(nowPlaying())
}

export function AddStream(name: string, url: string): Promise<StreamView> {
  const stream: StreamView = { id: crypto.randomUUID(), name, url }
  state.streams = [...state.streams, stream]
  persist()
  emit('streams:changed', null)
  return Promise.resolve(stream)
}

export function UpdateStream(id: string, name: string, url: string): Promise<void> {
  state.streams = state.streams.map((stream) => (
    stream.id === id ? { ...stream, name, url } : stream
  ))
  persist()
  if (state.lastStreamId === id && status !== 'idle') {
    const stream = currentStream()
    if (stream) start(stream)
  }
  emit('streams:changed', null)
  return Promise.resolve()
}

export function RemoveStream(id: string): Promise<void> {
  state.streams = state.streams.filter((stream) => stream.id !== id)
  if (state.lastStreamId === id) {
    state.lastStreamId = ''
    halt()
  }
  persist()
  emit('streams:changed', null)
  return Promise.resolve()
}

export function ReorderStreams(ids: string[] | null): Promise<void> {
  if (!ids) return Promise.resolve()
  const byId = new Map(state.streams.map((stream) => [stream.id, stream]))
  const next: StreamView[] = []
  for (const id of ids) {
    const stream = byId.get(id)
    if (stream) next.push(stream)
  }
  for (const stream of state.streams) {
    if (!ids.includes(stream.id)) next.push(stream)
  }
  state.streams = next
  persist()
  emit('streams:changed', null)
  return Promise.resolve()
}

export function PlayStream(id: string): Promise<void> {
  const stream = state.streams.find((item) => item.id === id)
  if (!stream) return Promise.resolve()
  const same = state.lastStreamId === id && audio.src
  if (same && status === 'paused') {
    status = 'loading'
    emitPlayback()
    void audio.play()
    return Promise.resolve()
  }
  start(stream)
  return Promise.resolve()
}

export function Pause(): Promise<void> {
  if (status === 'playing' || status === 'loading') audio.pause()
  return Promise.resolve()
}

export function Resume(): Promise<void> {
  if (status === 'paused' && audio.src) {
    status = 'loading'
    emitPlayback()
    void audio.play()
    return Promise.resolve()
  }
  const stream = currentStream()
  if (stream) start(stream)
  return Promise.resolve()
}

export function Stop(): Promise<void> {
  halt()
  return Promise.resolve()
}

export function NextStream(): Promise<void> {
  step(1)
  return Promise.resolve()
}

export function PreviousStream(): Promise<void> {
  step(-1)
  return Promise.resolve()
}

export function SetVolume(vol: number): Promise<void> {
  state.volume = clamp(vol, 0, 100, state.volume)
  audio.volume = state.volume / 100
  persist()
  emitPlayback()
  return Promise.resolve()
}

export function SetAutoplay(enabled: boolean): Promise<void> {
  state.autoplay = enabled
  persist()
  return Promise.resolve()
}

export function SetCrossfadeSeconds(seconds: number): Promise<void> {
  state.crossfadeSeconds = clamp(seconds, 0, 8, 0)
  persist()
  return Promise.resolve()
}

export function SetLaunchOnLogin(enabled: boolean): Promise<void> {
  state.launchOnLogin = enabled
  persist()
  return Promise.resolve()
}

export function SetLaunchMinimized(enabled: boolean): Promise<void> {
  state.launchMinimized = enabled
  persist()
  return Promise.resolve()
}

export function TestStream(rawURL: string): Promise<StreamTestView> {
  let parsed: URL
  try {
    parsed = new URL(rawURL)
  } catch {
    return Promise.resolve({ ok: false, error: 'Enter a valid stream URL.' })
  }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
    return Promise.resolve({ ok: false, error: 'Use an http or https stream URL.' })
  }
  return Promise.resolve({
    ok: true,
    name: parsed.hostname,
    contentType: 'Browser playback. Metadata probe is not available from the page.',
  })
}

export async function PickStreamImage(streamID: string): Promise<StreamView> {
  const file = await pickFile('image/*')
  if (!file) throw new Error('cancelled')
  if (file.size > 350_000) throw new Error('Artwork must be under 350 KB.')
  const imageData = await readDataUrl(file)
  let updated: StreamView | undefined
  state.streams = state.streams.map((stream) => {
    if (stream.id !== streamID) return stream
    updated = { ...stream, imageData }
    return updated
  })
  if (!updated) throw new Error('Stream not found')
  persist()
  emit('streams:changed', null)
  return updated
}

export async function ExportStreams(): Promise<void> {
  const blob = await writeBundle(state.streams, state.autoplay, state.volume)
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = 'icetray-streams.zip'
  link.click()
  URL.revokeObjectURL(url)
}

export async function ImportStreams(replace: boolean): Promise<ImportStreamsResult> {
  const file = await pickFile('.zip,application/zip')
  if (!file) throw new Error('cancelled')
  const bundle = await readBundle(file)
  if (replace) {
    state.streams = bundle.streams
  } else {
    const urls = new Set(state.streams.map((stream) => stream.url))
    const ids = new Set(state.streams.map((stream) => stream.id))
    const added: StreamView[] = []
    for (const stream of bundle.streams) {
      if (urls.has(stream.url)) continue
      if (ids.has(stream.id)) stream.id = crypto.randomUUID()
      urls.add(stream.url)
      ids.add(stream.id)
      added.push(stream)
    }
    state.streams = [...state.streams, ...added]
    bundle.streams = added
  }
  if (typeof bundle.volume === 'number') state.volume = clamp(bundle.volume, 0, 100, state.volume)
  state.autoplay = bundle.autoplay
  audio.volume = state.volume / 100
  persist()
  emit('streams:changed', null)
  emitPlayback()
  return { imported: bundle.streams.length }
}

function readDataUrl(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => {
      if (typeof reader.result === 'string') resolve(reader.result)
      else reject(new Error('Could not read image'))
    }
    reader.onerror = () => reject(new Error('Could not read image'))
    reader.readAsDataURL(file)
  })
}
