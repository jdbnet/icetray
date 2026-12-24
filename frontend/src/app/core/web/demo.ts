import { StreamView } from '../models';

/** The station a brand new library starts with. Mirrors config/demo.go. */
export async function demoStation(): Promise<StreamView> {
  return {
    id: crypto.randomUUID(),
    name: 'Demo',
    url: 'https://gostream-demo.jdbnet.co.uk/stream',
    group: '',
    imageData: await artwork(),
  };
}

async function artwork(): Promise<string | undefined> {
  try {
    const response = await fetch('demo-station.png');
    if (!response.ok) return undefined;
    const blob = await response.blob();
    return await new Promise((resolve) => {
      const reader = new FileReader();
      reader.onload = () => resolve(reader.result as string);
      reader.onerror = () => resolve(undefined);
      reader.readAsDataURL(blob);
    });
  } catch {
    return undefined;
  }
}
