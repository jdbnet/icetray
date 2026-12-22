import { ChangeDetectionStrategy, Component, inject, model } from '@angular/core';
import { NgIcon } from '@ng-icons/core';
import { HlmButton } from '@spartan-ng/helm/button';
import { HlmSheetImports } from '@spartan-ng/helm/sheet';
import { PlayerStore } from './core/store';
import { Artwork } from './shared/artwork';
import { Equaliser } from './shared/equaliser';
import { SleepMenu } from './shared/sleep-menu';
import { Transport } from './shared/transport';
import { Volume } from './shared/volume';

/** The full-screen player, opened from the floating one. */
@Component({
  selector: 'app-now-playing',
  imports: [Artwork, Equaliser, HlmButton, HlmSheetImports, NgIcon, SleepMenu, Transport, Volume],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <hlm-sheet side="bottom" [state]="open() ? 'open' : 'closed'" (closed)="open.set(false)">
      <hlm-sheet-content
        *hlmSheetPortal="let ctx"
        [showCloseButton]="false"
        class="bg-background safe-y isolate gap-0 overflow-hidden border-none data-[side=bottom]:h-dvh"
      >
        <div class="pointer-events-none absolute inset-0 -z-10" aria-hidden="true">
          @if (store.current()?.imageData; as src) {
            <img
              [src]="src"
              alt=""
              class="size-full scale-150 object-cover opacity-35 blur-3xl saturate-150"
            />
          } @else {
            <div
              class="from-primary/25 size-full bg-radial-[at_30%_20%] to-transparent to-70%"
            ></div>
          }
          <div class="from-background/20 to-background absolute inset-0 bg-linear-to-b"></div>
        </div>

        <div class="flex items-center justify-between px-4 py-2">
          <button
            hlmBtn
            variant="ghost"
            size="icon"
            class="size-11 rounded-full"
            aria-label="Close player"
            (click)="open.set(false)"
          >
            <ng-icon name="lucideChevronDown" size="1.5rem" />
          </button>
          <h2 hlmSheetTitle class="section-title">Now playing</h2>
          <app-sleep-menu />
        </div>

        <div class="@container-size flex min-h-0 flex-1 flex-col">
          <div
            class="short:landscape:flex-row flex min-h-0 flex-1 flex-col items-center justify-center-safe gap-[min(4cqh,2rem)] overflow-y-auto px-6 py-4"
          >
            <app-artwork
              class="short:w-[min(62cqw,34cqh)] short:landscape:w-[min(34cqw,80cqh)] w-[min(78cqw,46cqh,30rem)] rounded-[2rem] shadow-2xl ring-1 ring-foreground/10"
              [stream]="store.current()"
            />
            <div
              class="flex w-full min-w-0 max-w-xl flex-col items-center gap-[min(3cqh,1.25rem)] text-center"
            >
              <div class="w-full" aria-live="polite">
                <p
                  class="line-clamp-2 text-[clamp(1.35rem,3.5cqw,2.25rem)] font-semibold leading-tight tracking-tight"
                >
                  {{ store.title() }}
                </p>
                <p
                  class="mt-1.5 flex items-center justify-center gap-2"
                  [class]="store.playback().error ? 'text-warning' : 'text-muted-foreground'"
                >
                  @if (store.playback().playing) {
                    <app-equaliser />
                  }
                  <span class="truncate">{{ store.subtitle() }}</span>
                  @if (store.nowPlaying().listeners; as listeners) {
                    <span class="flex items-center gap-1 font-mono text-xs" title="Listeners"
                      ><ng-icon name="lucideUsers" /> {{ listeners }}</span
                    >
                  }
                </p>
              </div>
              <app-transport [large]="true" />
              <app-volume class="w-full max-w-72" />
            </div>
          </div>
        </div>
      </hlm-sheet-content>
    </hlm-sheet>
  `,
})
export class NowPlayingSheet {
  protected readonly store = inject(PlayerStore);
  readonly open = model(false);
}
