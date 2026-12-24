/**
 * The browser backend, swapped in for backend.ts by the web build. It offers the
 * same functions as the Go bindings, over an <audio> element and IndexedDB.
 */
import { HistoryEntry, ImportResult, NowPlaying, PlaybackState, SettingsView, StreamTestView, StreamView } from './models';
import { demoStation } from './web/demo';
import { readBundle, writeBundle } from './web/bundle';
import { fetchNowPlaying } from './web/metadata';
import { isHTTP, parsePlaylist } from './web/playlist';
import { loadState, saveState } from './web/storage';

export const isWeb: boolean = true;

type Handler = (data: unknown) => void;
const listeners = new Map<string, Set<Handler>>();

function emit(name: string, data: unknown): void {
  listeners.get(name)?.forEach((handler) => handler(data));
}

export function on<T>(name: string, handler: (data: T) => void): () => void {
  const set = listeners.get(name) ?? new Set<Handler>();
  listeners.set(name, set);
  set.add(handler as Handler);
  return () => set.delete(handler as Handler);
}

export function openURL(url: string): void {
  window.open(url, '_blank', 'noopener,noreferrer');
}

interface Stored {
  streams: StreamView[];
  volume: number;
  autoplay: boolean;
  lastStreamId: string;
  history: HistoryEntry[];
}

const state: Stored = { streams: [], volume: 80, autoplay: false, lastStreamId: '', history: [] };

const audio = new Audio();
audio.preload = 'none';

const ready = loadState<Stored>().then(async (saved) => {
  if (saved) {
    state.streams = Array.isArray(saved.streams) ? saved.streams.filter(isStream) : [];
    state.volume = clamp(saved.volume, 80);
    state.autoplay = saved.autoplay === true;
    state.lastStreamId = typeof saved.lastStreamId === 'string' ? saved.lastStreamId : '';
    state.history = Array.isArray(saved.history) ? saved.history : [];
  } else {
    // Not saved until the listener does something, so a library that merely
    // failed to load is not overwritten.
    state.streams = [await demoStation()];
  }
  audio.volume = gain(state.volume);
});

function isStream(value: unknown): value is StreamView {
  const s = value as StreamView;
  return !!s && typeof s.id === 'string' && typeof s.name === 'string' && typeof s.url === 'string';
}

function clamp(value: unknown, fallback: number): number {
  return typeof value === 'number' && Number.isFinite(value) ? Math.min(100, Math.max(0, Math.round(value))) : fallback;
}

/** The same 40 dB curve as the desktop player, so each step sounds like the same change. */
function gain(volume: number): number {
  return volume > 0 ? 10 ** (((volume / 100 - 1) * 40) / 20) : 0;
}

/** Saves the library; rejects if the browser refuses, leaving the caller to report it. */
function persist(): Promise<void> {
  return saveState(state);
}

async function changeStreams(streams: StreamView[]): Promise<void> {
  const previous = state.streams;
  state.streams = streams;
  try {
    await persist();
  } catch (error) {
    state.streams = previous;
    throw error;
  }
  emit('streams:changed', null);
}

// --- Playback ---

type Status = 'idle' | 'loading' | 'playing' | 'paused';
let status: Status = 'idle';
let problem = '';
let attempt = 0;
let retryTimer: ReturnType<typeof setTimeout> | null = null;
let stallTimer: ReturnType<typeof setTimeout> | null = null;
let metadataTimer: ReturnType<typeof setInterval> | null = null;
let metadataAbort: AbortController | null = null;
let nowPlaying: NowPlaying = { station: '', title: '' };
let generation = 0;

const current = () => state.streams.find((s) => s.id === state.lastStreamId);

function playback(): PlaybackState {
  return {
    playing: status === 'playing',
    paused: status === 'paused',
    loading: status === 'loading',
    streamId: status === 'idle' ? '' : state.lastStreamId,
    volume: state.volume,
    error: problem || undefined,
  };
}

function setStatus(next: Status, error = ''): void {
  status = next;
  problem = error;
  emit('playback:state', playback());
  updateMediaSession();
}

function clearTimers(): void {
  if (retryTimer) clearTimeout(retryTimer);
  if (stallTimer) clearTimeout(stallTimer);
  retryTimer = stallTimer = null;
}

