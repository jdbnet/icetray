import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { NgIcon } from '@ng-icons/core';
import { toast } from '@spartan-ng/brain/sonner';
import { HlmButton } from '@spartan-ng/helm/button';
import { HlmSheetImports } from '@spartan-ng/helm/sheet';
import { HlmSlider } from '@spartan-ng/helm/slider';
import { HlmSwitch } from '@spartan-ng/helm/switch';
import { HistoryEntry } from '../../core/models';
import { PlayerStore } from '../../core/store';
import { Theme, UiState } from '../../core/ui';

/** Settings, recently played and about, each in a side sheet. */
@Component({
  selector: 'app-side-panels',
  imports: [DatePipe, HlmButton, HlmSheetImports, HlmSlider, HlmSwitch, NgIcon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <hlm-sheet side="right" [state]="ui.panel() ? 'open' : 'closed'" (closed)="ui.panel.set(null)">
      <hlm-sheet-content *hlmSheetPortal="let ctx" class="safe-y w-full gap-0 overflow-y-auto sm:max-w-md">
        @switch (ui.panel()) {
          @case ('settings') {
            <hlm-sheet-header>
              <h2 hlmSheetTitle>Settings</h2>
            </hlm-sheet-header>
            <div class="grid gap-6 px-4 pb-6">
              <section class="grid gap-3">
                <h3 class="section-title">Theme</h3>
                <div class="bg-muted grid grid-cols-3 gap-1 rounded-lg p-1" role="radiogroup" aria-label="Theme">
                  @for (theme of themes; track theme) {
                    <button
                      type="button"
                      role="radio"
                      class="h-9 rounded-md text-sm capitalize"
                      [class]="ui.theme() === theme ? 'bg-background shadow-sm' : 'text-muted-foreground'"
                      [attr.aria-checked]="ui.theme() === theme"
                      (click)="ui.theme.set(theme)"
                    >
                      {{ theme }}
                    </button>
                  }
                </div>
              </section>

              @if (!store.web) {
                <section class="grid gap-4">
                  <h3 class="section-title">Playback</h3>
                  <label class="setting">
                    <span>Autoplay on startup</span>
                    <hlm-switch aria-label="Autoplay on startup" [checked]="store.settings().autoplay" (checkedChange)="store.setSetting('autoplay', $event)" />
                  </label>
                  @if (store.settings().desktop) {
                    <label class="setting">
                      <span>Launch on login</span>
                      <hlm-switch aria-label="Launch on login" [checked]="store.settings().launchOnLogin" (checkedChange)="store.setSetting('launchOnLogin', $event)" />
                    </label>
                    <label class="setting">
                      <span>Start minimised</span>
                      <hlm-switch aria-label="Start minimised" [checked]="store.settings().launchMinimized" (checkedChange)="store.setSetting('launchMinimized', $event)" />
                    </label>
                  }
                  <div class="grid gap-3">
                    <div class="setting">
                      <span>Station crossfade</span>
                      <span class="text-muted-foreground font-mono text-sm">{{ store.settings().crossfadeSeconds }}s</span>
                    </div>
                    <hlm-slider aria-label="Crossfade seconds" [value]="[store.settings().crossfadeSeconds]" [max]="8" (valueChange)="store.setCrossfade($event[0])" />
                  </div>
                </section>
              }

              <section class="grid gap-3">
                <h3 class="section-title">Library</h3>
                <div class="grid grid-cols-2 gap-2">
                  <button hlmBtn variant="outline" class="h-11" (click)="store.exportBackup()"><ng-icon name="lucideDownload" /> Export</button>
                  <button hlmBtn variant="outline" class="h-11" (click)="closeThen(importBackup)"><ng-icon name="lucideUpload" /> Import</button>
                  <button hlmBtn variant="outline" class="h-11" (click)="store.importPlaylist()"><ng-icon name="lucideListMusic" /> Playlist</button>
                  <button hlmBtn variant="outline" class="h-11" [disabled]="store.streams().length < 2" (click)="closeThen(reorder)"><ng-icon name="lucideArrowDownUp" /> Reorder</button>
                </div>
              </section>

              <section class="grid gap-2 text-sm">
                @if (store.updateAvailable()) {
                  <button hlmBtn class="h-11" (click)="store.openURL(store.updateSite)">Version {{ store.updateAvailable() }} is available</button>
                }
                <button hlmBtn variant="ghost" class="h-11 justify-between" (click)="ui.panel.set('about')">
                  About IceTray
                  <span class="text-muted-foreground font-mono">{{ store.web ? 'web' : store.settings().version }}</span>
                </button>
              </section>
            </div>
          }

          @case ('history') {
            <hlm-sheet-header>
              <h2 hlmSheetTitle>Recently played</h2>
              <p hlmSheetDescription>Tap a track to copy it.</p>
            </hlm-sheet-header>
            <ul class="grid gap-1 px-2 pb-4">
              @for (entry of store.history(); track entry.at + entry.streamId) {
                <li>
                  <button type="button" class="hover:bg-row-hover flex w-full items-center gap-3 rounded-lg px-3 py-2.5 text-left" (click)="copy(entry)">
                    <span class="min-w-0 flex-1">
                      <span class="block break-words font-medium">{{ entry.title }}</span>
                      <span class="text-muted-foreground block truncate text-sm">{{ entry.station }} · {{ entry.at | date: 'EEE HH:mm' }}</span>
                    </span>
                    <ng-icon name="lucideCopy" class="text-muted-foreground shrink-0" />
                  </button>
                </li>
              } @empty {
                <li class="text-muted-foreground px-3 py-10 text-center text-sm">Track names appear here as stations send them.</li>
              }
            </ul>
            @if (store.history().length) {
              <button hlmBtn variant="ghost" class="mx-4 mb-4 h-11" (click)="store.clearHistory()">Clear history</button>
            }
          }

          @case ('about') {
            <hlm-sheet-header>
              <h2 hlmSheetTitle>About IceTray</h2>
            </hlm-sheet-header>
            <div class="text-soft grid gap-4 px-4 pb-6 text-sm leading-relaxed">
              <img src="icon.png" alt="" class="size-16 rounded-2xl" />
              <p>IceTray is a simple, dedicated player for internet radio. Add any stream you like, whether it's your own Icecast server or a station you love, and it stays exactly where you put it.</p>
              <p>I built IceTray because I couldn't find an app that did this well. Most radio apps are built around their own catalogue, so adding a custom stream is a chore, it can disappear without warning, and you get pushed adverts for stations you never asked for. I wanted something that just plays the streams I choose, with no ads and no clutter.</p>
              <p>IceTray is for anyone who listens to internet radio, and especially for people who run their own Icecast servers. It's free and open source, and it works on Windows, macOS, Linux, Android and the web.</p>
              <p>GNU General Public License v3.0<br />Copyright © {{ year }} JDB-NET Limited</p>
              <button hlmBtn variant="outline" class="h-11" (click)="store.openURL('https://icetray.jdbnet.co.uk/')">icetray.jdbnet.co.uk</button>
              <p class="text-muted-foreground">Keys: space play or pause, ← → change station, ↑ ↓ volume, 1–9 jump to a station, S stop, / search, N add, H history.</p>
            </div>
          }
        }
      </hlm-sheet-content>
    </hlm-sheet>
  `,
})
export class SidePanels {
  protected readonly store = inject(PlayerStore);
  protected readonly ui = inject(UiState);
  protected readonly themes: Theme[] = ['dark', 'light', 'system'];
  protected readonly year = new Date().getFullYear();

  protected readonly importBackup = () => this.ui.importing.set(true);
  protected readonly reorder = () => this.ui.toggleReorder();

  protected closeThen(action: () => void): void {
    this.ui.panel.set(null);
    action();
  }

  protected async copy(entry: HistoryEntry): Promise<void> {
    try {
      await navigator.clipboard.writeText(entry.title);
      toast.success('Copied');
    } catch {
      toast.error('Could not copy to the clipboard');
    }
  }
}
