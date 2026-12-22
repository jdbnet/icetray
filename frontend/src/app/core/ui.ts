import { computed, effect, inject, Injectable, signal } from '@angular/core';
import { StreamView } from './models';
import { PlayerStore } from './store';

export type Theme = 'dark' | 'light' | 'system';
export type Panel = 'settings' | 'history' | 'about' | null;

/** View state: which theme, what is open and what is filtered. */
@Injectable({ providedIn: 'root' })
export class UiState {
  private readonly store = inject(PlayerStore);

  readonly theme = signal<Theme>((read('icetray.theme') as Theme) || 'dark');

  readonly panel = signal<Panel>(null);
  /** The station being edited, 'new' when adding, or null when closed. */
  readonly editing = signal<StreamView | 'new' | null>(null);
  readonly deleting = signal<StreamView | null>(null);
  readonly importing = signal(false);

  readonly query = signal('');
  readonly group = signal('');
  readonly reordering = signal(false);

  readonly filtered = computed(() => !!this.query().trim() || !!this.group());
  readonly stations = computed(() => {
    const query = this.query().trim().toLowerCase();
    const group = this.group();
    return this.store
      .streams()
      .filter(
        (s) =>
          (!group || s.group === group) &&
          (!query || s.name.toLowerCase().includes(query) || (s.group ?? '').toLowerCase().includes(query)),
      );
  });

  constructor() {
    const dark = matchMedia('(prefers-color-scheme: dark)');
    const systemDark = signal(dark.matches);
    dark.addEventListener('change', (e) => systemDark.set(e.matches));
    effect(() => {
      const theme = this.theme();
      write('icetray.theme', theme);
      document.documentElement.classList.toggle('dark', theme === 'dark' || (theme === 'system' && systemDark()));
    });
    // Drop a group filter once its last station has gone.
    effect(() => {
      if (this.group() && !this.store.groups().includes(this.group())) this.group.set('');
    });
  }

  toggleReorder(): void {
    this.query.set('');
    this.group.set('');
    this.reordering.update((on) => !on);
  }
}

function read(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function write(key: string, value: string): void {
  try {
    localStorage.setItem(key, value);
  } catch {
    // Storage can be unavailable; the choice just will not be remembered.
  }
}
