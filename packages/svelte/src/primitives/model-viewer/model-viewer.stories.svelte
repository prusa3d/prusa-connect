<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';

  import ModelViewer from './model-viewer.svelte';
  import type { ViewerMesh } from './types';

  const { Story } = defineMeta({
    title: 'Primitives/ModelViewer',
    component: ModelViewer,
  });

  // A 20 mm cube and a 30 × 10 × 5 mm plate beside it, as two parts.
  const box = (x: number, w: number, d: number, h: number, offset: number) => ({
    vertices: [
      [x, 0, 0],
      [x + w, 0, 0],
      [x + w, d, 0],
      [x, d, 0],
      [x, 0, h],
      [x + w, 0, h],
      [x + w, d, h],
      [x, d, h],
    ].flat(),
    triangles: [
      0, 2, 1, 0, 3, 2, 4, 5, 6, 4, 6, 7, 0, 1, 5, 0, 5, 4, 1, 2, 6, 1, 6, 5, 2,
      3, 7, 2, 7, 6, 3, 0, 4, 3, 4, 7,
    ].map((i) => i + offset),
  });
  const cube = box(0, 20, 20, 20, 0);
  const plate = box(25, 30, 10, 5, 8);

  const ONE: ViewerMesh = { ...cube, parts: [{ triangles: 12 }] };

  // The "No WebGL" story stands for a browser without WebGL: a canvas inside
  // an element marked data-story-no-webgl gets no WebGL context. Every other
  // canvas draws as usual.
  const { value: getContext } = Object.getOwnPropertyDescriptor(
    HTMLCanvasElement.prototype,
    'getContext',
  ) as { value: HTMLCanvasElement['getContext'] };
  HTMLCanvasElement.prototype.getContext = function (
    this: HTMLCanvasElement,
    ...args: Parameters<HTMLCanvasElement['getContext']>
  ) {
    if (args[0] === 'webgl' && this.closest('[data-story-no-webgl]') !== null) {
      return null;
    }

    return Reflect.apply<
      HTMLCanvasElement,
      typeof args,
      ReturnType<HTMLCanvasElement['getContext']>
    >(getContext, this, args);
  } as HTMLCanvasElement['getContext'];
  const TWO: ViewerMesh = {
    vertices: [...cube.vertices, ...plate.vertices],
    triangles: [...cube.triangles, ...plate.triangles],
    parts: [
      { triangles: 12, colour: [0.98, 0.41, 0.19] },
      { triangles: 12, colour: [0.2, 0.5, 0.85] },
    ],
  };
</script>

<!-- Beyond the React set. React ships no model-viewer.stories.tsx. -->

<Story name="Default" asChild>
  <ModelViewer class="h-64 w-80" label="Cube, 20 mm" mesh={ONE} />
</Story>

<Story name="Tinted" asChild>
  <ModelViewer
    class="h-64 w-80"
    label="Cube in Prusa Orange"
    mesh={ONE}
    colour="#fa6831"
  />
</Story>

<Story name="Dark Tint Lifted" asChild>
  <ModelViewer
    class="h-64 w-80"
    label="Cube in black"
    mesh={ONE}
    colour="#111111"
  />
</Story>

<Story name="Parts In Their Own Colour" asChild>
  <ModelViewer class="h-64 w-80" label="Cube and plate" mesh={TWO} />
</Story>

<Story name="Small" asChild>
  <ModelViewer class="h-40 w-40" label="Cube, small" mesh={ONE} />
</Story>

<Story name="Loading" asChild>
  <ModelViewer class="h-64 w-80" label="Cube" loading />
</Story>

<Story name="Empty" asChild>
  <ModelViewer
    class="h-64 w-80"
    label="Nothing"
    mesh={{ vertices: [], triangles: [], parts: [] }}
  />
</Story>

<Story name="Error" asChild>
  <ModelViewer
    class="h-64 w-80"
    label="Enclosure"
    error="No preview for STEP files."
  />
</Story>

<Story name="Large" asChild>
  <ModelViewer
    class="h-96 w-full max-w-2xl"
    label="Cube and plate"
    mesh={TWO}
  />
</Story>

<!-- The box takes the keyboard: Tab to it, then the arrows turn the model and
     + and - bring it nearer. -->
<Story name="Keyboard" asChild>
  <div class="flex flex-col gap-2">
    <ModelViewer
      class="h-64 w-80"
      label="Cube, turned by the keyboard"
      mesh={ONE}
    />
    <p class="text-sm text-muted-foreground">
      Tab to the model, then use the arrow keys, + and -.
    </p>
  </div>
</Story>

<!-- A browser without WebGL: the box says the model cannot be shown. -->
<Story name="No WebGL" asChild>
  <div data-story-no-webgl>
    <ModelViewer class="h-64 w-80" label="Cube" mesh={ONE} />
  </div>
</Story>
