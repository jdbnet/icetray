import { CdkDrag, CdkDragDrop, CdkDropList } from '@angular/cdk/drag-drop';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { NgIcon } from '@ng-icons/core';
import { NowPlayingSheet } from './now-playing';
import { PlayerStore } from './core/store';
import { UiState } from './core/ui';
import { Actions } from './shared/actions';
import { Artwork } from './shared/artwork';
import { EmptyLibrary } from './shared/empty-library';
import { Equaliser } from './shared/equaliser';
import { GroupChips, Search } from './shared/filters';
import { dropStation } from './shared/reorder';
import { StationMenu } from './shared/station-menu';
import { Transport } from './shared/transport';
import { Volume } from './shared/volume';

/**
 * A wall of large artwork tiles that reflows from a phone to a TV,
 * with a floating player over the bottom of it.
 */
@Component({
  selector: 'app-wall',
  imports: [
    Actions,
    Artwork,
    CdkDrag,
    CdkDropList,
    EmptyLibrary,
    Equaliser,
    GroupChips,
    NgIcon,
    NowPlayingSheet,
    Search,
    StationMenu,
    Transport,
    Volume,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'relative flex h-full min-h-0 flex-col' },
  template: `
    <main class="min-h-0 flex-1 overflow-y-auto">
      <header class="safe-t bg-background/85 sticky top-0 z-20 backdrop-blur-xl">
        <div class="mx-auto flex max-w-[120rem] flex-col gap-3 px-4 py-3 sm:px-8">
          <div class="flex items-center gap-3">
            <img src="icon.png" alt="" class="size-8 rounded-lg" />
            <h1 class="mr-auto text-xl font-semibold tracking-tight">IceTray</h1>
            <app-search class="hidden w-72 md:block" />
            <app-actions />
          </div>
          <app-search class="md:hidden" />
          <app-group-chips class="short:hidden" />
        </div>
      </header>

      <div class="mx-auto max-w-[120rem] px-4 pb-44 pt-2 sm:px-8 short:pb-24">
        @if (store.ready() && !ui.stations().length) {
          <app-empty-library />
        }
        <ul
          cdkDropList
          cdkDropListOrientation="mixed"
          [cdkDropListDisabled]="!ui.reordering()"
          (cdkDropListDropped)="drop($event)"
          class="grid grid-cols-[repeat(auto-fill,minmax(min(9.5rem,100%),1fr))] gap-3 sm:grid-cols-[repeat(auto-fill,minmax(12rem,1fr))] sm:gap-5 short:grid-cols-[repeat(auto-fill,minmax(8.5rem,1fr))] short:gap-3 min-[120rem]:grid-cols-[repeat(auto-fill,minmax(16rem,1fr))]"
        >
          @for (station of ui.stations(); track station.id) {
            <li cdkDrag class="group relative" [class.cursor-grab]="ui.reordering()">
              <button
                type="button"
                class="relative block w-full overflow-hidden rounded-2xl text-left ring-1 ring-foreground/10 transition-transform duration-200 hover:scale-[1.02] focus-visible:scale-[1.02] active:scale-[0.98]"
                [class]="store.playback().streamId === station.id ? 'ring-primary! ring-3!' : ''"
                [attr.aria-current]="store.playback().streamId === station.id"
                (click)="ui.reordering() || store.play(station.id)"
              >
                <app-artwork class="w-full" [stream]="station" />
                <span
                  class="absolute inset-x-0 bottom-0 flex items-end gap-2 bg-linear-to-t from-black/85 via-black/50 to-transparent p-3 pt-10 text-white"
                >
                  <span class="min-w-0 flex-1">
                    <span class="block truncate font-semibold">{{ station.name }}</span>
                    @if (station.group) {
                      <span class="block truncate text-xs text-white/70">{{ station.group }}</span>
                    }
                  </span>
                  @if (store.playback().streamId === station.id) {
                    <app-equaliser [still]="!store.playback().playing" />
                  }
                </span>
              </button>
              <div class="absolute right-2 top-2">
                @if (ui.reordering()) {
                  <span
                    class="flex size-9 items-center justify-center rounded-full bg-black/60 text-white"
                    ><ng-icon name="lucideGripVertical"
                  /></span>
                } @else {
                  <app-station-menu
                    [stream]="station"
                    buttonClass="bg-black/55 text-white backdrop-blur hover:bg-black/75 hover:text-white"
                  />
                }
              </div>
            </li>
          }
        </ul>
      </div>
    </main>

    <footer
      class="safe-footer pointer-events-none absolute inset-x-0 bottom-0 z-30 px-3 sm:px-5 sm:pb-5"
    >
      <div
        class="bg-popover/90 ring-foreground/10 pointer-events-auto mx-auto max-w-4xl rounded-3xl p-3 short:p-2 shadow-2xl ring-1 backdrop-blur-xl"
      >
        <div class="flex flex-wrap items-center gap-3 sm:flex-nowrap">
          <button
            type="button"
            class="flex min-w-0 flex-1 items-center gap-3 rounded-2xl text-left"
            aria-haspopup="dialog"
            (click)="expanded.set(true)"
          >
            <app-artwork class="size-14 rounded-2xl short:size-11" [stream]="store.current()" />
            <span class="min-w-0 flex-1" aria-live="polite">
              <span class="block truncate font-medium">{{ store.title() }}</span>
              <span
                class="block truncate text-sm"
                [class]="store.playback().error ? 'text-warning' : 'text-muted-foreground'"
                >{{ store.subtitle() }}</span
              >
            </span>
            <ng-icon name="lucideChevronUp" class="text-muted-foreground shrink-0" />
          </button>
          <app-transport class="hidden sm:flex" />
          <app-volume class="hidden w-32 md:flex lg:w-40" />
        </div>
        <app-transport class="mt-2 sm:hidden" />
      </div>
    </footer>

    <app-now-playing [(open)]="expanded" />
  `,
})
export class Wall {
  protected readonly store = inject(PlayerStore);
  protected readonly ui = inject(UiState);
  protected readonly expanded = signal(false);

  protected drop(event: CdkDragDrop<unknown>): void {
    dropStation(this.store, event);
  }
}
