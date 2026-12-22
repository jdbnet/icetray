import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { StreamView } from '../core/models';

/** Station artwork, or its initials on a colour derived from the name. */
@Component({
  selector: 'app-artwork',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'relative block aspect-square shrink-0 overflow-hidden bg-muted [container-type:size]' },
  template: `
    @if (stream()?.imageData; as src) {
      <img [src]="src" alt="" class="size-full object-contain p-[4cqw]" draggable="false" />
    } @else {
      <div
        class="flex size-full items-center justify-center font-semibold text-white/90"
        [style.background]="gradient()"
        aria-hidden="true"
      >
        <span class="text-[34cqw] tracking-tight">{{ initials() }}</span>
      </div>
    }
  `,
})
export class Artwork {
  readonly stream = input<StreamView | undefined>();

  readonly initials = computed(() => {
    const words = (this.stream()?.name ?? '').split(/\s+/).filter((w) => /^[\p{L}\p{N}]/u.test(w));
    return words.length ? words.slice(0, 2).map((w) => [...w][0].toUpperCase()).join('') : '♪';
  });

  readonly gradient = computed(() => {
    let hash = 0;
    for (const char of this.stream()?.name ?? '') hash = (hash * 31 + char.codePointAt(0)!) % 360;
    return `linear-gradient(135deg, oklch(0.55 0.11 ${hash}), oklch(0.32 0.08 ${(hash + 50) % 360}))`;
  });
}