/** Points the audio element at the station, which always joins the broadcast live. */
function connect(stream: StreamView): void {
  clearTimers();
  audio.src = stream.url;
  stallTimer = setTimeout(retry, 15_000);
  void audio.play().catch((error: DOMException) => {
    if (error.name === 'NotAllowedError') {
      clearTimers();
      setStatus('paused', 'Press play to start');
    }
  });
}

function retry(): void {
  const stream = current();
  if (!stream || status === 'idle' || status === 'paused') return;
  clearTimers();
  const blocked = location.protocol === 'https:' && stream.url.startsWith('http:');
  setStatus('loading', blocked ? 'Browsers block http:// streams on this secure page' : "Can't reach this station, retrying");
  const wait = Math.min(30_000, 1000 * 2 ** attempt++);
  retryTimer = setTimeout(() => connect(stream), wait);
}

function start(stream: StreamView): void {
  attempt = 0;
  state.lastStreamId = stream.id;
  void persist().catch(() => undefined);
  setStatus('loading');
  watchMetadata(stream);
  connect(stream);
}

function halt(next: Status): void {
  clearTimers();
  audio.pause();
  audio.removeAttribute('src');
  audio.load();
  watchMetadata(null);
  if (next === 'idle') void SetSleepTimer(0);
  setStatus(next);
}

audio.addEventListener('playing', () => {
  attempt = 0;
  if (stallTimer) clearTimeout(stallTimer);
  setStatus('playing');
});
audio.addEventListener('waiting', () => {
  if (status !== 'playing') return;
  setStatus('loading');
  stallTimer = setTimeout(retry, 15_000);
});
audio.addEventListener('pause', () => {
  // A pause we did not ask for, such as from a headset or another app.
  if (status === 'playing' && !audio.ended && audio.src) halt('paused');
});
audio.addEventListener('ended', retry);
audio.addEventListener('error', () => {
  if (audio.getAttribute('src')) retry();
});

// --- Now playing ---

function publish(next: NowPlaying): void {
  nowPlaying = { ...next, generation };
  emit('nowplaying:update', nowPlaying);
  updateMediaSession();
  const stream = current();
  if (!next.title || !stream) return;
  const last = state.history.find((entry) => entry.streamId === stream.id);
  if (last?.title === next.title) return;
  state.history = [{ title: next.title, station: stream.name, streamId: stream.id, at: Date.now() }, ...state.history].slice(0, 200);
  void persist().catch(() => undefined);
  emit('history:changed', null);
}

function watchMetadata(stream: StreamView | null): void {
  if (metadataTimer) clearInterval(metadataTimer);
  metadataAbort?.abort();
  generation++;
  publish({ station: '', title: '' });
  if (!stream || !isHTTP(stream.url)) return;
  const abort = (metadataAbort = new AbortController());
  const poll = async () => {
    const found = await fetchNowPlaying(stream.url, abort.signal);
    if (found && !abort.signal.aborted) publish(found);
  };
  void poll();
  metadataTimer = setInterval(() => void poll(), 10_000);
}

function updateMediaSession(): void {
  if (!('mediaSession' in navigator)) return;
  const stream = current();
  if (status === 'idle' || !stream) {
    navigator.mediaSession.metadata = null;
    navigator.mediaSession.playbackState = 'none';
    return;
  }
  navigator.mediaSession.metadata = new MediaMetadata({
    title: nowPlaying.title || stream.name,
    artist: stream.name,
    artwork: stream.imageData ? [{ src: stream.imageData }] : [{ src: 'icon.png' }],
  });
  navigator.mediaSession.playbackState = status === 'paused' ? 'paused' : 'playing';
}

if ('mediaSession' in navigator) {
  const handlers: Array<[MediaSessionAction, () => void]> = [
    ['play', () => void Resume()],
    ['pause', () => void Pause()],
    ['stop', () => void Stop()],
    ['previoustrack', () => void PreviousStream()],
    ['nexttrack', () => void NextStream()],
  ];
  for (const [action, handler] of handlers) navigator.mediaSession.setActionHandler(action, handler);
}

// --- The same surface as the Go bindings ---

export async function GetStreams(): Promise<StreamView[]> {
  await ready;
  return state.streams.map((s) => ({ ...s }));
}

export async function GetPlaybackState(): Promise<PlaybackState> {
  await ready;
  return playback();
}

