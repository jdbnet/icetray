import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { NgIcon } from '@ng-icons/core';
import { HlmInput } from '@spartan-ng/helm/input';
import { PlayerStore } from '../core/store';
import { UiState } from '../core/ui';

@Component({
  selector: 'app-search',
  imports: [HlmInput, NgIcon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'relative block min-w-0' },
  template: `
    <ng-icon name="lucideSearch" class="text-muted-foreground pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2" />
    <input
      hlmInput
      type="search"
      data-search
      class="h-11 w-full rounded-full pl-10"
      placeholder="Search stations"
      aria-label="Search stations"
      [value]="ui.query()"
      (input)="ui.query.set($any($event.target).value)"
    />
  `,
})
export class Search {
  protected readonly ui = inject(UiState);
}

/** Group filter chips. Renders nothing until a station has a group. */
@Component({
  selector: 'app-group-chips',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'flex gap-2 overflow-x-auto no-scrollbar empty:hidden' },
  template: `
    @if (store.groups().length) {
      @for (group of ['', ...store.groups()]; track group) {
        <button
          type="button"
          class="h-9 shrink-0 rounded-full border px-4 text-sm font-medium transition-colors"
          [class]="ui.group() === group ? 'bg-primary text-primary-foreground border-transparent' : 'hover:bg-row-hover'"
          [attr.aria-pressed]="ui.group() === group"
          (click)="ui.group.set(group)"
        >
          {{ group || 'All' }}
        </button>
      }
    }
  `,
})
export class GroupChips {
  protected readonly store = inject(PlayerStore);
  protected readonly ui = inject(UiState);
}
