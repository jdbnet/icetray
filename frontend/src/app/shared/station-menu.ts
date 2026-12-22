import { ChangeDetectionStrategy, Component, inject, input } from '@angular/core';
import { NgIcon } from '@ng-icons/core';
import { HlmButton } from '@spartan-ng/helm/button';
import { HlmDropdownMenuImports } from '@spartan-ng/helm/dropdown-menu';
import { StreamView } from '../core/models';
import { PlayerStore } from '../core/store';
import { UiState } from '../core/ui';

/** Per-station actions. */
@Component({
  selector: 'app-station-menu',
  imports: [HlmButton, HlmDropdownMenuImports, NgIcon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'contents' },
  template: `
    <button
      hlmBtn
      variant="ghost"
      size="icon"
      class="size-10 rounded-full"
      [class]="buttonClass()"
      [hlmDropdownMenuTrigger]="menu"
      align="end"
      [attr.aria-label]="'Options for ' + stream().name"
    >
      <ng-icon name="lucideEllipsis" size="1.1rem" />
    </button>
    <ng-template #menu>
      <hlm-dropdown-menu class="w-48">
        <button hlmDropdownMenuItem (triggered)="ui.editing.set(stream())"><ng-icon name="lucidePencil" /> Edit</button>
        <button hlmDropdownMenuItem (triggered)="store.pickImage(stream().id)">
          <ng-icon name="lucideImagePlus" /> Change artwork
        </button>
        <button hlmDropdownMenuItem (triggered)="ui.toggleReorder()">
          <ng-icon name="lucideArrowDownUp" /> Reorder stations
        </button>
        <hlm-dropdown-menu-separator />
        <button hlmDropdownMenuItem variant="destructive" (triggered)="ui.deleting.set(stream())">
          <ng-icon name="lucideTrash2" /> Remove
        </button>
      </hlm-dropdown-menu>
    </ng-template>
  `,
})
export class StationMenu {
  protected readonly store = inject(PlayerStore);
  protected readonly ui = inject(UiState);
  readonly stream = input.required<StreamView>();
  readonly buttonClass = input('');
}
