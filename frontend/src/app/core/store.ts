import { computed, DestroyRef, inject, Injectable, signal } from '@angular/core';
import { toast } from '@spartan-ng/brain/sonner';
import * as backend from './backend';
import { HistoryEntry, NowPlaying, PlaybackState, SettingsView, StreamView } from './models';

const UPDATE_SITE = 'https://icetray.jdbnet.co.uk';

/** Everything the app knows about the library and playback, shared by the whole UI. */
@Injectable({ providedIn: 'root' })
export class PlayerStore {
  readonly web = backend.isWeb;
  readonly updateSite = UPDATE_SITE;

  readonly ready = signal(false);
  readonly streams = signal<StreamView[]>([]);
  readonly playback = signal<PlaybackState>({ playing: false, paused: false, loading: false, streamId: '', volume: 80 });
  readonly settings = signal<SettingsView>({
    autoplay: false,
    launchOnLogin: false,
    launchMinimized: false,
    volume: 80,
    crossfadeSeconds: 2,
    desktop: true,
    version: '',
  });
  readonly nowPlaying = signal<NowPlaying>({ station: '', title: '' });
  readonly history = signal<HistoryEntry[]>([]);
  readonly sleepEndsAt = signal(0);
  readonly now = signal(Date.now());
  readonly updateAvailable = signal('');

  readonly current = computed(() => this.streams().find((s) => s.id === this.playback().streamId));
  readonly groups = computed(() =>
    [...new Set(this.streams().map((s) => s.group ?? '').filter(Boolean))].sort((a, b) => a.localeCompare(b)),
  );
  /** Playing or trying to: what the main button should offer to interrupt. */
  readonly active = computed(() => this.playback().playing || this.playback().loading);
  readonly title = computed(() => this.nowPlaying().title || this.current()?.name || 'Nothing playing');
  readonly subtitle = computed(() => {
    const state = this.playback();
    if (state.error) return state.error;
    if (state.loading) return 'Connecting…';
    if (state.paused) return 'Paused';
    const np = this.nowPlaying();
    const current = this.current();
    if (np.title) return current?.name || np.station;
    return np.genre || current?.group || (current ? 'Live' : 'Choose a station to begin');
  });
  readonly sleepMinutesLeft = computed(() => {
    const end = this.sleepEndsAt();
    return end ? Math.max(1, Math.ceil((end - this.now()) / 60_000)) : 0;
  });

  private generation = 0;
  private volumeTimer: ReturnType<typeof setTimeout> | null = null;

  constructor() {
    const unsubscribe = [
      backend.on<PlaybackState>('playback:state', (state) => this.playback.set(state)),
      backend.on<NowPlaying>('nowplaying:update', (np) => this.applyNowPlaying(np)),
      backend.on('streams:changed', () => void this.refreshStreams()),
      backend.on('history:changed', () => void this.refreshHistory()),
      backend.on<number>('sleeptimer:update', (end) => this.sleepEndsAt.set(Number(end) || 0)),
    ];
    const clock = setInterval(() => {
      if (this.sleepEndsAt()) this.now.set(Date.now());
    }, 5000);
    inject(DestroyRef).onDestroy(() => {
      unsubscribe.forEach((off) => off());
      clearInterval(clock);
    });
    void this.load();
  }

  private async load(): Promise<void> {
    await Promise.all([this.refreshStreams(), this.refreshPlayback(), this.refreshSettings(), this.refreshNowPlaying()]);
    this.ready.set(true);
    await this.refreshHistory();
    this.sleepEndsAt.set(Number(await backend.GetSleepTimer()) || 0);
    await this.checkForUpdate();
  }

  private applyNowPlaying(next: NowPlaying): void {
    const generation = next.generation ?? 0;
    if (generation < this.generation) return;
    this.generation = generation;
    this.nowPlaying.set(next);
  }

  async refreshStreams(): Promise<void> {
    this.streams.set(((await backend.GetStreams()) ?? []) as StreamView[]);
  }

  private async refreshPlayback(): Promise<void> {
    this.playback.set(await backend.GetPlaybackState());
  }

  private async refreshSettings(): Promise<void> {
    this.settings.set(await backend.GetSettings());
  }

  private async refreshNowPlaying(): Promise<void> {
    this.applyNowPlaying(await backend.GetNowPlaying());
  }

  async refreshHistory(): Promise<void> {
    this.history.set(((await backend.GetHistory()) ?? []) as HistoryEntry[]);
  }

  /** Runs a backend call and reports a failure as a toast. */
  private async run(action: () => PromiseLike<unknown>): Promise<boolean> {
    try {
      await action();
      return true;
    } catch (error) {
      if (!isCancelled(error)) toast.error(messageOf(error));
      return false;
    }
  }

  async play(id: string): Promise<void> {
    await this.run(() => backend.PlayStream(id));
    await this.refreshPlayback();
  }

  async toggle(): Promise<void> {
    const state = this.playback();
    if (state.loading) return this.stop();
    if (state.playing) await this.run(() => backend.Pause());
    else if (state.paused) await this.run(() => backend.Resume());
    else {
      const target = this.current() ?? this.streams()[0];
      if (target) return this.play(target.id);
    }
    await this.refreshPlayback();
  }

