<!--
  The question the Storage page's flash asks when the printer already holds a
  file under the image's name. It offers the answers the printer page offers
  for a dropped image, as a choice with a line under each and one Flash
  button, the way the printer page's drop question asks. Keep both is picked
  when it opens, as it deletes nothing. Cancel and closing it send nothing.
-->
<script lang="ts">
  import { t } from '../../i18n';
  import AlertDialog from '../../primitives/alert-dialog/alert-dialog.svelte';
  import AlertDialogAction from '../../primitives/alert-dialog/alert-dialog-action.svelte';
  import AlertDialogCancel from '../../primitives/alert-dialog/alert-dialog-cancel.svelte';
  import AlertDialogContent from '../../primitives/alert-dialog/alert-dialog-content.svelte';
  import AlertDialogFooter from '../../primitives/alert-dialog/alert-dialog-footer.svelte';
  import AlertDialogHeader from '../../primitives/alert-dialog/alert-dialog-header.svelte';
  import AlertDialogTitle from '../../primitives/alert-dialog/alert-dialog-title.svelte';
  import { Label } from '../../primitives/label';
  import { RadioGroup, RadioGroupItem } from '../../primitives/radio-group';
  import type { FlashRequest } from '../../domain';

  type Answer = NonNullable<FlashRequest['taken']>;

  let {
    name,
    onAnswer,
    onCancel,
  }: {
    /** The name the printer holds. Undefined closes the question. */
    name: string | undefined;
    onAnswer: (answer: Answer) => void;
    onCancel: () => void;
  } = $props();

  const CHOICES: readonly { value: Answer; label: string; note: string }[] = [
    {
      value: 'keepBoth',
      label: 'printerDetailFiles.replace.keepBothFlash',
      note: 'storage.flash.taken.keepBothNote',
    },
    {
      value: 'replace',
      label: 'printerDetailFiles.replace.replaceFlash',
      note: 'storage.flash.taken.replaceNote',
    },
    {
      value: 'useHeld',
      label: 'printerDetailFiles.replace.flashHeld',
      note: 'storage.flash.taken.useHeldNote',
    },
  ];

  let picked = $state<Answer>('keepBoth');

  // Each time it opens it starts from the answer that loses nothing.
  $effect(() => {
    if (name !== undefined) picked = 'keepBoth';
  });
</script>

<AlertDialog
  open={name !== undefined}
  onOpenChange={(open: boolean) => {
    if (!open) onCancel();
  }}
>
  <AlertDialogContent>
    <AlertDialogHeader>
      <AlertDialogTitle>
        {t('printerDetailFiles.replace.title', { name: name ?? '' })}
      </AlertDialogTitle>
    </AlertDialogHeader>
    <RadioGroup
      bind:value={
        () => picked,
        (next: string) => {
          picked = CHOICES.find((one) => one.value === next)?.value ?? picked;
        }
      }
      aria-label={t('printerDetailFiles.replace.title', { name: name ?? '' })}
      class="gap-3"
    >
      {#each CHOICES as choice (choice.value)}
        <Label variant="option">
          <RadioGroupItem value={choice.value} class="mt-0.5" />
          <span class="flex min-w-0 flex-1 flex-col gap-0.5">
            <span>{t(choice.label)}</span>
            <span class="text-sm text-muted-foreground">{t(choice.note)}</span>
          </span>
        </Label>
      {/each}
    </RadioGroup>
    <AlertDialogFooter>
      <AlertDialogCancel size="lg">{t('primitives.cancel')}</AlertDialogCancel>
      <AlertDialogAction
        size="lg"
        onclick={() => {
          onAnswer(picked);
        }}
      >
        {t('storage.flash.confirm')}
      </AlertDialogAction>
    </AlertDialogFooter>
  </AlertDialogContent>
</AlertDialog>
