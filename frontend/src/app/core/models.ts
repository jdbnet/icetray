export interface StreamView {
  id: string;
  name: string;
  url: string;
  group?: string;
  image?: string;
  imageData?: string;
}

export interface PlaybackState {
  playing: boolean;
  paused: boolean;
  loading: boolean;
  streamId: string;
  volume: number;
  error?: string;
}

export interface SettingsView {
  autoplay: boolean;
  launchOnLogin: boolean;
  launchMinimized: boolean;
  volume: number;
  crossfadeSeconds: number;
  desktop: boolean;
  version: string;
}

export interface NowPlaying {
  station: string;
  title: string;
  genre?: string;
  listeners?: number;
  generation?: number;
}

export interface StreamTestView {
  ok: boolean;
  name?: string;
  contentType?: string;
  bitrate?: string;
  genre?: string;
  error?: string;
}

export interface HistoryEntry {
  title: string;
  station: string;
  streamId: string;
  at: number;
}

export interface ImportResult {
  imported: number;
}
