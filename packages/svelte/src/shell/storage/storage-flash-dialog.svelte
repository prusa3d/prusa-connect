<!--
  Flash one firmware image this server holds on one printer. The person picks
  the printer, among those whose firmware flashes, and reads what a flash does
  before anything is sent. Confirm sends the image to the root of the
  printer's drive and flashes it once it has landed. A flash cannot be undone,
  so a printer that cannot take one now is shown with why and cannot be picked.

  It does what the printer page does with a firmware image dropped on it. A
  printer another file is on its way to is not flashed, as the restart would
  cut that file off. A file the printer already holds under the name asks
  first, with the printer page's answers as a choice: keep both and flash the
  new one, replace it and flash, or flash the printer's own file and send
  nothing.
-->
<script lang="ts">
  import FileCogIcon from '@lucide/svelte/icons/file-cog';

  import { faultOf } from '../../data/fault';
  import { runningTransferOf } from '../../data/running-transfers.svelte';
  import { FILE_NAME_TAKEN, refusalOf } from '../../data/services/print';
  import { PRINTER_STATE_LABEL_KEY, type FlashRequest } from '../../domain';
  import {
    describeFault,
    formatList,
    formatUnit,
    t,
    type FaultText,
  } from '../../i18n';
  import {
    Badge,
    Button,
    Dialog,
    DIALOG_BODY,
    DIALOG_SCROLLS,
    DialogClose,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
    FaultAlert,
    FileThumbnail,
    Label,
    PrinterGlyphIcon,
    Progress,
    RadioGroup,
    RadioGroupItem,
    toast,
  } from '../../primitives';
  import type { PrintTarget } from '../print-picker';
  import { printPhaseOf } from '../print-picker/presentation';
  import { stateBadgeVariant } from '../printers/presentation';
  import { flashTargetsOf } from './flash-targets';
  import StorageFlashTaken from './storage-flash-taken.svelte';
  import type { StorageFlashDialogProps } from './types';

  let {
    open,
    onOpenChange,
    file,
    devices,
    transitions,
    locked,
    noStorage,
    flashStates,
    transfers,
    onFlash,
    onFlashed,
  }: StorageFlashDialogProps = $props();

  const PERCENT = 100;
  const uid = $props.id();

  let busy = $state(false);
  let picked = $state<string | undefined>(undefined);
  let failure = $state<FaultText | undefined>(undefined);
  // The printer the image was sent to that holds a file under its name,
  // while the person decides what happens to it.
  let taken = $state<string | undefined>(undefined);
  // Bumped when the dialog closes or turns to another file, so a flash that
  // answers after that says nothing here.
  let listening = 0;

  // The printers another file is on its way to. This image's own transfer is
  // not one of them, so a printer stays picked while its flash runs.
  const sending = $derived(
    (transfers ?? [])
      .filter(
        (row) => row.storage !== file?.storage || row.source !== file.source,
      )
      .map((row) => row.deviceId),
  );

  const targets = $derived(
    flashTargetsOf(devices, {
      transitions,
      locked,
      noStorage,
      sending,
      flashStates,
    }),
  );
  const ready = $derived(targets.filter((row) => row.ready));

  // The pick follows the printers: the only one that can flash is picked for
  // the person, and a picked one that stops being able to is let go.
  const chosen = $derived.by((): string | undefined => {
    if (picked !== undefined && ready.some((row) => row.id === picked)) {
      return picked;
    }

    return ready.length === 1 ? ready[0]?.id : undefined;
  });

  const reasonOf = (row: PrintTarget): string =>
    row.reasonKey === undefined
      ? ''
      : t(row.reasonKey, { states: formatList(row.reasonStates ?? []) });

  const phase = $derived(
    file === undefined || chosen === undefined || !busy
      ? undefined
      : printPhaseOf(
          runningTransferOf(transfers ?? [], {
            deviceId: chosen,
            storage: file.storage,
            source: file.source,
          }),
        ),
  );

  const clear = (): void => {
    listening += 1;
    busy = false;
    picked = undefined;
    failure = undefined;
    taken = undefined;
  };

  const shut = (next: boolean): void => {
    if (!next) clear();
    onOpenChange(next);
  };

  const flash = async (
    deviceId: string | undefined,
    answer?: FlashRequest['taken'],
  ): Promise<void> => {
    const image = file;
    taken = undefined;
    if (!open || busy || image === undefined || deviceId === undefined) return;
    const printer = targets.find((row) => row.id === deviceId)?.name ?? '';

    listening += 1;
    const token = listening;
    busy = true;
    failure = undefined;
    try {
      const outcome = await onFlash({
        deviceId,
        storage: image.storage,
        source: image.source,
        name: image.name,
        ...(answer === undefined ? {} : { taken: answer }),
      });
      if (token !== listening) return;
      busy = false;
      const refused = refusalOf(outcome);
      if (refused !== undefined) {
        failure = describeFault(refused);

        return;
      }
      toast.success(t('storage.flash.started', { name: image.name, printer }));
      onFlashed?.(deviceId);
      shut(false);
    } catch (thrown) {
      if (token !== listening) return;
      busy = false;
      if (answer === undefined && faultOf(thrown).code === FILE_NAME_TAKEN) {
        taken = deviceId;

        return;
      }
      failure = describeFault(thrown);
    }
  };
