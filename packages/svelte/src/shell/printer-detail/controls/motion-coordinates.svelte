<script lang="ts">
  import type { Snippet } from 'svelte';
  import { formatNumber, formatUnit, t } from '../../../i18n';
  import type { Axis, Position } from './motion-coordinates';
  import {
    ArrowDownIcon,
    ArrowLeftIcon,
    ArrowRightIcon,
    ArrowUpIcon,
    Button,
    HeatbedIcon,
    HomeIcon,
    Input,
    Label,
    NozzleIcon,
    Slider,
    ToggleGroup,
    ToggleGroupItem,
  } from '../../../primitives';
  import { INVALID_CONTROL } from '../../../primitives/field/variants';
  import { outOfRange } from '../../../primitives/value-editor/out-of-range';

  let {
    limits,
    position,
    target,
    xyDisabled,
    zDisabled,
    homeDisabled,
    busy = false,
    reason,
    feedback,
    simulated = false,
    bedOnZ = false,
    movingPart,
    onMove,
    onHome,
    commandPanel,
  }: {
    limits: Position;
    position: Partial<Record<Axis, number | undefined>>;
    /** Where a move already sent is going, until the printer reports it. */
    target?: Partial<Position> | undefined;
    xyDisabled: boolean;
    zDisabled: boolean;
    homeDisabled: boolean;
    busy?: boolean;
    reason?: string | undefined;
    feedback?: string | undefined;
    simulated?: boolean;
    bedOnZ?: boolean;
    /** What the handle stands for, when the model is known. */
    movingPart?: 'bed' | 'nozzle' | undefined;
    onMove: (target: Partial<Position>) => void;
    onHome: () => void;
    commandPanel?: Snippet<[Snippet]> | undefined;
  } = $props();

  type PlatePosition = Pick<Position, 'x' | 'y'>;
  interface PlateDrag {
    pointerId: number;
    startX: number;
    startY: number;
    width: number;
    height: number;
    base: PlatePosition;
  }

  const steps = ['0.1', '1', '10'] as const;
  const uid = $props.id();

  // A 1 mm step barely shows on a printer; 10 mm is the one a jog wants
  // most often.
  let step = $state('10');
  let localFeedback = $state<string>();
  let xyTarget = $state<PlatePosition>();
  let zTarget = $state<number>();
  let zStart: number | undefined;
  let zSliderGeneration = $state(0);
  let xyDrag = $state.raw<PlateDrag>();
  let plot: HTMLDivElement;
  let zCard: HTMLElement;
  let zRuler: HTMLDivElement;
  // The pointer that holds the Z handle, while one does.
  let zPointer: number | undefined;
  const xy = $derived(xyTarget ?? position);
  const moving = $derived(
    busy || xyDrag !== undefined || zTarget !== undefined,
  );

  const mm = (value: number) =>
    formatUnit(value, 'mm', { maximumFractionDigits: 2 });
  const round = (value: number) => Math.round(value * 10) / 10;
  // How far a drag may run past an end and still stop at it, in pixels. A
  // position at the very edge stays easy to reach, and a drag further out
  // lets go without a move.
  const SLACK = 32;
  const past = (at: number, start: number, end: number) =>
    at < start - SLACK || at > end + SLACK;
  const onPlate = (share: number) => Math.min(1, Math.max(0, share));

  // What stands in the field under each reading. A drag, a slider and a move
  // on its way show where they go; otherwise it is what a person typed.
  const NOTHING_TYPED = { x: '', y: '', z: '' };
  let typed = $state<Record<Axis, string>>({ ...NOTHING_TYPED });
  // The axes whose field is still being typed in.
  let typing = $state<Partial<Record<Axis, boolean>>>({});
  const going = $derived<Partial<Position>>({
    ...target,
    ...xyTarget,
    ...(zTarget !== undefined && { z: zTarget }),
  });
  const fieldText = (axis: Axis) =>
    moving ? String(going[axis] ?? '') : typed[axis];
  // From a reading past the plate, the field reaches as far as the reading.
  const range = (axis: Axis) => ({
    min: Math.min(0, position[axis] ?? 0),
    max: Math.max(limits[axis], position[axis] ?? 0),
    unit: ' mm',
  });
  const figure = (axis: Axis) =>
    typed[axis] === '' ? undefined : Number(typed[axis]);
  const refusal = (axis: Axis) =>
    moving
      ? undefined
      : outOfRange(
          figure(axis) ?? Number.NaN,
          range(axis),
          typing[axis] === true,
        );

  // Something is typed and every figure can be sent, so the button stands out.
  // A figure still being typed counts as it stands.
  const ready = (axes: readonly Axis[]) =>
    !moving &&
    axes.some((axis) => figure(axis) !== undefined) &&
    axes.every(
      (axis) =>
        outOfRange(figure(axis) ?? Number.NaN, range(axis), false) ===
        undefined,
    );

  // Every move leaves through here, so a figure typed before a step or a drag
  // does not stand there as the next move.
  function send(next: Partial<Position>) {
    localFeedback = undefined;
    typed = { ...NOTHING_TYPED };
    onMove(next);
  }

  function moveToTyped(axes: readonly Axis[]) {
    if (moving || (axes.includes('z') ? zDisabled : xyDisabled)) return;
    for (const axis of axes) typing[axis] = false;
    if (axes.some((axis) => refusal(axis) !== undefined)) return;
    const next: Partial<Position> = {};
    for (const axis of axes) {
      const to = figure(axis);
      // The readings show hundredths, so a move asks for no more.
      if (to !== undefined) next[axis] = Math.round(to * 100) / 100;
    }
    if (Object.keys(next).length > 0) send(next);
  }

  // The slider holds 0 to the build volume in 0.1 mm steps. A reading off
  // those is shown at the nearest one, so the slider does not pull it there
  // itself and report a change.
  const shownZ = (z: number) => round(Math.min(limits.z, Math.max(0, z)));

  function jog(axis: Axis, sign: -1 | 1) {
    const from = position[axis];
    if (moving || from === undefined || (axis === 'z' ? zDisabled : xyDisabled))
      return;
    // A step goes its size and stops at the plate's edge. From a reading
    // past the plate it goes toward the plate, never further out.
    const raw = Number((from + Number(step) * sign).toFixed(3));
    const target = Math.min(
      Math.max(limits[axis], from),
      Math.max(Math.min(0, from), raw),
    );
    if (target === from) {
      localFeedback = t('printerDetailControls.coordinates.limit');
      return;
    }
    send({ [axis]: target });
  }

  function beginPlateDrag(
    event: PointerEvent & { currentTarget: HTMLButtonElement },
  ) {
    const { x, y } = position;
    if (
      xyDisabled ||
      moving ||
      x === undefined ||
      y === undefined ||
      !event.isPrimary ||
      event.button !== 0
    )
      return;
    const { width, height } = plot.getBoundingClientRect();
    if (width === 0 || height === 0) return;
    event.currentTarget.setPointerCapture(event.pointerId);
    localFeedback = undefined;
    xyDrag = {
      pointerId: event.pointerId,
      startX: event.clientX,
      startY: event.clientY,
      width,
      height,
      base: { x, y },
    };
  }

  function movePlateDrag(event: PointerEvent) {
    const drag = xyDrag;
    if (event.pointerId !== drag?.pointerId || xyDisabled) return;
    // Measured at the nozzle and not at the pointer, so one that stands at
    // the edge can be taken by its outer half.
    const nozzleX =
      onPlate(drag.base.x / limits.x) * drag.width +
      (event.clientX - drag.startX);
    const nozzleY =
      (1 - onPlate(drag.base.y / limits.y)) * drag.height +
      (event.clientY - drag.startY);
    if (past(nozzleX, 0, drag.width) || past(nozzleY, 0, drag.height)) {
      cancelPlateDrag(event);
      localFeedback = t('printerDetailControls.coordinates.dragCanceled');
      return;
    }
    const clamp = (axis: 'x' | 'y', value: number) =>
      Math.min(limits[axis], Math.max(0, round(value)));
    xyTarget = {
      x: clamp(
        'x',
        drag.base.x + ((event.clientX - drag.startX) / drag.width) * limits.x,
      ),
      y: clamp(
        'y',
        drag.base.y - ((event.clientY - drag.startY) / drag.height) * limits.y,
      ),
    };
  }

  function cancelPlateDrag(event: PointerEvent) {
    if (event.pointerId !== xyDrag?.pointerId) return;
    xyDrag = undefined;
    xyTarget = undefined;
  }

  function commitPlateDrag(event: PointerEvent) {
    const drag = xyDrag;
    if (drag?.pointerId !== event.pointerId) return;
    movePlateDrag(event);
    const target = xyTarget;
    cancelPlateDrag(event);
    if (
      xyDisabled ||
      busy ||
      !target ||
      (event.clientX === drag.startX && event.clientY === drag.startY)
    )
      return;
    if (position.x !== drag.base.x || position.y !== drag.base.y) {
      localFeedback = t('printerDetailControls.coordinates.dragMoved');
      return;
    }
    // An axis left where the nozzle is drawn is not sent: a sideways drag
    // from past the plate moves X alone, not Y onto the plate as well.
    const drawn = (axis: 'x' | 'y') =>
      Math.min(limits[axis], Math.max(0, round(drag.base[axis])));
    const moved: Partial<PlatePosition> = {
      ...(target.x !== drawn('x') && { x: target.x }),
      ...(target.y !== drawn('y') && { y: target.y }),
    };
    if (moved.x === undefined && moved.y === undefined) {
      localFeedback = t('printerDetailControls.coordinates.limit');
      return;
    }
    send(moved);
  }

  function plateKey(
    event: KeyboardEvent & { currentTarget: HTMLButtonElement },
  ) {
    if (event.key === 'Escape' && xyDrag) {
      const pointerId = xyDrag.pointerId;
      xyDrag = undefined;
      xyTarget = undefined;
      event.currentTarget.releasePointerCapture(pointerId);
      return;
    }
    switch (event.key) {
      case 'ArrowLeft':
        jog('x', -1);
        break;
      case 'ArrowRight':
        jog('x', 1);
        break;
      case 'ArrowUp':
        jog('y', 1);
        break;
      case 'ArrowDown':
        jog('y', -1);
        break;
      default:
        return;
    }
    event.preventDefault();
  }

  function cancelHeightDrag() {
    zPointer = undefined;
    zStart = undefined;
    zTarget = undefined;
    zSliderGeneration += 1;
  }

  function letGoOfHeight() {
    cancelHeightDrag();
    localFeedback = t('printerDetailControls.coordinates.dragCanceled');
  }

  // The slider follows its pointer anywhere on the page, so leaving is
  // watched for here: past an end of the track, or out of the card sideways.
  function watchHeightDrag(event: PointerEvent) {
    if (event.pointerId !== zPointer) return;
    const track = zRuler.getBoundingClientRect();
    const card = zCard.getBoundingClientRect();
    if (
      past(event.clientY, track.top, track.bottom) ||
      event.clientX < card.left ||
      event.clientX > card.right
    ) {
      // The slider hears this move after the window does, and would take the
      // drag up again.
      event.stopPropagation();
      letGoOfHeight();
    }
  }

  function commitHeight(value: number) {
    const start = zStart;
    zStart = undefined;
    zTarget = undefined;
    if (
      zDisabled ||
      busy ||
      xyDrag ||
      start === undefined ||
      start !== position.z ||
      value === shownZ(start)
    )
      return;
    send({ z: value });
  }
