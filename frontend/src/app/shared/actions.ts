import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { NgIcon } from '@ng-icons/core';
import { HlmButton } from '@spartan-ng/helm/button';
import { PlayerStore } from '../core/store';
import { UiState } from '../core/ui';
import { SleepMenu } from './sleep-menu';

/** History, sleep timer, settings and add: the header buttons. */
@Component({
  selector: 'app-actions',
  imports: [HlmButton, NgIcon, SleepMenu],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'flex shrink-0 items-center gap-1' },
  template: `
    @if (ui.reordering()) {
      <button hlmBtn class="h-11 rounded-full px-5" (click)="ui.toggleReorder()">
        <ng-icon name="lucideCheck" /> Done
      </button>
    } @else {
      <button hlmBtn variant="ghost" size="icon" class="size-11 rounded-full" aria-label="Recently played" title="Recently played (H)" (click)="ui.panel.set('history')">
        <ng-icon name="lucideHistory" size="1.15rem" />
      </button>
      <app-sleep-menu />
      <button hlmBtn variant="ghost" size="icon" class="relative size-11 rounded-full" aria-label="Settings" title="Settings" (click)="ui.panel.set('settings')">
        <ng-icon name="lucideSettings" size="1.15rem" />
        @if (store.updateAvailable()) {
          <span class="bg-primary absolute right-2 top-2 size-2 rounded-full"></span>
        }
      </button>
      <button hlmBtn size="icon" class="size-11 rounded-full" aria-label="Add station" title="Add station (N)" (click)="ui.editing.set('new')">
        <ng-icon name="lucidePlus" size="1.25rem" />
      </button>
    }
  `,
})
export class Actions {
  protected readonly store = inject(PlayerStore);
  protected readonly ui = inject(UiState);
}
