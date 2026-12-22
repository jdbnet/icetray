import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { NgIcon } from '@ng-icons/core';
import { HlmSlider } from '@spartan-ng/helm/slider';
import { PlayerStore } from '../core/store';

/** Volume slider. Android uses the hardware buttons, so it renders nothing there. */
@Component({
  selector: 'app-volume',
  imports: [HlmSlider, NgIcon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'flex min-w-0 items-center gap-3', '[style.display]': "store.settings().desktop ? null : 'none'" },
  template: `
    <ng-icon name="lucideVolume2" class="text-muted-foreground shrink-0" />
    <hlm-slider
      aria-label="Volume"
      [value]="[store.playback().volume]"
      [max]="100"
      (valueChange)="store.setVolume($event[0])"
    />
  `,
})
export class Volume {
  protected readonly store = inject(PlayerStore);
}
