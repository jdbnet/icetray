export interface PlaylistEntry {
  name: string;
  url: string;
}

/** Reads the http and https entries of an M3U or PLS playlist. */
export function parsePlaylist(text: string): PlaylistEntry[] {
  const lines = text.replace(/^\uFEFF/, '').split(/\r?\n/).map((l) => l.trim());
  if (lines.some((l) => l.startsWith('#EXT-X-'))) throw new Error('HLS streams are not supported.');
  const entries: PlaylistEntry[] = [];

  if (lines.find(Boolean)?.toLowerCase() === '[playlist]') {
    const values = new Map(
      lines.filter((l) => l.includes('=')).map((l) => [l.slice(0, l.indexOf('=')).trim().toLowerCase(), l.slice(l.indexOf('=') + 1).trim()]),
    );
    for (const [key, url] of values) {
      const match = /^file(\d+)$/.exec(key);
      if (match && isHTTP(url)) entries.push({ name: values.get(`title${match[1]}`) ?? '', url });
    }
  } else {
    let name = '';
    for (const line of lines) {
      if (line.startsWith('#EXTINF:')) name = line.slice(line.indexOf(',') + 1).trim();
      else if (line && !line.startsWith('#')) {
        if (isHTTP(line)) entries.push({ name, url: line });
        name = '';
      }
    }
  }
  if (!entries.length) throw new Error('No stream URLs found in that playlist.');
  return entries;
}

export function isHTTP(value: string): boolean {
  return /^https?:\/\/[^/\s]+/i.test(value);
}
