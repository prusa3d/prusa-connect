<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';

  import type { Snippet } from 'svelte';

  import jungleGreen from '../material-swatch/fixtures/prusament-petg-jungle-green.jpg';
  import prusaOrange from '../material-swatch/fixtures/prusament-pla-prusa-orange.jpg';
  import MaterialPill from './material-pill.svelte';
  import type { MaterialPillPressProps } from './types';

  const { Story } = defineMeta({
    title: 'Primitives/MaterialPill',
    component: MaterialPill,
  });

  // Photos are local copies of the OpenPrintTag catalogue's (see
  // ../material-swatch/fixtures/), so the stories need no network. Names and
  // colours are the catalogue's.
  const PHOTO = prusaOrange;

  // An address that cannot load, for the drawing that stands in for it.
  const BROKEN = 'data:image/png;base64,broken';

  const ORANGE = {
    name: 'Prusament PLA Prusa Orange',
    colorName: 'Prusa Orange',
    colorRgba: '#ff7041ff',
    type: 'PLA',
  };

  const GREEN = {
    name: 'Prusament PETG Jungle Green',
    colorName: 'Jungle Green',
    colorRgba: '#007249ff',
    type: 'PETG',
  };

  // A material with no photo in the catalogue.
  const GREY = {
    name: 'Prusament ASA Light Grey',
    colorName: 'Light Grey',
    colorRgba: '#d4d1cfff',
    type: 'ASA',
  };

  const CLEAR = {
    name: 'Prusament PETG Clear',
    colorName: 'Clear',
    colorRgba: '#e4e7e5ff',
    type: 'PETG',
  };

  const RED = {
    name: 'BioFusion Cherry Red',
    colorName: 'Cherry red',
    colorRgba: '#9b111e',
    type: 'PLA',
  };
</script>

<!-- Beyond the React set. React ships no material-pill.stories.tsx. -->

<Story name="Static" asChild>
  <MaterialPill material={ORANGE} />
</Story>

<Story name="Without A Type" asChild>
  <MaterialPill material={{ name: 'Generic filament', colorRgba: '#2b7fd4' }} />
</Story>

<Story name="No Colour Recorded" asChild>
  <MaterialPill material={{ name: 'Generic ABS', type: 'ABS' }} />
</Story>

<Story name="Sizes" asChild>
  <div class="flex flex-wrap items-center gap-2">
    <MaterialPill size="sm" material={ORANGE} />
    <MaterialPill size="md" material={ORANGE} />
  </div>
</Story>

<!-- The badge's corners, the default, and fully round ends. -->
<Story name="Shapes" asChild>
  <div class="flex flex-col items-start gap-2">
    <div class="flex flex-wrap items-center gap-2">
      <MaterialPill shape="badge" material={ORANGE} />
      <MaterialPill shape="badge" size="sm" material={ORANGE} />
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <MaterialPill shape="round" material={ORANGE} />
      <MaterialPill shape="round" size="sm" material={ORANGE} />
    </div>
  </div>
</Story>

<Story name="Round" asChild>
  <MaterialPill shape="round" material={ORANGE} />
</Story>

<Story name="Button" asChild>
  <MaterialPill material={ORANGE} onclick={() => undefined} />
</Story>

<Story name="Selected" asChild>
  <MaterialPill material={ORANGE} selected onclick={() => undefined} />
</Story>

<Story name="Disabled" asChild>
  <MaterialPill material={ORANGE} disabled onclick={() => undefined} />
</Story>

<!-- The photo opens on hover or keyboard focus of the whole pill. -->
<Story name="With A Photo" asChild>
  <MaterialPill material={ORANGE} photo={PHOTO} />
</Story>

<!-- A photo that cannot load: the material drawn in its colour and "No
     photo". -->
<Story name="With A Photo That Fails To Load" asChild>
  <MaterialPill material={RED} photo={BROKEN} />
</Story>

<!-- A second real photo, of a dark filament. -->
<Story name="With A Photo Of A Dark Filament" asChild>
  <MaterialPill material={GREEN} photo={jungleGreen} />
</Story>

<!-- A material the catalogue has no photo of: no tooltip at all. -->
<Story name="Without A Photo" asChild>
  <MaterialPill material={GREY} />
</Story>

<Story name="Button With A Photo" asChild>
  <MaterialPill material={ORANGE} photo={PHOTO} onclick={() => undefined} />
</Story>

<!-- A first choice and its backups, numbered in order. -->
<Story name="Ordered Choices" asChild>
  <ol class="flex flex-wrap gap-2">
    <li><MaterialPill order={1} material={ORANGE} photo={PHOTO} /></li>
    <li><MaterialPill order={2} material={GREEN} photo={jungleGreen} /></li>
    <li><MaterialPill order={3} material={GREY} /></li>
  </ol>
</Story>

<!-- An entry for no material in particular: no swatch, no material, a label. -->
<Story name="No Preference" asChild>
  <MaterialPill
    swatch={false}
    label="No preference"
    onclick={() => undefined}
  />
</Story>

<!-- A picker: every material a toggle, the chosen ones pressed. -->
<Story name="Picker" asChild>
  <div
    class="flex max-w-md flex-wrap gap-1.5"
    role="group"
    aria-label="Materials"
  >
    <MaterialPill
      swatch={false}
      label="No preference"
      onclick={() => undefined}
    />
    <MaterialPill material={ORANGE} selected onclick={() => undefined} />
    <MaterialPill material={GREEN} onclick={() => undefined} />
    <MaterialPill material={GREY} onclick={() => undefined} />
    <MaterialPill material={CLEAR} onclick={() => undefined} />
    <MaterialPill material={RED} disabled onclick={() => undefined} />
  </div>
</Story>

<!-- The chosen materials of a part, in order, with round ends. -->
<Story name="Chosen List" asChild>
  <ol class="flex flex-col items-start gap-1.5">
    <li>
      <MaterialPill shape="round" order={1} material={ORANGE} photo={PHOTO} />
    </li>
    <li>
      <MaterialPill
        shape="round"
        order={2}
        material={GREEN}
        photo={jungleGreen}
      />
    </li>
    <li>
      <MaterialPill
        shape="round"
        order={3}
        swatch={false}
        label="No preference"
      />
    </li>
  </ol>
</Story>

<!-- The pill drawn as a link, through `child`. -->
<Story name="As A Link" asChild>
  <MaterialPill material={ORANGE}>
    {#snippet child({
      props,
      content,
    }: {
      props: MaterialPillPressProps;
      content: Snippet;
    })}
      <a href="#prusament-pla-prusa-orange" {...props}>{@render content()}</a>
    {/snippet}
  </MaterialPill>
</Story>
