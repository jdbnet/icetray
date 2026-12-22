import { ChangeDetectionStrategy, Component, inject, linkedSignal, signal } from '@angular/core';
import { form, FormField, required } from '@angular/forms/signals';
import { NgIcon } from '@ng-icons/core';
import { HlmButton } from '@spartan-ng/helm/button';
import { HlmDialogImports } from '@spartan-ng/helm/dialog';
import { HlmInput } from '@spartan-ng/helm/input';
import { HlmLabel } from '@spartan-ng/helm/label';
import { StreamTestView } from '../../core/models';
import { messageOf, PlayerStore } from '../../core/store';
import { UiState } from '../../core/ui';

@Component({
  selector: 'app-station-editor',
  imports: [FormField, HlmButton, HlmDialogImports, HlmInput, HlmLabel, NgIcon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <hlm-dialog [state]="ui.editing() ? 'open' : 'closed'" (closed)="ui.editing.set(null)">
      <hlm-dialog-content *hlmDialogPortal="let ctx" class="max-h-[90dvh] overflow-y-auto sm:max-w-md">
        <hlm-dialog-header>
          <h2 hlmDialogTitle>{{ existing() ? 'Edit station' : 'Add station' }}</h2>
          <p hlmDialogDescription>A stream URL, or a .m3u or .pls link.</p>
        </hlm-dialog-header>
        <form class="grid gap-4" (submit)="save($event)">
          <div class="grid gap-2">
            <label hlmLabel for="station-name">Name</label>
            <input hlmInput id="station-name" class="h-11" [formField]="fields.name" autocomplete="off" />
          </div>
          <div class="grid gap-2">
            <label hlmLabel for="station-url">Stream URL</label>
            <input
              hlmInput
              id="station-url"
              class="h-11"
              inputmode="url"
              autocapitalize="none"
              spellcheck="false"
              placeholder="https://example.com/stream.mp3"
              [formField]="fields.url"
              (input)="test.set(null)"
            />
          </div>
          <div class="grid gap-2">
            <label hlmLabel for="station-group">Group <span class="text-muted-foreground font-normal">(optional)</span></label>
            <input hlmInput id="station-group" class="h-11" list="station-groups" [formField]="fields.group" autocomplete="off" />
            <datalist id="station-groups">
              @for (group of store.groups(); track group) {
                <option [value]="group"></option>
              }
            </datalist>
          </div>

          <div aria-live="polite" class="text-sm empty:hidden">
            @if (test(); as result) {
              @if (result.ok) {
                <p class="text-success">Stream connected.</p>
                <p class="text-muted-foreground">{{ details(result) }}</p>
              } @else {
                <p class="text-danger">{{ result.error }}</p>
              }
            }
            @if (error()) {
              <p class="text-danger">{{ error() }}</p>
            }
          </div>

          <div class="flex flex-wrap justify-end gap-2">
            @if (!existing()) {
              <button hlmBtn type="button" variant="ghost" class="mr-auto h-11" (click)="importPlaylist()">
                <ng-icon name="lucideListMusic" /> Import playlist
              </button>
            }
            <button hlmBtn type="button" variant="outline" class="h-11" [disabled]="busy() || !model().url" (click)="runTest()">
              @if (busy()) {
                <ng-icon name="lucideLoaderCircle" class="animate-spin" />
              }
              Test
            </button>
            <button hlmBtn type="submit" class="h-11 px-6" [disabled]="busy() || fields().invalid()">Save</button>
          </div>
        </form>
      </hlm-dialog-content>
    </hlm-dialog>
  `,
})
export class StationEditor {
  protected readonly store = inject(PlayerStore);
  protected readonly ui = inject(UiState);

  protected readonly existing = () => {
    const editing = this.ui.editing();
    return editing && editing !== 'new' ? editing : null;
  };

  // Each time the dialog opens the form starts again from that station.
  protected readonly model = linkedSignal(() => {
    this.ui.editing();
    const station = this.existing();
    return { name: station?.name ?? '', url: station?.url ?? '', group: station?.group ?? '' };
  });
  protected readonly fields = form(this.model, (path) => {
    required(path.name);
    required(path.url);
  });
  protected readonly test = linkedSignal<unknown, StreamTestView | null>({
    source: () => this.ui.editing(),
    computation: () => null,
  });
  protected readonly error = linkedSignal({ source: () => this.ui.editing(), computation: () => '' });
  protected readonly busy = signal(false);

  protected details(result: StreamTestView): string {
    return [result.name, result.contentType, result.bitrate, result.genre].filter(Boolean).join(' · ');
  }

  protected async runTest(): Promise<void> {
    this.error.set('');
    this.test.set(null);
    this.busy.set(true);
    try {
      this.test.set(await this.store.testStream(this.model().url));
    } catch (error) {
      this.test.set({ ok: false, error: messageOf(error) });
    } finally {
      this.busy.set(false);
    }
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    if (this.fields().invalid()) return;
    const { name, url, group } = this.model();
    this.busy.set(true);
    try {
      await this.store.saveStream(this.existing()?.id ?? null, name, url, group);
      this.ui.editing.set(null);
    } catch (error) {
      this.error.set(messageOf(error));
    } finally {
      this.busy.set(false);
    }
  }

  protected async importPlaylist(): Promise<void> {
    if (await this.store.importPlaylist()) this.ui.editing.set(null);
  }
}