</script>

<Dialog {open} onOpenChange={shut}>
  <DialogContent class={DIALOG_SCROLLS}>
    <DialogHeader>
      <DialogTitle>
        {t('storage.flash.title', { name: file?.name ?? '' })}
      </DialogTitle>
      <DialogDescription>{t('storage.flash.note')}</DialogDescription>
    </DialogHeader>

    <div data-slot="dialog-body" class={['flex flex-col gap-4', DIALOG_BODY]}>
      {#if file}
        <div class="flex items-center gap-3">
          <FileThumbnail name={file.name} glyph={FileCogIcon} />
          <span class="min-w-0 font-mono text-sm break-all">{file.name}</span>
        </div>
      {/if}

      {#if failure}
        <FaultAlert fault={failure} />
      {/if}

      {#if targets.length === 0}
        <p class="text-sm text-muted-foreground">
          {t('storage.flash.noPrinters')}
        </p>
      {:else if ready.length === 0}
        <p class="text-sm text-muted-foreground">
          {t('storage.flash.noneReady')}
        </p>
      {/if}

      <RadioGroup
        value={chosen ?? ''}
        onValueChange={(next: string) => {
          picked = next;
        }}
        aria-label={t('storage.flash.choice')}
        class="gap-1"
      >
        {#each targets as row (row.id)}
          {@const id = `${uid}-${row.id}`}
          <div
            class={[
              'relative flex items-center gap-3 rounded-sm p-2',
              row.ready ? 'hover:bg-accent' : 'opacity-60',
            ]}
          >
            <RadioGroupItem
              {id}
              value={row.id}
              class="relative z-10"
              disabled={!row.ready || busy}
            />
            <div class="flex min-w-0 flex-1 flex-col gap-0.5">
              <span class="flex min-w-0 items-center gap-2">
                <PrinterGlyphIcon aria-hidden="true" class="size-4 shrink-0" />
                <Label
                  for={id}
                  class="min-w-0 cursor-pointer after:absolute after:inset-0"
                >
                  <span class="min-w-0 truncate">{row.name}</span>
                </Label>
                <Badge
                  variant={stateBadgeVariant(row.state)}
                  class="ml-auto shrink-0"
                >
                  {t(PRINTER_STATE_LABEL_KEY[row.state])}
                </Badge>
              </span>
              {#if busy && row.id === chosen}
                {@const percent =
                  phase?.step === 'sending' && phase.progress !== null
                    ? phase.progress * PERCENT
                    : null}
                <span class="text-xs text-muted-foreground">
                  {t(
                    phase?.step === 'writing'
                      ? 'printPicker.progress.writing'
                      : 'printPicker.progress.sending',
                  )}
                </span>
                <div class="flex items-center gap-3 text-xs">
                  <Progress
                    value={percent}
                    aria-label={t('printPicker.progress.label', {
                      printer: row.name,
                    })}
                    size="sm"
                    class="flex-1"
                  />
                  {#if percent !== null}
                    <span
                      class="shrink-0 font-mono text-muted-foreground tabular-nums"
                    >
                      {formatUnit(Math.round(percent), '%')}
                    </span>
                  {/if}
                </div>
              {:else if row.reasonKey}
                <span class="text-xs text-muted-foreground">
                  {reasonOf(row)}
                </span>
              {/if}
            </div>
          </div>
        {/each}
      </RadioGroup>
    </div>

    <DialogFooter>
      <DialogClose>
        {#snippet child({ props }: { props: Record<string, unknown> })}
          <Button {...props} variant="secondary">
            {t('primitives.cancel')}
          </Button>
        {/snippet}
      </DialogClose>
      <Button
        variant="destructive"
        disabled={busy || chosen === undefined || file === undefined}
        aria-busy={busy}
        onclick={() => {
          void flash(chosen);
        }}
      >
        {t(busy ? 'storage.flash.sending' : 'storage.flash.confirm')}
      </Button>
    </DialogFooter>
  </DialogContent>
</Dialog>

<StorageFlashTaken
  name={taken === undefined ? undefined : file?.name}
  onAnswer={(answer: FlashRequest['taken']) => void flash(taken, answer)}
  onCancel={() => {
    taken = undefined;
  }}
/>
