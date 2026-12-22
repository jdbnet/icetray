import { ChangeDetectionStrategy, Component, inject, linkedSignal } from '@angular/core';
import { HlmButton } from '@spartan-ng/helm/button';
import { HlmDialogImports } from '@spartan-ng/helm/dialog';
import { HlmSwitch } from '@spartan-ng/helm/switch';
import { PlayerStore } from '../../core/store';
import { UiState } from '../../core/ui';

/** The remove-station and import-backup confirmations. */
@Component({
  selector: 'app-confirms',
  imports: [HlmButton, HlmDialogImports, HlmSwitch],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <hlm-dialog [state]="ui.deleting() ? 'open' : 'closed'" (closed)="ui.deleting.set(null)">
      <hlm-dialog-content *hlmDialogPortal="let ctx">
        <hlm-dialog-header>
          <h2 hlmDialogTitle>Remove station</h2>
          <p hlmDialogDescription>Remove {{ ui.deleting()?.name }} and its artwork? This cannot be undone.</p>
        </hlm-dialog-header>
        <hlm-dialog-footer>
          <button hlmBtn variant="outline" class="h-11" (click)="ui.deleting.set(null)">Cancel</button>
          <button hlmBtn variant="destructive" class="h-11" (click)="remove()">Remove</button>
        </hlm-dialog-footer>
      </hlm-dialog-content>
    </hlm-dialog>

    <hlm-dialog [state]="ui.importing() ? 'open' : 'closed'" (closed)="ui.importing.set(false)">
      <hlm-dialog-content *hlmDialogPortal="let ctx">
        <hlm-dialog-header>
          <h2 hlmDialogTitle>Import backup</h2>
          <p hlmDialogDescription>Choose an IceTray .zip backup.</p>
        </hlm-dialog-header>
        <label class="flex items-center justify-between gap-4">
          <span>Replace existing stations</span>
          <hlm-switch [checked]="replace()" (checkedChange)="replace.set($event)" aria-label="Replace existing stations" />
        </label>
        <hlm-dialog-footer>
          <button hlmBtn variant="outline" class="h-11" (click)="ui.importing.set(false)">Cancel</button>
          <button hlmBtn class="h-11" [variant]="replace() ? 'destructive' : 'default'" (click)="importBackup()">Choose file</button>
        </hlm-dialog-footer>
      </hlm-dialog-content>
    </hlm-dialog>
  `,
})
export class Confirms {
  private readonly store = inject(PlayerStore);
  protected readonly ui = inject(UiState);
  // Merging is the safe default once there is a library to lose.
  protected readonly replace = linkedSignal({ source: () => this.ui.importing(), computation: () => false });

  protected remove(): void {
    const station = this.ui.deleting();
    this.ui.deleting.set(null);
    if (station) void this.store.removeStream(station.id);
  }

  protected importBackup(): void {
    const replace = this.replace();
    this.ui.importing.set(false);
    void this.store.importBackup(replace);
  }
}
