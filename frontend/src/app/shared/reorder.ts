import { CdkDragDrop, moveItemInArray } from '@angular/cdk/drag-drop';
import { StreamView } from '../core/models';
import { PlayerStore } from '../core/store';

/** Applies a drop. Reorder mode always shows the whole library, so indexes match. */
export function dropStation(store: PlayerStore, event: CdkDragDrop<unknown>): void {
  if (event.previousIndex === event.currentIndex) return;
  const list: StreamView[] = [...store.streams()];
  moveItemInArray(list, event.previousIndex, event.currentIndex);
  void store.reorder(list);
}
