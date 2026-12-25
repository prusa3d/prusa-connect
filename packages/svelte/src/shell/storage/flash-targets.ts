// Which printers can flash a firmware image from this server now, and what to
// say about the ones that cannot.
import { FLASH_VERB } from '../../data/services/flash';
import {
  printerStateOf,
  projectCommand,
  STATE_PATH,
  textAt,
  type Device,
  type StateTransition,
} from '../../domain';
import {
  REASON_KEY,
  STATE_REASON_KEY,
  type PrintTarget,
} from '../print-picker';

/** Why a printer cannot flash now, as a catalogue key, beside the picker's. */
export const FLASH_REASON_KEY = {
  sending: 'storage.flash.reason.sending',
  states: 'command.refused.states',
  statesUnknown: 'storage.flash.reason.statesUnknown',
} as const;

/** What the picker is told about the printers beyond the records themselves. */
export interface FlashTargetOptions {
  /** The moves between states the device kinds declared. */
  readonly transitions?: readonly StateTransition[] | undefined;
  /** The printers held by another operator or by a command still running. */
  readonly locked?: readonly string[] | undefined;
  /** The printers that answered and have no USB drive to put the image on. */
  readonly noStorage?: readonly string[] | undefined;
  /**
   * The printers another file is on its way to. A flash restarts the printer
   * and would cut that file off, so the printer page does not flash one
   * either.
   */
  readonly sending?: readonly string[] | undefined;
  /**
   * The states a device kind takes a flash in, as the server's vocabulary
   * names them. Undefined when the server has not said, and then the printer
   * is offered no flash: a flash cannot be undone, so it is never sent on a
   * guess.
   */
  readonly flashStates?:
    ((kind: string) => readonly string[] | undefined) | undefined;
}

/** True for a printer whose capabilities name the flash at all. */
export const declaresFlash = (device: Device): boolean =>
  (device.capabilities ?? []).includes(FLASH_VERB);

interface Reason {
  readonly key: string;
  readonly states?: readonly string[] | undefined;
}

const reasonOf = (
  device: Device,
  wire: string | undefined,
  options: FlashTargetOptions,
): Reason | undefined => {
  if (!device.connected) return { key: REASON_KEY.offline };
  if (options.noStorage?.includes(device.id) === true) {
    return { key: REASON_KEY.noStorage };
  }
  if (options.sending?.includes(device.id) === true) {
    return { key: FLASH_REASON_KEY.sending };
  }

  const projection = projectCommand(FLASH_VERB, {
    capabilities: device.capabilities,
    transitions: options.transitions ?? [],
    state: wire,
    locked: options.locked?.includes(device.id) ?? false,
    permitted: device.verbs,
    actions: device.actions,
  });
  if (projection.kind === 'absent') return { key: REASON_KEY.noVerb };
  if (projection.kind === 'disabled') {
    if (projection.reason.key === 'command.refused.locked') {
      return { key: REASON_KEY.locked };
    }

    return { key: projection.reason.key, states: projection.reason.states };
  }

  const accepting = options.flashStates?.(device.kind);
  if (accepting === undefined || accepting.length === 0) {
    return { key: FLASH_REASON_KEY.statesUnknown };
  }
  if (wire !== undefined && accepting.includes(wire)) return undefined;

  const key = STATE_REASON_KEY[printerStateOf(wire ?? 'UNKNOWN')];

  return key === undefined
    ? { key: FLASH_REASON_KEY.states, states: accepting }
    : { key };
};

/** One printer, graded for a flash now. */
export const flashTargetOf = (
  device: Device,
  options: FlashTargetOptions = {},
): PrintTarget => {
  // A disconnected machine reports nothing, so its last word is not read.
  const wire = device.connected ? textAt(device, STATE_PATH) : 'OFFLINE';
  const reason = reasonOf(device, wire, options);

  return {
    id: device.id,
    model: device.model,
    name: device.name,
    ready: reason === undefined,
    reasonKey: reason?.key,
    reasonStates: reason?.states,
    state: printerStateOf(wire ?? 'UNKNOWN'),
  };
};

/**
 * The printers that flash firmware, the ones that can now first and each
 * group by name. A printer that has no flash at all is left out: there is
 * nothing to explain about a machine that never takes this image.
 */
export const flashTargetsOf = (
  devices: readonly Device[],
  options: FlashTargetOptions = {},
): PrintTarget[] =>
  devices
    .filter(declaresFlash)
    .map((device) => flashTargetOf(device, options))
    .sort(
      (a, b) =>
        Number(b.ready) - Number(a.ready) || a.name.localeCompare(b.name),
    );