</script>

<!-- On the way down: the slider keeps a move it follows from coming back up. -->
<svelte:window
  onpointermovecapture={watchHeightDrag}
  onpointerup={(event: PointerEvent) => {
    if (event.pointerId === zPointer) zPointer = undefined;
  }}
  onkeydown={(event: KeyboardEvent) => {
    if (event.key === 'Escape' && zPointer !== undefined) letGoOfHeight();
  }}
/>

{#snippet direction(axis: Axis, sign: -1 | 1, icon: typeof ArrowUpIcon)}
  {@const label = `${axis.toUpperCase()}${sign === 1 ? '+' : '−'}`}
  {@const Icon = icon}
  <Button
    variant="secondary"
    size="md"
    class="jog-button min-w-0 gap-1 font-mono tabular-nums"
    disabled={axis === 'z' ? zDisabled : xyDisabled}
    aria-disabled={moving || undefined}
    onclick={() => jog(axis, sign)}
  >
    <Icon aria-hidden="true" class="size-4" />
    {label}
  </Button>
{/snippet}

{#snippet axisField(axis: Axis, off: boolean)}
  {@const value = position[axis]}
  {@const error = refusal(axis)}
  {@const id = `${uid}-${axis}-field`}
  <!-- The label line says where the axis is, and the field where to send it. -->
  <div class="flex min-w-0 flex-col gap-2">
    <div class="flex flex-wrap items-baseline gap-x-2 gap-y-1">
      <Label for={id}>
        {t('printerDetailControls.coordinates.axis', {
          axis: axis.toUpperCase(),
        })}
      </Label>
      <span
        id="{id}-reading"
        class="font-mono text-sm tabular-nums"
        data-axis={axis}>{value === undefined ? '—' : mm(value)}</span
      >
    </div>
    <Input
      {id}
      type="number"
      inputmode="decimal"
      step="any"
      autocomplete="off"
      placeholder={t('printerDetailControls.coordinates.set', {
        axis: axis.toUpperCase(),
      })}
      class={['font-mono tabular-nums', error && INVALID_CONTROL]}
      value={fieldText(axis)}
      disabled={off}
      readonly={moving}
      aria-invalid={error ? true : undefined}
      aria-describedby={[
        `${uid}-position`,
        `${id}-reading`,
        ...(error ? [`${id}-error`] : []),
      ].join(' ')}
      oninput={(event: Event & { currentTarget: HTMLInputElement }) => {
        typed[axis] = event.currentTarget.value;
        typing[axis] = true;
      }}
      onblur={() => {
        typing[axis] = false;
      }}
      onkeydown={(event: KeyboardEvent) => {
        if (event.key === 'Escape' && !moving) typed[axis] = '';
      }}
    />
    {#if error}
      <!-- eslint-disable no-restricted-syntax -- the field announces its own error, as Field does -->
      <p id="{id}-error" role="alert" class="text-sm text-destructive-text">
        {error}
      </p>
      <!-- eslint-enable no-restricted-syntax -->
    {/if}
  </div>
{/snippet}

{#snippet moveTo(axes: readonly Axis[], name: string)}
  {@const off = axes.includes('z') ? zDisabled : xyDisabled}
  <!-- On a card of its own: a field has the panel's own colour and no edge. -->
  <form
    class="mt-auto flex flex-col gap-3 rounded-sm bg-card p-3"
    novalidate
    onsubmit={(event: SubmitEvent) => {
      event.preventDefault();
      moveToTyped(axes);
    }}
  >
    <div class={['grid gap-3', axes.length > 1 && 'grid-cols-2']}>
      {#each axes as axis (axis)}
        {@render axisField(axis, off)}
      {/each}
    </div>
    <Button
      type="submit"
      variant={ready(axes) && !off ? 'default' : 'secondary'}
      size="md"
      disabled={off}
      aria-disabled={moving ||
        axes.every((axis) => typed[axis] === '') ||
        undefined}
    >
      {t('printerDetailControls.coordinates.move', { axes: name })}
    </Button>
  </form>
{/snippet}

{#snippet homeAction()}
  <Button
    variant="secondary"
    size="compact"
    disabled={homeDisabled}
    aria-disabled={moving || undefined}
    onclick={() => {
      if (!moving && !homeDisabled) {
        localFeedback = undefined;
        onHome();
      }
    }}
  >
    <HomeIcon aria-hidden="true" class="size-4" />
    {t('printerDetailControls.coordinates.home')}
  </Button>
{/snippet}

<div class="motion-coordinates flex flex-col gap-5">
  <header class="flex flex-wrap items-center justify-between gap-4">
    <h3 class="text-base font-semibold">
      {t('printerDetailControls.coordinates.heading')}
    </h3>
    <span id="{uid}-position" class="sr-only">
      {t(
        simulated
          ? 'printerDetailControls.coordinates.simulatedPosition'
          : 'printerDetailControls.coordinates.reportedPosition',
      )}
    </span>
    <div class="flex flex-wrap items-center gap-2">
      <span id="{uid}-step" class="text-sm text-muted-foreground"
        >{t('printerDetailControls.coordinates.step')}</span
      >
      <ToggleGroup
        type="single"
        variant="outline"
        tone="primary"
        value={step}
        disabled={(xyDisabled && zDisabled) || moving}
        onValueChange={(value: string) => {
          if (value) step = value;
        }}
        aria-labelledby="{uid}-step"
      >
        {#each steps as size (size)}
          <ToggleGroupItem value={size} aria-label={mm(Number(size))}>
            {formatNumber(Number(size))}
          </ToggleGroupItem>
        {/each}
      </ToggleGroup>
    </div>
  </header>

  {#if reason}
    <div
      class="rounded-md border border-state-fault-edge bg-state-fault px-3 py-2 text-sm text-state-fault-text"
    >
      <p class="font-semibold">
        {t('printerDetailControls.coordinates.unavailable')}
      </p>
      <p>{reason}</p>
    </div>
  {/if}

  <div class="motion-layout grid gap-3">
    <section
      class="flex flex-col rounded-sm bg-surface p-3 sm:p-4"
      aria-labelledby="{uid}-xy"
    >
      <div class="mb-3 flex flex-wrap items-baseline justify-between gap-x-3">
        <h4 id="{uid}-xy" class="text-sm font-semibold">
          {t('printerDetailControls.jog.xy.label')}
        </h4>
        <span class="text-xs text-muted-foreground"
          >{t('printerDetailControls.coordinates.plate')}</span
        >
      </div>
      <span id="{uid}-nozzle-keys" class="sr-only">
        {t('printerDetailControls.coordinates.keys')}
      </span>
      <div
        class="xy-layout mx-auto mb-3 grid w-full max-w-lg items-center justify-center gap-2"
        role="group"
        aria-labelledby="{uid}-xy"
      >
        <div class="relative z-10 col-start-2 row-start-1 justify-self-center">
          <!-- The arrows sit above a nozzle drawn at the plate's edge, so a tap
               on one is a step and never a drag. -->
          {@render direction('y', 1, ArrowUpIcon)}
        </div>
        <div class="relative z-10 col-start-1 row-start-2">
          {@render direction('x', -1, ArrowLeftIcon)}
        </div>
        <div
          class="plate relative col-start-2 row-start-2 w-full rounded-md border border-border"
          style:aspect-ratio={String(limits.x / limits.y)}
        >
          <span
            class="absolute start-2 top-2 text-xs font-medium text-muted-foreground"
            >{t('printerDetailControls.coordinates.rear')}</span
          >
          <span
            class="absolute start-2 bottom-2 text-xs font-medium text-muted-foreground"
            >{t('printerDetailControls.coordinates.front')}</span
          >
          <span
            class="absolute end-2 bottom-2 font-mono text-xs text-muted-foreground"
            >X →</span
          >
          <span
            class="absolute end-2 top-2 font-mono text-xs text-muted-foreground"
            >Y ↑</span
          >
          <!-- The plot is the whole plate, so its grid and the nozzle agree.
               A nozzle past the plate is drawn on the edge it stands at. -->
          <div class="plot absolute inset-0" bind:this={plot}>
            {#if xy.x !== undefined && xy.y !== undefined}
              <div
                class="nozzle"
                data-stale={xyDisabled}
                data-dragging={xyTarget !== undefined}
                style:--x={String(onPlate(xy.x / limits.x))}
                style:--y={String(1 - onPlate(xy.y / limits.y))}
              >
                <Button
                  variant="ghost"
                  size="md"
                  class="nozzle-button"
                  aria-label={t('printerDetailControls.coordinates.nozzle')}
                  aria-describedby="{uid}-nozzle-keys"
                  aria-keyshortcuts="ArrowLeft ArrowRight ArrowUp ArrowDown"
                  disabled={xyDisabled}
                  aria-disabled={busy || zTarget !== undefined || undefined}
                  onpointerdown={beginPlateDrag}
                  onpointermove={movePlateDrag}
                  onpointerup={commitPlateDrag}
                  onpointercancel={cancelPlateDrag}
                  onlostpointercapture={cancelPlateDrag}
                  onkeydown={plateKey}
                  onclick={(event: MouseEvent) => {
                    if (event.detail === 0 && !moving)
                      localFeedback = undefined;
                  }}
                >
                  <span class="nozzle-grip" aria-hidden="true"
                    ><span></span></span
                  >
                </Button>
              </div>
            {/if}
          </div>
        </div>
        <div class="relative z-10 col-start-3 row-start-2">
          {@render direction('x', 1, ArrowRightIcon)}
        </div>
        <div class="relative z-10 col-start-2 row-start-3 justify-self-center">
          {@render direction('y', -1, ArrowDownIcon)}
        </div>
      </div>
      {@render moveTo(['x', 'y'], t('printerDetailControls.jog.xy.label'))}
    </section>

    <section
      class="flex flex-col rounded-sm bg-surface p-3 sm:p-4"
      aria-labelledby="{uid}-z"
      bind:this={zCard}
    >
      <div class="mb-3 flex flex-wrap items-baseline justify-between gap-x-3">
        <h4 id="{uid}-z" class="text-sm font-semibold">Z</h4>
        <span class="text-xs text-muted-foreground"
          >{t(
            bedOnZ
              ? 'printerDetailControls.coordinates.bedZ'
              : 'printerDetailControls.coordinates.nozzleZ',
          )}</span
        >
      </div>
      <div
        class="z-layout mb-3 grid flex-1 justify-items-center gap-2"
        role="group"
        aria-labelledby="{uid}-z"
      >
        <!-- The diagram draws what travels. A bed on Z comes up as Z falls,
             so there zero is at the top, under the nozzle, and the up arrow
             is Z−. A nozzle on Z goes up as Z grows. The headless slider
             starts a vertical track at the top only under `dir="rtl"`. -->
        {@render direction('z', bedOnZ ? -1 : 1, ArrowUpIcon)}
        <div
          class="z-ruler relative flex w-20 justify-center px-6"
          data-parts={movingPart ? '' : undefined}
          bind:this={zRuler}
        >
          <!-- The part that stays put is drawn at its end of the track, and the
               handle carries the part that moves. A model the app does not
               know gets neither, since a guess could draw the wrong one. -->
          {#if movingPart}
            {#if bedOnZ}
              <NozzleIcon
                aria-hidden="true"
                data-fixed-part="nozzle"
                class="absolute start-1/2 top-0 size-5 -translate-x-1/2 -translate-y-full text-muted-foreground"
              />
            {:else}
              <HeatbedIcon
                aria-hidden="true"
                data-fixed-part="bed"
                class="absolute start-1/2 bottom-0 size-5 -translate-x-1/2 translate-y-full text-muted-foreground"
              />
            {/if}
          {/if}
          <span
            aria-hidden="true"
            class="absolute end-0 top-0 font-mono text-xs text-muted-foreground"
            >{bedOnZ ? 0 : limits.z}</span
          >
          <span
            aria-hidden="true"
            class="absolute end-0 bottom-0 font-mono text-xs text-muted-foreground"
            >{bedOnZ ? limits.z : 0}</span
          >
          {#key zSliderGeneration}
            <Slider
              type="single"
              tone="primary"
              orientation="vertical"
              dir={bedOnZ ? 'rtl' : 'ltr'}
              thumb={movingPart ? handleIcon : undefined}
              min={0}
              max={limits.z}
              step={0.1}
              value={zTarget ?? shownZ(position.z ?? 0)}
              disabled={zDisabled || xyDrag !== undefined || busy}
              aria-label={t('printerDetailControls.coordinates.zSlider')}
              onValueChange={(value: number) => {
                if (zDisabled || xyDrag || busy) return;
                zStart ??= position.z;
                zTarget = value;
              }}
              onValueCommit={commitHeight}
              onpointerdown={(event: PointerEvent) => {
                if (zDisabled || xyDrag || busy || event.button !== 0) return;
                localFeedback = undefined;
                zPointer = event.pointerId;
              }}
              onpointercancel={cancelHeightDrag}
            />
          {/key}
        </div>
        {@render direction('z', bedOnZ ? 1 : -1, ArrowDownIcon)}
      </div>
      {@render moveTo(['z'], t('printerDetailControls.jog.z.label'))}
    </section>
  </div>

  {#if commandPanel}
    {@render commandPanel(homeAction)}
  {:else}
    <footer class="flex flex-wrap items-center gap-2">
      {@render homeAction()}
    </footer>
  {/if}
  <p
    class={localFeedback || feedback
      ? 'text-sm text-muted-foreground'
      : 'sr-only'}
    role="status"
  >
    {localFeedback ?? feedback}
  </p>
</div>

{#snippet handleIcon()}
  {#if movingPart === 'bed'}
    <HeatbedIcon
      aria-hidden="true"
      data-handle-part="bed"
      class="size-5 text-primary"
    />
  {:else}
    <NozzleIcon
      aria-hidden="true"
      data-handle-part="nozzle"
      class="size-5 text-foreground"
    />
  {/if}
{/snippet}

<style>
  .motion-coordinates {
    container-type: inline-size;
  }

  .motion-layout {
    grid-template-columns: minmax(0, 1fr) minmax(8rem, 0.32fr);
  }

  .xy-layout {
    grid-template-columns: auto minmax(0, 17rem) auto;
  }

  .z-layout {
    grid-template-rows: auto 1fr auto;
  }

  .plate {
    min-block-size: 9rem;
    background-color: var(--card);
    background-image:
      linear-gradient(to right, var(--border) 1px, transparent 1px),
      linear-gradient(to bottom, var(--border) 1px, transparent 1px);
    background-size: 10% 10%;
  }

  .nozzle {
    position: absolute;
    inset-inline-start: calc(var(--x) * 100%);
    inset-block-start: calc(var(--y) * 100%);
    translate: -50% -50%;
    transition:
      inset-inline-start 160ms ease-out,
      inset-block-start 160ms ease-out;
  }

  .nozzle[data-dragging='true'] {
    transition: none;
  }

  .nozzle :global(.nozzle-button) {
    inline-size: 2.75rem;
    block-size: 2.75rem;
    padding: 0;
    touch-action: none;
    cursor: grab;
    border-radius: 50%;
    background: transparent;
  }

  .nozzle[data-dragging='true'] :global(.nozzle-button) {
    cursor: grabbing;
  }

  .nozzle-grip {
    display: grid;
    place-items: center;
    inline-size: 1.5rem;
    block-size: 1.5rem;
    border: 2px solid var(--primary);
    border-radius: 50%;
    background: var(--background);
  }

  .nozzle-grip span {
    inline-size: 0.5rem;
    block-size: 0.5rem;
    border-radius: 50%;
    background: var(--primary);
  }

  .nozzle :global(.nozzle-button:disabled) {
    cursor: default;
  }

  .nozzle[data-stale='true'] .nozzle-grip {
    border-color: var(--muted-foreground);
  }

  .nozzle[data-stale='true'] .nozzle-grip span {
    background: var(--muted-foreground);
  }

  .z-ruler::before {
    content: '';
    position: absolute;
    inset-block: 0;
    inset-inline-start: 50%;
    inline-size: 1rem;
    pointer-events: none;
    background-image: repeating-linear-gradient(
      to bottom,
      var(--border) 0 1px,
      transparent 1px 10%
    );
  }

  .z-ruler :global([data-slot='slider']) {
    inline-size: 2.75rem;
    min-block-size: 7.5rem;
  }

  .z-ruler :global([data-slot='slider-range']) {
    display: none;
  }

  .z-ruler :global([data-slot='slider-thumb']) {
    inline-size: 1.75rem;
    block-size: 1rem;
    border-width: 2px;
    cursor: ns-resize;
  }

  /* The square handle is wider than the pill, so the end labels move out. */
  .z-ruler[data-parts] {
    margin-block: 1.5rem;
    inline-size: 7rem;
  }

  .z-ruler[data-parts] :global([data-slot='slider-thumb']) {
    display: flex;
    align-items: center;
    justify-content: center;
    inline-size: 2.25rem;
    block-size: 2.25rem;
    border-radius: var(--radius-md);
  }

  /* The primitive's disabled background and the icon colour take over. */
  .z-ruler[data-parts]
    :global([data-slot='slider-thumb']:not([data-disabled])) {
    background-color: var(--card);
  }

  .z-ruler[data-parts] :global([data-slot='slider-thumb'][data-disabled] svg) {
    color: var(--disabled-foreground);
  }

  /* Tighter than the `md` button's inset, so the axis label fits a grid cell. */
  .motion-layout :global(.jog-button) {
    padding-inline: 0.5rem;
  }

  .motion-layout :global(.jog-button[data-moving='true']) {
    background: var(--primary);
    color: var(--primary-foreground);
  }

  @container (max-width: 26rem) {
    .motion-layout {
      grid-template-columns: minmax(0, 1fr);
    }
  }

  @container (max-width: 32rem) {
    .motion-layout :global(.jog-button) {
      inline-size: 3.25rem;
      padding-inline: 0.25rem;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .nozzle {
      transition: none;
    }
  }
</style>