export async function GetSettings(): Promise<SettingsView> {
  await ready;
  return {
    autoplay: state.autoplay,
    launchOnLogin: false,
    launchMinimized: false,
    volume: state.volume,
    crossfadeSeconds: 0,
    desktop: true,
    version: 'web',
  };
}

export async function GetNowPlaying(): Promise<NowPlaying> {
  return nowPlaying;
}

export async function PlayStream(id: string): Promise<void> {
  const stream = state.streams.find((s) => s.id === id);
  if (!stream || (status === 'playing' && state.lastStreamId === id)) return;
  start(stream);
}

export async function Pause(): Promise<void> {
  if (status === 'playing' || status === 'loading') halt('paused');
}

export async function Resume(): Promise<void> {
  const stream = current();
  if (stream) start(stream);
}

export async function Stop(): Promise<void> {
  halt('idle');
}

async function step(direction: -1 | 1): Promise<void> {
  const count = state.streams.length;
  if (!count) return;
  const index = state.streams.findIndex((s) => s.id === state.lastStreamId);
  const next = index < 0 ? (direction > 0 ? 0 : count - 1) : (index + direction + count) % count;
  start(state.streams[next]);
}

export const NextStream = () => step(1);
export const PreviousStream = () => step(-1);

export async function SetVolume(volume: number): Promise<void> {
  state.volume = clamp(volume, state.volume);
  audio.volume = gain(state.volume);
  emit('playback:state', playback());
  await persist();
}

export async function SetAutoplay(enabled: boolean): Promise<void> {
  state.autoplay = enabled;
  await persist();
}

export async function SetCrossfadeSeconds(_seconds: number): Promise<void> {}
export async function SetLaunchOnLogin(_enabled: boolean): Promise<void> {}
export async function SetLaunchMinimized(_enabled: boolean): Promise<void> {}

function validate(name: string, url: string): [string, string] {
  name = name.trim();
  url = url.trim();
  if (!name || !url) throw new Error('Name and URL are required.');
  if (!isHTTP(url)) throw new Error('Use an http or https stream URL.');
  return [name, url];
}

export async function AddStream(name: string, url: string, group: string): Promise<StreamView> {
  [name, url] = validate(name, url);
  url = await resolvePlaylist(url);
  const stream: StreamView = { id: crypto.randomUUID(), name, url, group: group.trim() };
  await changeStreams([...state.streams, stream]);
  return stream;
}

/** Swaps a pasted playlist link for its first stream, where the server lets us read it. */
async function resolvePlaylist(url: string): Promise<string> {
  if (!/\.(m3u8?|pls)$/i.test(new URL(url).pathname)) return url;
  let text: string;
  try {
    const response = await fetch(url);
    if (!response.ok) throw new Error();
    text = await response.text();
  } catch {
    throw new Error('The browser could not read that playlist. Download it and use Import playlist.');
  }
  return parsePlaylist(text)[0].url;
}

export async function UpdateStream(id: string, name: string, url: string, group: string): Promise<void> {
  [name, url] = validate(name, url);
  url = await resolvePlaylist(url);
  const before = state.streams.find((s) => s.id === id);
  await changeStreams(state.streams.map((s) => (s.id === id ? { ...s, name, url, group: group.trim() } : s)));
  const stream = current();
  if (stream?.id === id && before?.url !== url && (status === 'playing' || status === 'loading')) start(stream);
}

export async function RemoveStream(id: string): Promise<void> {
  if (state.lastStreamId === id) {
    halt('idle');
    state.lastStreamId = '';
  }
  await changeStreams(state.streams.filter((s) => s.id !== id));
}

export async function ReorderStreams(ids: string[]): Promise<void> {
  const byId = new Map(state.streams.map((s) => [s.id, s]));
  const next = ids.map((id) => byId.get(id)).filter((s) => !!s);
  await changeStreams([...next, ...state.streams.filter((s) => !ids.includes(s.id))]);
}

export async function TestStream(rawURL: string): Promise<StreamTestView> {
  if (!isHTTP(rawURL.trim())) return { ok: false, error: 'Use an http or https stream URL.' };
  if (location.protocol === 'https:' && rawURL.trim().startsWith('http:')) {
    return { ok: false, error: 'Browsers block http:// streams on this secure page. The apps can play it.' };
  }
  const url = await resolvePlaylist(rawURL.trim()).catch(() => rawURL.trim());
  return new Promise((resolve) => {
    const probe = new Audio();
    const finish = (result: StreamTestView) => {
      clearTimeout(timer);
      probe.oncanplay = probe.onerror = null;
      probe.removeAttribute('src');
      probe.load();
      resolve(result);
    };
    const timer = setTimeout(() => finish({ ok: false, error: 'The station did not respond.' }), 8000);
    probe.oncanplay = () => finish({ ok: true });
    probe.onerror = () => finish({ ok: false, error: 'This browser cannot play that stream.' });
    probe.preload = 'auto';
    probe.src = url;
  });
}

