import { ChangeDetectionStrategy, Component, inject, input } from '@angular/core';
import { NgIcon } from '@ng-icons/core';
import { HlmButton } from '@spartan-ng/helm/button';
import { PlayerStore } from '../core/store';

/** Previous, play or pause, and next. */
@Component({
  selector: 'app-transport',
  imports: [HlmButton, NgIcon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'flex items-center justify-center', '[class.gap-1]': '!large()', '[class.gap-3]': 'large()' },
  template: `
    <button
      hlmBtn
      variant="ghost"
      size="icon"
      class="rounded-full"
      [class]="large() ? 'size-12' : 'size-11'"
      aria-label="Previous station"
      title="Previous station (←)"
      [disabled]="!store.streams().length"
      (click)="store.step(-1)"
    >
      <ng-icon name="lucideSkipBack" [size]="large() ? '1.5rem' : '1.15rem'" />
    </button>
    <button
      hlmBtn
      class="rounded-full"
      [class]="large() ? 'size-18' : 'size-12'"
      [attr.aria-label]="label()"
      [title]="label() + ' (space)'"
      [disabled]="!store.streams().length"
      (click)="store.toggle()"
    >
      @if (store.playback().loading) {
        <ng-icon name="lucideLoaderCircle" class="animate-spin" [size]="large() ? '1.9rem' : '1.35rem'" />
      } @else if (store.playback().playing) {
        <ng-icon name="lucidePause" [size]="large() ? '1.9rem' : '1.35rem'" />
      } @else {
        <ng-icon name="lucidePlay" [size]="large() ? '1.9rem' : '1.35rem'" />
      }
    </button>
    <button
      hlmBtn
      variant="ghost"
      size="icon"
      class="rounded-full"
      [class]="large() ? 'size-12' : 'size-11'"
      aria-label="Next station"
      title="Next station (→)"
      [disabled]="!store.streams().length"
      (click)="store.step(1)"
    >
      <ng-icon name="lucideSkipForward" [size]="large() ? '1.5rem' : '1.15rem'" />
    </button>
  `,
})
export class Transport {
  protected readonly store = inject(PlayerStore);
  readonly large = input(false);

  protected label(): string {
    const state = this.store.playback();
    if (state.loading) return 'Cancel';
    return state.playing ? 'Pause' : 'Play';
  }
}
