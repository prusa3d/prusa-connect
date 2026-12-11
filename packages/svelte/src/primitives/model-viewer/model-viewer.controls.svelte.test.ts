import { beforeEach, describe, expect, it, vi } from 'vitest';
import { userEvent } from 'vitest/browser';
import { render } from 'vitest-browser-svelte';

import ModelViewer from './model-viewer.svelte';
import type { ViewerMesh } from './types';
import type { Viewer } from './viewer';

// The real viewer needs WebGL, and these tests ask what the component does with
// a viewer: which key calls which method, and whether it lets the viewer go.
const fake = vi.hoisted(() => ({
  turn: vi.fn(),
  zoom: vi.fn(),
  reset: vi.fn(),
  resize: vi.fn(),
  destroy: vi.fn(),
}));
const created = vi.hoisted(() => vi.fn());

vi.mock('./viewer', async (importOriginal) => {
  const real = await importOriginal<Record<string, unknown>>();
  return {
    ...real,
    createViewer: (...args: unknown[]): Viewer => {
      created(...args);
      return fake;
    },
  };
});

const MESH: ViewerMesh = {
  vertices: [0, 0, 0, 1, 0, 0, 0, 1, 0],
  triangles: [0, 1, 2],
  parts: [{ triangles: 1 }],
};

const draw = async (): Promise<{
  container: HTMLElement;
  unmount: () => Promise<void>;
}> => {
  const { container, unmount } = await render(ModelViewer, {
    props: { mesh: MESH, label: 'Triangle', class: 'h-40 w-40' },
  });
  await vi.waitFor(() => {
    expect(
      container.querySelector('button[aria-label="Reset the view"]'),
    ).not.toBeNull();
  });
  container.querySelector<HTMLElement>('[role="application"]')?.focus();

  return { container, unmount: async () => unmount() };
};

describe('ModelViewer keys', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('turns by the arrow keys, zooms by + and -, and resets by 0 and Home', async () => {
    await draw();

    await userEvent.keyboard('{ArrowLeft}');
    expect(fake.turn).toHaveBeenLastCalledWith(0.15, 0);
    await userEvent.keyboard('{ArrowRight}');
    expect(fake.turn).toHaveBeenLastCalledWith(-0.15, 0);
    await userEvent.keyboard('{ArrowUp}');
    expect(fake.turn).toHaveBeenLastCalledWith(0, 0.15);
    await userEvent.keyboard('{ArrowDown}');
    expect(fake.turn).toHaveBeenLastCalledWith(0, -0.15);

    await userEvent.keyboard('+');
    expect(fake.zoom).toHaveBeenLastCalledWith(1.2);
    await userEvent.keyboard('-');
    expect(fake.zoom).toHaveBeenLastCalledWith(1 / 1.2);

    await userEvent.keyboard('0');
    await userEvent.keyboard('{Home}');
    expect(fake.reset).toHaveBeenCalledTimes(2);
  });

  it('leaves the browser its own shortcuts', async () => {
    await draw();

    await userEvent.keyboard('{Control>}+{/Control}');
    await userEvent.keyboard('{Meta>}-{/Meta}');
    await userEvent.keyboard('{Control>}0{/Control}');
    await userEvent.keyboard('{Alt>}{ArrowLeft}{/Alt}');

    expect(fake.turn).not.toHaveBeenCalled();
    expect(fake.zoom).not.toHaveBeenCalled();
    expect(fake.reset).not.toHaveBeenCalled();
  });

  it('resets from the button', async () => {
    const { container } = await draw();

    await userEvent.click(
      container.querySelector<HTMLButtonElement>(
        'button[aria-label="Reset the view"]',
      )!,
    );

    expect(fake.reset).toHaveBeenCalledOnce();
  });

  it('lets go of the WebGL context and its observer when it leaves', async () => {
    const disconnect = vi.spyOn(ResizeObserver.prototype, 'disconnect');
    const { unmount } = await draw();
    expect(created).toHaveBeenCalledOnce();
    expect(fake.destroy).not.toHaveBeenCalled();

    await unmount();

    expect(fake.destroy).toHaveBeenCalledOnce();
    expect(disconnect).toHaveBeenCalled();
  });

  it('draws once and lets go once for each of several mounts', async () => {
    for (let i = 0; i < 5; i += 1) {
      const { unmount } = await draw();
      await unmount();
    }

    expect(created).toHaveBeenCalledTimes(5);
    expect(fake.destroy).toHaveBeenCalledTimes(5);
  });
});
