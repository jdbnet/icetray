import { NowPlaying } from '../models';

/**
 * Reads track titles from an Icecast server's public stats. This only works where
 * the server allows cross-origin requests; otherwise it quietly returns nothing.
 */
export async function fetchNowPlaying(streamURL: string, signal: AbortSignal): Promise<NowPlaying | null> {
  const stream = new URL(streamURL);
  for (const path of ['/admin/publicstats.json', '/status-json.xsl']) {
    try {
      const response = await fetch(stream.origin + path, { signal, cache: 'no-store' });
      if (!response.ok) continue;
      const found = findMount(await response.json(), stream.pathname);
      if (found) return found;
    } catch {
      if (signal.aborted) return null;
    }
  }
  return null;
}

type Source = Record<string, unknown>;

function findMount(body: unknown, mount: string): NowPlaying | null {
  const documents = Array.isArray(body) ? body : [(body as { icestats?: unknown })?.icestats];
  for (const document of documents) {
    const raw = (document as { source?: unknown })?.source;
    if (!raw || typeof raw !== 'object') continue;
    let sources: Array<[string, Source]>;
    if (Array.isArray(raw)) sources = raw.map((s) => ['', s as Source]);
    else if ('listenurl' in raw) sources = [['', raw as Source]];
    else sources = Object.entries(raw as Record<string, Source>);

    const match =
      sources.find(([key, s]) => key === mount || pathOf(s['listenurl']) === mount) ??
      (sources.length === 1 ? sources[0] : undefined);
    if (!match) continue;
    const source = match[1];
    const metadata = (source['metadata'] ?? {}) as Source;
    return {
      station: text(source['server_name']),
      title: text(source['display-title']) || text(source['title']) || text(metadata['title']),
      genre: text(source['genre']),
      listeners: Number(source['listeners']) || 0,
    };
  }
  return null;
}

function pathOf(value: unknown): string {
  try {
    return new URL(String(value)).pathname;
  } catch {
    return '';
  }
}

function text(value: unknown): string {
  return typeof value === 'string' ? value : '';
}
