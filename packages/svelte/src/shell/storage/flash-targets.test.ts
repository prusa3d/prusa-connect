import { describe, expect, it } from 'vitest';

import { FLASH_VERB } from '../../data/services/flash';
import { STATE_PATH, type Device } from '../../domain';
import { fakeDevice } from '../../test/fakes';
import { REASON_KEY, STATE_REASON_KEY } from '../print-picker';
import {
  declaresFlash,
  FLASH_REASON_KEY,
  flashTargetOf,
  flashTargetsOf,
} from './flash-targets';

const printerOf = (
  id: string,
  state: string,
  over: Partial<Device> = {},
): Device => ({
  ...fakeDevice(id, id),
  capabilities: [FLASH_VERB],
  state: { [STATE_PATH]: state },
  ...over,
});

/** The states xBuddy takes a flash in: those it takes a print in. */
const XBUDDY = ['IDLE', 'READY', 'FINISHED', 'STOPPED'];
const flashStates = (): readonly string[] => XBUDDY;

describe('flashTargetOf', () => {
  it('offers a printer in a state its kind flashes in', () => {
    for (const state of XBUDDY) {
      const target = flashTargetOf(printerOf('one', state), { flashStates });

      expect([state, target.ready]).toEqual([state, true]);
    }
  });

  it('names what a printer that cannot flash now is doing', () => {
    const printing = flashTargetOf(printerOf('one', 'PRINTING'), {
      flashStates,
    });

    expect(printing.ready).toBe(false);
    expect(printing.reasonKey).toBe(STATE_REASON_KEY.PRINTING);
  });

  // A flash cannot be undone, so a printer whose server never said when it
  // flashes is not offered one on a guess.
  it('offers no flash where the server has not said which states take one', () => {
    const target = flashTargetOf(printerOf('one', 'IDLE'));

    expect(target.ready).toBe(false);
    expect(target.reasonKey).toBe(FLASH_REASON_KEY.statesUnknown);
  });

  it('lists the states that take a flash when the state has no line of its own', () => {
    const target = flashTargetOf(printerOf('one', 'IDLE'), {
      flashStates: () => ['READY'],
    });

    expect(target.reasonKey).toBe(FLASH_REASON_KEY.states);
    expect(target.reasonStates).toEqual(['READY']);
  });

  it('refuses an offline printer, one with no drive and one held', () => {
    expect(
      flashTargetOf(printerOf('one', 'IDLE', { connected: false }), {
        flashStates,
      }).reasonKey,
    ).toBe(REASON_KEY.offline);
    expect(
      flashTargetOf(printerOf('one', 'IDLE'), {
        flashStates,
        noStorage: ['one'],
      }).reasonKey,
    ).toBe(REASON_KEY.noStorage);
    expect(
      flashTargetOf(printerOf('one', 'IDLE'), { flashStates, locked: ['one'] })
        .reasonKey,
    ).toBe(REASON_KEY.locked);
  });

  // A flash restarts the printer, which would cut off a file on its way.
  it('refuses a printer another file is on its way to', () => {
    const target = flashTargetOf(printerOf('one', 'IDLE'), {
      flashStates,
      sending: ['one'],
    });

    expect(target.ready).toBe(false);
    expect(target.reasonKey).toBe(FLASH_REASON_KEY.sending);
  });

  // No role gives the flash: it takes ownership of the printer or a grant.
  it('says who may flash to a person the printer does not give it to', () => {
    const target = flashTargetOf(
      printerOf('one', 'IDLE', { verbs: [], actions: ['administer'] }),
      { flashStates },
    );

    expect(target.ready).toBe(false);
    expect(target.reasonKey).toBe('command.refused.ownerOnly');
  });
});

describe('flashTargetsOf', () => {
  it('leaves out printers without a flash and puts the ready ones first', () => {
    const targets = flashTargetsOf(
      [
        printerOf('b-busy', 'PRINTING'),
        printerOf('c-idle', 'IDLE'),
        { ...fakeDevice('a-rrf'), capabilities: [] },
        printerOf('a-idle', 'IDLE'),
      ],
      { flashStates },
    );

    expect(targets.map((target) => target.id)).toEqual([
      'a-idle',
      'c-idle',
      'b-busy',
    ]);
  });

  it('knows a printer that names the flash', () => {
    expect(declaresFlash(printerOf('one', 'IDLE'))).toBe(true);
    expect(declaresFlash(fakeDevice('two'))).toBe(false);
  });
});