function pickFile(accept: string): Promise<File> {
  return new Promise((resolve, reject) => {
    const input = document.createElement('input');
    input.type = 'file';
    input.accept = accept;
    input.onchange = () => (input.files?.[0] ? resolve(input.files[0]) : reject(new Error('cancelled')));
    input.oncancel = () => reject(new Error('cancelled'));
    input.click();
  });
}

/** Scales artwork down to 512px, as the apps do, so it stays small to store and export. */
async function shrink(file: File): Promise<string> {
  const bitmap = await createImageBitmap(file).catch(() => {
    throw new Error('That file is not an image.');
  });
  const scale = Math.min(1, 512 / Math.max(bitmap.width, bitmap.height));
  const canvas = document.createElement('canvas');
  canvas.width = Math.round(bitmap.width * scale);
  canvas.height = Math.round(bitmap.height * scale);
  canvas.getContext('2d')!.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
  bitmap.close();
  return canvas.toDataURL('image/png');
}

export async function PickStreamImage(id: string): Promise<StreamView> {
  const imageData = await shrink(await pickFile('image/*'));
  await changeStreams(state.streams.map((s) => (s.id === id ? { ...s, imageData } : s)));
  return state.streams.find((s) => s.id === id)!;
}

export async function ExportStreams(): Promise<void> {
  const blob = await writeBundle(state.streams, state.autoplay, state.volume);
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = 'icetray-streams.zip';
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export async function ImportStreams(replace: boolean): Promise<ImportResult> {
  const bundle = await readBundle(await pickFile('.zip,application/zip'));
  let added = bundle.streams;
  if (!replace) {
    const urls = new Set(state.streams.map((s) => s.url));
    const ids = new Set(state.streams.map((s) => s.id));
    added = [];
    for (const stream of bundle.streams) {
      if (urls.has(stream.url)) continue;
      if (ids.has(stream.id)) stream.id = crypto.randomUUID();
      urls.add(stream.url);
      ids.add(stream.id);
      added.push(stream);
    }
  } else {
    halt('idle');
    state.lastStreamId = '';
    state.autoplay = bundle.autoplay;
    state.volume = clamp(bundle.volume, state.volume);
    audio.volume = gain(state.volume);
  }
  await changeStreams(replace ? added : [...state.streams, ...added]);
  return { imported: added.length };
}

export async function ImportPlaylist(): Promise<ImportResult> {
  const file = await pickFile('.m3u,.m3u8,.pls,audio/x-mpegurl,audio/x-scpls');
  if (file.size > 256 * 1024) throw new Error('That file is too large to be a playlist.');
  const urls = new Set(state.streams.map((s) => s.url));
  const added: StreamView[] = [];
  for (const entry of parsePlaylist(await file.text())) {
    if (urls.has(entry.url)) continue;
    urls.add(entry.url);
    added.push({ id: crypto.randomUUID(), name: entry.name || entry.url, url: entry.url });
  }
  await changeStreams([...state.streams, ...added]);
  return { imported: added.length };
}

export async function GetHistory(): Promise<HistoryEntry[]> {
  await ready;
  return [...state.history];
}

export async function ClearHistory(): Promise<void> {
  state.history = [];
  await persist();
  emit('history:changed', null);
}

let sleepTimer: ReturnType<typeof setTimeout> | null = null;
let sleepEndsAt = 0;

export async function SetSleepTimer(minutes: number): Promise<number> {
  if (sleepTimer) clearTimeout(sleepTimer);
  sleepTimer = null;
  sleepEndsAt = 0;
  if (minutes > 0) {
    sleepEndsAt = Date.now() + minutes * 60_000;
    sleepTimer = setTimeout(() => void Stop(), minutes * 60_000);
  }
  emit('sleeptimer:update', sleepEndsAt);
  return sleepEndsAt;
}

export async function GetSleepTimer(): Promise<number> {
  return sleepEndsAt;
}
