import { ChangeDetectionStrategy, Component, inject, input } from '@angular/core';
import { NgIcon } from '@ng-icons/core';
import { HlmButton } from '@spartan-ng/helm/button';
import { HlmDropdownMenuImports } from '@spartan-ng/helm/dropdown-menu';
import { PlayerStore } from '../core/store';

@Component({
  selector: 'app-sleep-menu',
  imports: [HlmButton, HlmDropdownMenuImports, NgIcon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'contents' },
  template: `
    <button
      hlmBtn
      variant="ghost"
      class="h-11 min-w-11 rounded-full px-3 tabular-nums"
      [class.text-primary]="store.sleepEndsAt()"
      [hlmDropdownMenuTrigger]="menu"
      [align]="align()"
      [side]="side()"
      aria-label="Sleep timer"
      title="Sleep timer"
    >
      <ng-icon name="lucideTimer" size="1.15rem" />
      @if (store.sleepEndsAt()) {
        <span>{{ store.sleepMinutesLeft() }}m</span>
      }
    </button>
    <ng-template #menu>
      <hlm-dropdown-menu class="w-44">
        <hlm-dropdown-menu-label>Sleep timer</hlm-dropdown-menu-label>
        @for (minutes of options; track minutes) {
          <button hlmDropdownMenuItem (triggered)="store.setSleepTimer(minutes)">{{ minutes }} minutes</button>
        }
        @if (store.sleepEndsAt()) {
          <hlm-dropdown-menu-separator />
          <button hlmDropdownMenuItem (triggered)="store.setSleepTimer(0)">Turn off</button>
        }
      </hlm-dropdown-menu>
    </ng-template>
  `,
})
export class SleepMenu {
  protected readonly store = inject(PlayerStore);
  protected readonly options = [15, 30, 45, 60, 90];
  readonly align = input<'start' | 'center' | 'end'>('end');
  readonly side = input<'top' | 'bottom'>('bottom');
}
