import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/** Three bouncing bars marking the station that is on air. */
@Component({
  selector: 'app-equaliser',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'inline-flex h-4 items-end gap-0.5 text-primary', 'aria-label': 'Playing', role: 'img' },
  template: `
    <span class="eq-bar" [class.eq-still]="still()"></span>
    <span class="eq-bar [animation-delay:-0.6s]" [class.eq-still]="still()"></span>
    <span class="eq-bar [animation-delay:-0.3s]" [class.eq-still]="still()"></span>
  `,
})
export class Equaliser {
  readonly still = input(false);
}
