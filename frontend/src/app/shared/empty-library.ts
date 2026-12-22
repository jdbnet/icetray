import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { NgIcon } from '@ng-icons/core';
import { HlmButton } from '@spartan-ng/helm/button';
import { PlayerStore } from '../core/store';
import { UiState } from '../core/ui';

/** Shown in place of the stations when there are none to list. */
@Component({
  selector: 'app-empty-library',
  imports: [HlmButton, NgIcon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'flex flex-col items-center gap-4 px-6 py-16 text-center' },
  template: `
    @if (!store.streams().length) {
      <ng-icon name="lucideRadio" size="3rem" class="text-subtle" />
      <div>
        <p class="text-lg font-medium">No stations yet</p>
        <p class="text-muted-foreground mt-1 text-sm">Add a stream URL, or import a playlist or backup.</p>
      </div>
      <div class="flex flex-wrap justify-center gap-2">
        <button hlmBtn class="h-11 rounded-full px-5" (click)="ui.editing.set('new')">
          <ng-icon name="lucidePlus" /> Add station
        </button>
        <button hlmBtn variant="outline" class="h-11 rounded-full px-5" (click)="ui.importing.set(true)">
          <ng-icon name="lucideUpload" /> Import backup
        </button>
      </div>
    } @else {
      <ng-icon name="lucideSearch" size="2.5rem" class="text-subtle" />
      <p class="text-muted-foreground">No stations match.</p>
      <button hlmBtn variant="outline" class="rounded-full" (click)="ui.query.set(''); ui.group.set('')">Clear filters</button>
    }
  `,
})
export class EmptyLibrary {
  protected readonly store = inject(PlayerStore);
  protected readonly ui = inject(UiState);
}
