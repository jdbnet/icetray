/**
 * The desktop and Android backend: Go methods called through Wails.
 * The web build swaps this file for backend.web.ts (see angular.json).
 */
import { Browser, Events } from '@wailsio/runtime';

export * from '../../../bindings/github.com/jdbnet/icetray/app';

export const isWeb: boolean = false;

export function on<T>(name: string, handler: (data: T) => void): () => void {
  return Events.On(name, (event: { data: unknown }) => handler(event.data as T));
}

export function openURL(url: string): void {
  void Browser.OpenURL(url);
}
