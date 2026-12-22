import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { provideIcons } from '@ng-icons/core';
import { HlmToaster } from '@spartan-ng/helm/sonner';
import { PlayerStore } from './core/store';
import { UiState } from './core/ui';
import { icons } from './shared/icons';
import { Confirms } from './shared/panels/confirms';
import { SidePanels } from './shared/panels/side-panels';
import { StationEditor } from './shared/panels/station-editor';
import { Wall } from './wall';

@Component({
  selector: 'app-root',
  imports: [Confirms, HlmToaster, SidePanels, StationEditor, Wall],
  viewProviders: [provideIcons(icons)],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'block h-dvh', '(window:keydown)': 'onKey($event)' },
  template: `
    <app-wall />
    <app-station-editor />
    <app-confirms />
    <app-side-panels />
    <hlm-toaster position="top-center" />
  `,
})
export class App {
  protected readonly ui = inject(UiState);
  private readonly store = inject(PlayerStore);

  protected onKey(event: KeyboardEvent): void {
    if (event.defaultPrevented || event.ctrlKey || event.metaKey || event.altKey) return;
    // Typing, dialogs and focused controls keep their own keys.
    const target = event.target as HTMLElement;
    if (target.closest('input, textarea, select, [role="slider"], [role="menu"], [role="dialog"]')) return;
    if (this.ui.panel() || this.ui.editing() || this.ui.deleting() || this.ui.importing()) return;

    const onButton = !!target.closest('button, a');
    const volume = this.store.playback().volume;
    const actions: Record<string, () => void> = {
      ' ': () => void this.store.toggle(),
      ArrowLeft: () => void this.store.step(-1),
      ArrowRight: () => void this.store.step(1),
      ArrowUp: () => this.store.setVolume(volume + 5),
      ArrowDown: () => this.store.setVolume(volume - 5),
      s: () => void this.store.stop(),
      n: () => this.ui.editing.set('new'),
      h: () => this.ui.panel.set('history'),
      '/': () => document.querySelector<HTMLInputElement>('input[data-search]:not([hidden])')?.focus(),
    };
    if (event.key === ' ' && onButton) return;

    const number = /^[1-9]$/.test(event.key) ? this.ui.stations()[Number(event.key) - 1] : undefined;
    const action = number ? () => void this.store.play(number.id) : actions[event.key.length === 1 ? event.key.toLowerCase() : event.key];
    if (!action) return;
    event.preventDefault();
    action();
  }
}