  async stop(): Promise<void> {
    await this.run(() => backend.Stop());
    this.nowPlaying.set({ station: '', title: '' });
    await this.refreshPlayback();
  }

  async step(direction: -1 | 1): Promise<void> {
    if (!this.streams().length) return;
    await this.run(() => (direction > 0 ? backend.NextStream() : backend.PreviousStream()));
    await this.refreshPlayback();
  }

  setVolume(volume: number): void {
    const value = Math.round(Math.min(100, Math.max(0, volume)));
    if (value === this.playback().volume) return;
    this.playback.update((state) => ({ ...state, volume: value }));
    // Dragging produces a flood of values; the backend saves each one to disk.
    if (this.volumeTimer) clearTimeout(this.volumeTimer);
    this.volumeTimer = setTimeout(() => void this.run(() => backend.SetVolume(value)), 60);
  }

  async saveStream(id: string | null, name: string, url: string, group: string): Promise<void> {
    if (id) await backend.UpdateStream(id, name, url, group);
    else await backend.AddStream(name, url, group);
    await this.refreshStreams();
  }

  testStream(url: string) {
    return backend.TestStream(url);
  }

  async removeStream(id: string): Promise<void> {
    await this.run(() => backend.RemoveStream(id));
    await Promise.all([this.refreshStreams(), this.refreshPlayback()]);
  }

  async reorder(list: StreamView[]): Promise<void> {
    this.streams.set(list);
    if (!(await this.run(() => backend.ReorderStreams(list.map((s) => s.id))))) await this.refreshStreams();
  }

  async pickImage(id: string): Promise<void> {
    await this.run(() => backend.PickStreamImage(id));
    await this.refreshStreams();
  }

  async setSetting(key: 'autoplay' | 'launchOnLogin' | 'launchMinimized', value: boolean): Promise<void> {
    const call = {
      autoplay: backend.SetAutoplay,
      launchOnLogin: backend.SetLaunchOnLogin,
      launchMinimized: backend.SetLaunchMinimized,
    }[key];
    if (await this.run(() => call(value))) this.settings.update((s) => ({ ...s, [key]: value }));
    else await this.refreshSettings();
  }

  async setCrossfade(seconds: number): Promise<void> {
    if (seconds === this.settings().crossfadeSeconds) return;
    this.settings.update((s) => ({ ...s, crossfadeSeconds: seconds }));
    await this.run(() => backend.SetCrossfadeSeconds(seconds));
  }

  async setSleepTimer(minutes: number): Promise<void> {
    this.now.set(Date.now());
    this.sleepEndsAt.set(Number(await backend.SetSleepTimer(minutes)) || 0);
  }

  async clearHistory(): Promise<void> {
    await this.run(() => backend.ClearHistory());
    await this.refreshHistory();
  }

  async exportBackup(): Promise<void> {
    if (await this.run(() => backend.ExportStreams())) {
      toast.success(this.settings().desktop ? 'Backup exported.' : 'Choose where to save the backup.');
    }
  }

  async importBackup(replace: boolean): Promise<void> {
    const ok = await this.run(async () => {
      const result = await backend.ImportStreams(replace);
      toast.success(result.imported ? `Imported ${plural(result.imported)}.` : 'No new stations to add.');
    });
    if (ok) await Promise.all([this.refreshStreams(), this.refreshPlayback(), this.refreshSettings()]);
  }

  async importPlaylist(): Promise<boolean> {
    const ok = await this.run(async () => {
      const result = await backend.ImportPlaylist();
      toast.success(result.imported ? `Added ${plural(result.imported)}.` : 'Those stations are already saved.');
    });
    if (ok) await this.refreshStreams();
    return ok;
  }

  openURL(url: string): void {
    backend.openURL(url);
  }

  private async checkForUpdate(): Promise<void> {
    if (this.web || !this.settings().desktop) return;
    try {
      const response = await fetch(`${UPDATE_SITE}/version.json`, { cache: 'no-store' });
      if (!response.ok) return;
      const latest = (((await response.json()) as { version?: string }).version ?? '').trim().replace(/^v/i, '');
      if (latest && isNewer(latest, this.settings().version)) this.updateAvailable.set(latest);
    } catch {
      // Offline: there is nothing to tell the user.
    }
  }
}

function plural(count: number): string {
  return `${count} station${count === 1 ? '' : 's'}`;
}

export function messageOf(error: unknown): string {
  return (error as { message?: string })?.message || 'Something went wrong';
}

function isCancelled(error: unknown): boolean {
  return messageOf(error).toLowerCase().includes('cancel');
}

function isNewer(latest: string, current: string): boolean {
  const parts = (v: string) => v.replace(/^v/i, '').split('.').map((p) => Number.parseInt(p, 10) || 0);
  const a = parts(latest);
  const b = parts(current);
  for (let i = 0; i < Math.max(a.length, b.length); i++) {
    if ((a[i] ?? 0) !== (b[i] ?? 0)) return (a[i] ?? 0) > (b[i] ?? 0);
  }
  return false;
}
