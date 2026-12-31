// Which carriage a camera's H.264 live view tries first in this browser tab.
//
// A browser that could not reach the server over WebRTC once cannot reach it
// for any camera: the server's candidates are the same for all of them. A
// printers page of twelve cameras would otherwise wait out the connect
// deadline twelve times before each one fell back. The tab remembers across a
// reload, and a new tab tries WebRTC again.

import {
  browserTabStorage,
  forgetRemembered,
  readRemembered,
  writeRemembered,
} from '../../remembered';

const KEY = 'prusa-connect:camera-webrtc-unreachable';

// Held beside the storage, for a browser that refuses to remember.
let unreachable = false;

/** The carriage a new live view tries first. */
export const carriageFirst = (): 'webrtc' | 'socket' => {
  // The socket plays through WebCodecs, which a browser lacks over plain HTTP.
  // WebRTC is then the only carriage that can play.
  if (typeof VideoDecoder === 'undefined') return 'webrtc';

  return unreachable || readRemembered(browserTabStorage(), KEY) !== null
    ? 'socket'
    : 'webrtc';
};

/** Notes that WebRTC did not connect, so the next view goes to the socket. */
export const rememberUnreachable = (): void => {
  unreachable = true;
  writeRemembered(browserTabStorage(), KEY, '1');
};

/** Forgets what the tab learned. For tests, which share one tab. */
export const forgetCarriage = (): void => {
  unreachable = false;
  forgetRemembered(browserTabStorage(), KEY);
};
